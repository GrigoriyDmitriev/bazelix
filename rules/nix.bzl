"""Bazelix: Bazel rules for Nix integration.

Rules:
  nix_nar       – bundles a single .narinfo + .nar file pair.
  nix_nar_group – groups multiple nix_nar targets into a binary-cache directory.
  nix_blob      – represents a /nix/store path; produces a rebuild script.
  nix_copy      – rebuilds the store path via nix_blob, then copies to bazel-out.
"""

# -----------------------------------------------------------------------------
# Repository rule: find the system nix binary
# -----------------------------------------------------------------------------

def _nix_local_repo_impl(repository_ctx):
    """Repository rule that locates the nix binary on the host system."""
    nix = repository_ctx.which("nix")
    if not nix:
        nix = "nix"  # fallback
    repository_ctx.file("BUILD.bazel", """
exports_files(["nix_path"])
""")
    repository_ctx.file("defs.bzl", "NIX_BINARY = {}\n".format(repr(nix)))

nix_local_repository = repository_rule(
    implementation = _nix_local_repo_impl,
    local = True,
    environ = ["PATH"],
    doc = "Finds the local nix binary and makes it available.",
)

# -----------------------------------------------------------------------------
# Providers
# -----------------------------------------------------------------------------

NixNarInfo = provider(
    doc = "A single narinfo + nar file pair.",
    fields = {
        "narinfo_file": "File: the .narinfo file.",
        "nar_file": "File: the .nar file.",
    },
)

NixNarGroupInfo = provider(
    doc = "A complete nar closure directory usable as a nix binary cache.",
    fields = {
        "nar_dir": "File (directory): binary-cache layout with .narinfo files and nar/ subdirectory.",
    },
)

NixBlobInfo = provider(
    doc = "A /nix/store blob with a rebuild script.",
    fields = {
        "store_path": "str: /nix/store path this blob represents.",
        "store_rebuild": "File: executable script that ensures store_path exists.",
        "nar_dir": "File: the binary-cache directory from the nar group dependency.",
    },
)

# -----------------------------------------------------------------------------
# Toolchain type
# -----------------------------------------------------------------------------

NixToolchainInfo = provider(
    doc = "Toolchain providing the nix binary path.",
    fields = ["nix_binary"],
)

def _nix_toolchain_impl(ctx):
    return [platform_common.ToolchainInfo(
        nix = NixToolchainInfo(nix_binary = ctx.attr.nix_binary),
    )]

nix_toolchain = rule(
    implementation = _nix_toolchain_impl,
    attrs = {
        "nix_binary": attr.string(
            doc = "Path (or name) of the nix binary.",
            default = "nix",
        ),
    },
)

# -----------------------------------------------------------------------------
# nix_nar
# -----------------------------------------------------------------------------

def _nix_nar_impl(ctx):
    return [
        DefaultInfo(files = depset([ctx.file.nar_info, ctx.file.nar])),
        NixNarInfo(
            narinfo_file = ctx.file.nar_info,
            nar_file = ctx.file.nar,
        ),
    ]

nix_nar = rule(
    implementation = _nix_nar_impl,
    attrs = {
        "nar_info": attr.label(
            doc = ".narinfo file for this store path.",
            allow_single_file = [".narinfo"],
            mandatory = True,
        ),
        "nar": attr.label(
            doc = "Corresponding .nar file (may be compressed, e.g. .nar.xz).",
            allow_single_file = True,
            mandatory = True,
        ),
    },
)

# -----------------------------------------------------------------------------
# nix_nar_group
# -----------------------------------------------------------------------------

def _nix_nar_group_impl(ctx):
    narinfos = []
    nars = []
    for dep in ctx.attr.nars:
        info = dep[NixNarInfo]
        narinfos.append(info.narinfo_file)
        nars.append(info.nar_file)

    out_dir = ctx.actions.declare_directory(ctx.label.name)

    # Build a binary-cache layout:
    #   <out_dir>/*.narinfo    – all narinfo files
    #   <out_dir>/nar/*.nar    – all nar files
    script_lines = [
        "set -e",
        'mkdir -p "{out}/nar"'.format(out = out_dir.path),
    ]
    for ni in narinfos:
        script_lines.append(
            'cp "{src}" "{out}/{name}"'.format(
                src = ni.path,
                out = out_dir.path,
                name = ni.basename,
            ),
        )
    for nar in nars:
        script_lines.append(
            'cp "{src}" "{out}/nar/{name}"'.format(
                src = nar.path,
                out = out_dir.path,
                name = nar.basename,
            ),
        )

    ctx.actions.run_shell(
        inputs = narinfos + nars,
        outputs = [out_dir],
        command = "\n".join(script_lines),
        mnemonic = "NixNarGroup",
    )

    return [
        DefaultInfo(files = depset([out_dir])),
        NixNarGroupInfo(nar_dir = out_dir),
    ]

nix_nar_group = rule(
    implementation = _nix_nar_group_impl,
    attrs = {
        "nars": attr.label_list(
            doc = "List of nix_nar targets that form this closure.",
            providers = [NixNarInfo],
            mandatory = True,
        ),
    },
)

# -----------------------------------------------------------------------------
# nix_blob
# -----------------------------------------------------------------------------

def _nix_blob_impl(ctx):
    nar_group = ctx.attr.nar_group[NixNarGroupInfo]
    store_path = ctx.attr.nix_store_path
    nar_dir = nar_group.nar_dir

    # Get nix binary from toolchain (resolved at repo-fetch time)
    nix_bin = ctx.toolchains["//rules:nix_toolchain_type"].nix.nix_binary

    script = ctx.actions.declare_file(ctx.label.name + ".sh")

    ctx.actions.write(
        output = script,
        content = """#!/usr/bin/env bash
set -e
if [ -d "{store_path}" ]; then
    exit 0
fi
# nar_dir may be relative; resolve to absolute path
NAR_ABS=$(cd "$(dirname "{nar_dir}")" && pwd -P)/$(basename "{nar_dir}")
# Copy to temp dir because nix tries to write to the cache directory
TMP_CACHE=$(mktemp -d)
cp -r "$NAR_ABS"/* "$TMP_CACHE"/
{nix_bin} copy --all --from "file://$TMP_CACHE?compression=none" --no-check-sigs
# Realise the derivation to build the actual store path
if [ -n "{derivation_ref}" ]; then
    {nix_bin}-store --realise "{derivation_ref}"
fi
# Clean up (files may be read-only from bazel output tree)
chmod -R u+w "$TMP_CACHE" 2>/dev/null || true
rm -rf "$TMP_CACHE"
""".format(
            store_path = store_path,
            nix_bin = nix_bin,
            nar_dir = nar_dir.path,
            derivation_ref = ctx.attr.derivation_ref,
        ),
        is_executable = True,
    )

    runfiles = ctx.runfiles(files = [nar_dir, script])

    return [
        DefaultInfo(
            executable = script,
            runfiles = runfiles,
        ),
        NixBlobInfo(
            store_path = store_path,
            store_rebuild = script,
            nar_dir = nar_dir,
        ),
    ]

nix_blob = rule(
    implementation = _nix_blob_impl,
    attrs = {
        "nix_store_path": attr.string(
            doc = "Full /nix/store path this blob represents.",
            mandatory = True,
        ),
        "nar_group": attr.label(
            doc = "nix_nar_group target that provides the binary cache for this blob.",
            providers = [NixNarGroupInfo],
            mandatory = True,
        ),
        "derivation_ref": attr.string(
            doc = "The .drv path that produces nix_store_path. Used to realise after copying.",
            default = "",
        ),
    },
    executable = True,
    toolchains = ["//rules:nix_toolchain_type"],
)

# -----------------------------------------------------------------------------
# nix_copy
# -----------------------------------------------------------------------------

def _nix_copy_impl(ctx):
    blob = ctx.attr.nix_blob[NixBlobInfo]
    script = blob.store_rebuild
    store_path = blob.store_path
    nar_dir = blob.nar_dir

    out_dir = ctx.actions.declare_directory(ctx.label.name)

    ctx.actions.run_shell(
        inputs = [script, nar_dir],
        outputs = [out_dir],
        command = """set -e
# Step 1: rebuild the nix store path
"{script}"
# Step 2: copy the store path contents into bazel-out
if [ ! -d "{store_path}" ]; then
    echo "ERROR: store path {store_path} does not exist after rebuild!" >&2
    exit 1
fi
cp -rL "{store_path}"/* "{out_dir}/"
""".format(
            script = script.path,
            store_path = store_path,
            out_dir = out_dir.path,
        ),
        mnemonic = "NixCopy",
        execution_requirements = {
            # RE-compatible: RE worker must have nix + writable /nix/store.
            # Downstream only consumes files from bazel-out, not /nix/store.
        },
    )

    return [DefaultInfo(files = depset([out_dir]))]

nix_copy = rule(
    implementation = _nix_copy_impl,
    attrs = {
        "nix_blob": attr.label(
            doc = "nix_blob target to materialise and copy.",
            providers = [NixBlobInfo],
            mandatory = True,
        ),
    },
)
