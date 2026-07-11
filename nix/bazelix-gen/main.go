package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// Entry as returned by nix eval of mkRepo
type Entry struct {
	AliasName     string `json:"alias-name"`
	DerivationRef string `json:"derivation-ref"`
	BazelixType   string `json:"bazelix-type"`
}

// Derivation output from "nix derivation show"
type DrvOutput struct {
	Path string `json:"path"`
}

type DrvInfo struct {
	Outputs map[string]DrvOutput `json:"outputs"`
}

type DrvShowResult struct {
	Derivations map[string]DrvInfo `json:"derivations"`
	Version     int                `json:"version"`
}

// NarInfo holds metadata parsed from a .narinfo file
type NarInfo struct {
	StorePath string
	NarFile   string // filename in the nar/ directory (e.g. "hash.nar" or "hash.nar.xz")
}

// PlatformData accumulates all generated targets for one platform
type PlatformData struct {
	NarTargets   map[string]NarTarget  // narinfo-hash -> NarTarget
	NarGroups    map[string]NarGroup   // entry alias -> NarGroup
	BlobTargets  map[string]BlobTarget // entry alias -> BlobTarget
	CopyTargets  map[string]CopyTarget // entry alias -> CopyTarget
	BlobDirNames map[string]string     // entry alias -> hash-name dir
}

type NarTarget struct {
	NarInfoHash string
	NarFileName string
	StorePath   string
}

type NarGroup struct {
	Name      string
	NarHashes []string // narinfo hashes in this group
}

type BlobTarget struct {
	Name          string
	StorePath     string
	NarGroupDep   string
	AliasName     string
	DerivationRef string
}

type CopyTarget struct {
	Name      string
	BlobDep   string
	AliasName string
}

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintf(os.Stderr, "Usage: bazelix-gen <flake-path> <attribute-name> <output-dir>\n")
		os.Exit(1)
	}

	flakePath := os.Args[1]
	attrName := os.Args[2]
	outputDir := os.Args[3]

	// Resolve flake path to absolute
	absFlakePath, err := filepath.Abs(flakePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error resolving flake path: %v\n", err)
		os.Exit(1)
	}
	flakeDir := filepath.Dir(absFlakePath)

	// Clean output directory
	fmt.Printf("Cleaning output directory: %s\n", outputDir)
	if err := os.RemoveAll(outputDir); err != nil {
		fmt.Fprintf(os.Stderr, "Error cleaning output dir: %v\n", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		fmt.Fprintf(os.Stderr, "Error creating output dir: %v\n", err)
		os.Exit(1)
	}

	// Run nix eval
	evalArgs := []string{"eval", "path:" + flakeDir + "#" + attrName, "--json"}
	fmt.Printf("Running: nix %s\n", strings.Join(evalArgs, " "))
	evalOut, err := exec.Command("nix", evalArgs...).Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error running nix eval: %v\n", err)
		if exitErr, ok := err.(*exec.ExitError); ok {
			fmt.Fprintf(os.Stderr, "stderr: %s\n", string(exitErr.Stderr))
		}
		os.Exit(1)
	}

	var evalResult map[string][]Entry
	if err := json.Unmarshal(evalOut, &evalResult); err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing nix eval output: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Got %d platforms from nix eval\n", len(evalResult))

	// Process each platform
	allAliases := make(map[string][]string)
	platformAliasLabels := make(map[string]map[string]string)

	for nixSystem, entries := range evalResult {
		bazelPlatform := nixToBazelPlatform(nixSystem)
		fmt.Printf("\n=== Processing platform: %s (nix: %s) ===\n", bazelPlatform, nixSystem)

		pd := &PlatformData{
			NarTargets:   make(map[string]NarTarget),
			NarGroups:    make(map[string]NarGroup),
			BlobTargets:  make(map[string]BlobTarget),
			CopyTargets:  make(map[string]CopyTarget),
			BlobDirNames: make(map[string]string),
		}

		platformDir := filepath.Join(outputDir, bazelPlatform)
		narsDir := filepath.Join(platformDir, "nars")

		if err := os.MkdirAll(narsDir, 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating nars dir: %v\n", err)
			os.Exit(1)
		}

		seenNarinfos := make(map[string]bool)

		for _, entry := range entries {
			fmt.Printf("  Processing entry: alias=%s type=%s drv=%s\n",
				entry.AliasName, entry.BazelixType, entry.DerivationRef)

			// Get derivation output paths (without building)
			drvOut, err := runNixDerivationShow(entry.DerivationRef)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error getting derivation info for %s: %v\n", entry.DerivationRef, err)
				os.Exit(1)
			}

			// Collect output paths; derivation show gives basename, prepend /nix/store/
			// Prefer the "out" output, fall back to first available.
			var primaryOutputPath string
			if outDrv, ok := drvOut.Outputs["out"]; ok {
				primaryOutputPath = "/nix/store/" + outDrv.Path
			} else {
				for _, out := range drvOut.Outputs {
					primaryOutputPath = "/nix/store/" + out.Path
					break
				}
			}
			if primaryOutputPath == "" {
				fmt.Fprintf(os.Stderr, "No outputs for derivation %s\n", entry.DerivationRef)
				os.Exit(1)
			}

			// Copy derivation closure to a file:// binary cache (no build — build happens later via nix_blob script)
			tmpCache, err := filepath.Abs(filepath.Join(platformDir, "_tmp_cache_"+sanitizeName(entry.AliasName)))
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error resolving tmp cache path: %v\n", err)
				os.Exit(1)
			}
			os.RemoveAll(tmpCache)
			if err := os.MkdirAll(tmpCache, 0755); err != nil {
				fmt.Fprintf(os.Stderr, "Error creating tmp cache: %v\n", err)
				os.Exit(1)
			}

			fmt.Printf("    Copying derivation %s to binary cache...\n", entry.DerivationRef)
			copyArgs := []string{"copy", "--derivation", "--to", "file://" + tmpCache + "?compression=none", entry.DerivationRef}
			copyCmd := exec.Command("nix", copyArgs...)
			copyCmd.Stdout = os.Stdout
			copyCmd.Stderr = os.Stderr
			if err := copyCmd.Run(); err != nil {
				fmt.Fprintf(os.Stderr, "Error running nix copy: %v\n", err)
				os.Exit(1)
			}

			// Process narinfo files in the cache
			narinfoFiles, err := filepath.Glob(filepath.Join(tmpCache, "*.narinfo"))
			if err != nil {
				fmt.Fprintf(os.Stderr, "Error globbing narinfo files: %v\n", err)
				os.Exit(1)
			}

			var groupNarHashes []string
			for _, nf := range narinfoFiles {
				narinfoHash := strings.TrimSuffix(filepath.Base(nf), ".narinfo")
				if narinfoHash == "" {
					continue
				}

				// Parse narinfo to get nar file name and store path
				ni, err := parseNarInfo(nf)
				if err != nil {
					fmt.Fprintf(os.Stderr, "Error parsing narinfo %s: %v\n", nf, err)
					continue
				}

				groupNarHashes = append(groupNarHashes, narinfoHash)

				if seenNarinfos[narinfoHash] {
					continue
				}
				seenNarinfos[narinfoHash] = true

				// Find the actual nar file
				narFileName := filepath.Base(ni.NarFile)
				srcNarFile := filepath.Join(tmpCache, ni.NarFile)
				if _, err := os.Stat(srcNarFile); os.IsNotExist(err) {
					// Try alternative: sometimes the URL field gives just the hash,
					// and we need to find the actual file in nar/ directory
					entries, _ := os.ReadDir(filepath.Join(tmpCache, "nar"))
					for _, e := range entries {
						if strings.HasPrefix(e.Name(), narinfoHash) {
							narFileName = e.Name()
							srcNarFile = filepath.Join(tmpCache, "nar", narFileName)
							break
						}
					}
				}

				// Create nix_nar target directory
				narTargetDir := filepath.Join(narsDir, narinfoHash)
				if err := os.MkdirAll(narTargetDir, 0755); err != nil {
					fmt.Fprintf(os.Stderr, "Error creating nar target dir: %v\n", err)
					os.Exit(1)
				}

				// Copy narinfo file
				destNarInfo := filepath.Join(narTargetDir, narinfoHash+".narinfo")
				if err := copyFile(nf, destNarInfo); err != nil {
					fmt.Fprintf(os.Stderr, "Error copying narinfo: %v\n", err)
					os.Exit(1)
				}

				// Copy nar file
				destNarFile := filepath.Join(narTargetDir, narFileName)
				if err := copyFile(srcNarFile, destNarFile); err != nil {
					fmt.Fprintf(os.Stderr, "Error copying nar file %s: %v\n", srcNarFile, err)
					os.Exit(1)
				}

				// Write BUILD for nix_nar
				buildContent := fmt.Sprintf(`load("//rules:nix.bzl", "nix_nar")

nix_nar(
    name = %q,
    nar_info = %q,
    nar = %q,
    visibility = ["//visibility:public"],
)
`, narinfoHash, narinfoHash+".narinfo", narFileName)

				buildPath := filepath.Join(narTargetDir, "BUILD")
				if err := os.WriteFile(buildPath, []byte(buildContent), 0644); err != nil {
					fmt.Fprintf(os.Stderr, "Error writing BUILD: %v\n", err)
					os.Exit(1)
				}

				pd.NarTargets[narinfoHash] = NarTarget{
					NarInfoHash: narinfoHash,
					NarFileName: narFileName,
					StorePath:   ni.StorePath,
				}
			}

			// Sort for reproducibility
			sort.Strings(groupNarHashes)

			// Create nix_nar_group entry
			narGroupName := sanitizeName(entry.AliasName) + "_nar_group"
			pd.NarGroups[entry.AliasName] = NarGroup{
				Name:      narGroupName,
				NarHashes: groupNarHashes,
			}

			// Clean up temp cache
			os.RemoveAll(tmpCache)

			// Determine store path hash-name for directory
			storeHashName := storePathToDirName(primaryOutputPath)

			// Create nix_blob target directory
			blobDir := filepath.Join(platformDir, storeHashName)
			if err := os.MkdirAll(blobDir, 0755); err != nil {
				fmt.Fprintf(os.Stderr, "Error creating blob dir: %v\n", err)
				os.Exit(1)
			}

			blobTargetName := sanitizeName(entry.AliasName)

			pd.BlobTargets[entry.AliasName] = BlobTarget{
				Name:          blobTargetName + "_blob",
				StorePath:     primaryOutputPath,
				NarGroupDep:   "//" + outputDir + "/" + bazelPlatform + "/nars:" + narGroupName,
				AliasName:     entry.AliasName,
				DerivationRef: entry.DerivationRef,
			}
			pd.BlobDirNames[entry.AliasName] = storeHashName

			if entry.BazelixType == "copy" {
				pd.CopyTargets[entry.AliasName] = CopyTarget{
					Name:      blobTargetName,
					BlobDep:   ":" + blobTargetName + "_blob",
					AliasName: entry.AliasName,
				}
			}

			allAliases[entry.AliasName] = append(allAliases[entry.AliasName], bazelPlatform)
		}

		// Write nars/BUILD (nix_nar_group targets)
		if err := writeNarsBuild(outputDir, bazelPlatform, pd); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing nars/BUILD: %v\n", err)
			os.Exit(1)
		}

		// Write nix_blob BUILD files
		if err := writeBlobBuilds(platformDir, pd); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing blob BUILD: %v\n", err)
			os.Exit(1)
		}

		// Build platform -> alias labels map
		platformAliasLabels[bazelPlatform] = make(map[string]string)
		for alias, bt := range pd.BlobTargets {
			dirName := pd.BlobDirNames[alias]
			if ct, ok := pd.CopyTargets[alias]; ok {
				platformAliasLabels[bazelPlatform][alias] = "//" + outputDir + "/" + bazelPlatform + "/" + dirName + ":" + ct.Name
			} else {
				platformAliasLabels[bazelPlatform][alias] = "//" + outputDir + "/" + bazelPlatform + "/" + dirName + ":" + bt.Name
			}
		}
	}

	// Write top-level BUILD with aliases
	if err := writeTopLevelBuild(outputDir, allAliases, platformAliasLabels); err != nil {
		fmt.Fprintf(os.Stderr, "Error writing top-level BUILD: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\n=== Done! ===")
}

func nixToBazelPlatform(nixSystem string) string {
	s := strings.ReplaceAll(nixSystem, "x86_64", "amd64")
	s = strings.ReplaceAll(s, "-", "_")
	return s
}

func bazelPlatformToConstraints(bazelPlatform string) (cpu string, osConstraint string) {
	parts := strings.SplitN(bazelPlatform, "_", 2)
	if len(parts) != 2 {
		return bazelPlatform, bazelPlatform
	}
	cpu = parts[0]
	osPart := parts[1]

	cpuConstraint := ""
	switch cpu {
	case "amd64":
		cpuConstraint = "@platforms//cpu:x86_64"
	case "aarch64":
		cpuConstraint = "@platforms//cpu:aarch64"
	case "arm64":
		cpuConstraint = "@platforms//cpu:aarch64"
	default:
		cpuConstraint = "@platforms//cpu:" + cpu
	}

	osConstraint = ""
	switch osPart {
	case "linux":
		osConstraint = "@platforms//os:linux"
	case "darwin":
		osConstraint = "@platforms//os:osx"
	default:
		osConstraint = "@platforms//os:" + osPart
	}

	return cpuConstraint, osConstraint
}

func runNixDerivationShow(drvPath string) (*DrvInfo, error) {
	cmd := exec.Command("nix", "derivation", "show", drvPath)
	out, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("%v: %s", err, string(exitErr.Stderr))
		}
		return nil, err
	}

	var result DrvShowResult
	if err := json.Unmarshal(out, &result); err != nil {
		return nil, fmt.Errorf("json parse error: %v", err)
	}

	for _, info := range result.Derivations {
		return &info, nil
	}
	return nil, fmt.Errorf("no derivation info found for %s", drvPath)
}

// parseNarInfo reads a .narinfo file and extracts StorePath and the nar file URL.
// The URL field looks like "nar/<hash>.nar" or "nar/<hash>.nar.xz" etc.
func parseNarInfo(path string) (*NarInfo, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	ni := &NarInfo{}
	lines := strings.Split(string(data), "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "StorePath: ") {
			ni.StorePath = strings.TrimPrefix(line, "StorePath: ")
		}
		if strings.HasPrefix(line, "URL: ") {
			url := strings.TrimPrefix(line, "URL: ")
			ni.NarFile = url
		}
	}
	return ni, nil
}

func storePathToDirName(storePath string) string {
	return filepath.Base(storePath)
}

func sanitizeName(name string) string {
	r := strings.NewReplacer(
		".", "_",
		"-", "_",
		" ", "_",
		"+", "_",
	)
	return r.Replace(name)
}

func copyFile(src, dst string) error {
	s, err := os.Open(src)
	if err != nil {
		return err
	}
	defer s.Close()

	d, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer d.Close()

	_, err = io.Copy(d, s)
	return err
}

func writeNarsBuild(outputDir, bazelPlatform string, pd *PlatformData) error {
	narsDir := filepath.Join(outputDir, bazelPlatform, "nars")
	pkgPath := outputDir + "/" + bazelPlatform + "/nars"

	var lines []string
	lines = append(lines, `load("//rules:nix.bzl", "nix_nar_group")`)
	lines = append(lines, "")

	for _, ng := range pd.NarGroups {
		lines = append(lines, "nix_nar_group(")
		lines = append(lines, fmt.Sprintf("    name = %q,", ng.Name))
		lines = append(lines, "    nars = [")
		for _, hash := range ng.NarHashes {
			lines = append(lines, fmt.Sprintf("        \"//%s/%s:%s\",", pkgPath, hash, hash))
		}
		lines = append(lines, "    ],")
		lines = append(lines, `    visibility = ["//visibility:public"],`)
		lines = append(lines, ")")
		lines = append(lines, "")
	}

	buildPath := filepath.Join(narsDir, "BUILD")
	return os.WriteFile(buildPath, []byte(strings.Join(lines, "\n")), 0644)
}

func writeBlobBuilds(platformDir string, pd *PlatformData) error {
	for alias, bt := range pd.BlobTargets {
		dirName := pd.BlobDirNames[alias]
		blobDir := filepath.Join(platformDir, dirName)

		var lines []string
		lines = append(lines, `load("//rules:nix.bzl", "nix_blob", "nix_copy")`)
		lines = append(lines, "")

		lines = append(lines, "nix_blob(")
		lines = append(lines, fmt.Sprintf("    name = %q,", bt.Name))
		lines = append(lines, fmt.Sprintf("    nix_store_path = %q,", bt.StorePath))
		lines = append(lines, fmt.Sprintf("    nar_group = %q,", bt.NarGroupDep))
		lines = append(lines, fmt.Sprintf("    derivation_ref = %q,", bt.DerivationRef))
		lines = append(lines, `    visibility = ["//visibility:public"],`)
		lines = append(lines, ")")
		lines = append(lines, "")

		if ct, ok := pd.CopyTargets[alias]; ok {
			lines = append(lines, "nix_copy(")
			lines = append(lines, fmt.Sprintf("    name = %q,", ct.Name))
			lines = append(lines, fmt.Sprintf("    nix_blob = %q,", ct.BlobDep))
			lines = append(lines, `    visibility = ["//visibility:public"],`)
			lines = append(lines, ")")
			lines = append(lines, "")
		}

		buildPath := filepath.Join(blobDir, "BUILD")
		if err := os.WriteFile(buildPath, []byte(strings.Join(lines, "\n")), 0644); err != nil {
			return err
		}
	}
	return nil
}

func writeTopLevelBuild(outputDir string, allAliases map[string][]string, platformAliasLabels map[string]map[string]string) error {
	var lines []string

	aliases := make([]string, 0, len(allAliases))
	for a := range allAliases {
		aliases = append(aliases, a)
	}
	sort.Strings(aliases)

	allPlatforms := make(map[string]bool)
	for _, plats := range allAliases {
		for _, p := range plats {
			allPlatforms[p] = true
		}
	}
	sortedPlatforms := make([]string, 0, len(allPlatforms))
	for p := range allPlatforms {
		sortedPlatforms = append(sortedPlatforms, p)
	}
	sort.Strings(sortedPlatforms)

	for _, p := range sortedPlatforms {
		cpuConstraint, osConstraint := bazelPlatformToConstraints(p)
		lines = append(lines, "config_setting(")
		lines = append(lines, fmt.Sprintf("    name = %q,", p))
		lines = append(lines, "    constraint_values = [")
		lines = append(lines, fmt.Sprintf("        %q,", cpuConstraint))
		lines = append(lines, fmt.Sprintf("        %q,", osConstraint))
		lines = append(lines, "    ],")
		lines = append(lines, ")")
		lines = append(lines, "")
	}

	for _, alias := range aliases {
		platforms := allAliases[alias]
		uniquePlats := uniqueStrings(platforms)

		lines = append(lines, "alias(")
		lines = append(lines, fmt.Sprintf("    name = %q,", alias))

		if len(uniquePlats) == 1 {
			plat := uniquePlats[0]
			lines = append(lines, fmt.Sprintf("    actual = %q,", platformAliasLabels[plat][alias]))
		} else {
			lines = append(lines, "    actual = select({")
			for _, plat := range uniquePlats {
				if label, ok := platformAliasLabels[plat][alias]; ok {
					lines = append(lines, fmt.Sprintf("        %q: %q,", ":"+plat, label))
				}
			}
			if len(uniquePlats) > 0 {
				lines = append(lines, fmt.Sprintf("        \"//conditions:default\": %q,", platformAliasLabels[uniquePlats[0]][alias]))
			}
			lines = append(lines, "    }),")
		}

		lines = append(lines, `    visibility = ["//visibility:public"],`)
		lines = append(lines, ")")
		lines = append(lines, "")
	}

	buildPath := filepath.Join(outputDir, "BUILD")
	return os.WriteFile(buildPath, []byte(strings.Join(lines, "\n")), 0644)
}

func uniqueStrings(s []string) []string {
	seen := make(map[string]bool)
	var result []string
	for _, item := range s {
		if !seen[item] {
			seen[item] = true
			result = append(result, item)
		}
	}
	return result
}
