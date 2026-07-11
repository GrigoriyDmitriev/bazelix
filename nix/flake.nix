{
  description = "bazelix - Bazel/Nix integration layer";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
  };

  outputs =
    { self, nixpkgs }:
    let
      bazelix = rec {
        # mkCopy: create a "copy" entry — downstream bazel will copy the store path into bazel-out.
        mkCopy = alias: drv: {
          "alias-name" = alias;
          "derivation-ref" = drv.drvPath;
          "bazelix-type" = "copy";
        };

        # mkBlob: create a "blob" entry — downstream bazel exposes the raw store path.
        mkBlob = alias: drv: {
          "alias-name" = alias;
          "derivation-ref" = drv.drvPath;
          "bazelix-type" = "blob";
        };

        # mkRepo: generate per-platform lists of entries.
        #   platforms – list of nix system strings, e.g. [ "aarch64-darwin" "x86_64-linux" ]
        #   system2repo – function: system -> pkgs -> [ (mkCopy|mkBlob) ... ]
        mkRepo =
          { platforms, system2repo }:
          builtins.listToAttrs (
            map (system: {
              name = system;
              value = system2repo system;
            }) platforms
          );
      };

      forAllSystems = nixpkgs.lib.genAttrs [
        "aarch64-darwin"
        "x86_64-linux"
        "aarch64-linux"
      ];
      customDerivation =
        pkgs:
        pkgs.stdenv.mkDerivation {
          name = "hello-output";
          buildInputs = [ pkgs.hello ];
          buildCommand = ''
            	  mkdir -p $out
            	  hello > $out/hello-msg
            	'';
        };
    in
    {
      lib = bazelix;

      # Example repo used by bazelix-gen for testing.
      repo = bazelix.mkRepo {
        platforms = [
          "aarch64-darwin"
          "x86_64-linux"
        ];
        system2repo =
          system:
          let
            pkgs = nixpkgs.legacyPackages.${system};
          in
          [
            (bazelix.mkCopy "hello" pkgs.hello)
            (bazelix.mkCopy "librdkafka" pkgs.rdkafka)
            (bazelix.mkCopy "hello-msg" (customDerivation pkgs))
          ];
      };

      devShells = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        {
          default = pkgs.mkShell {
            buildInputs = with pkgs; [
              go
              git
              bazel_9
              nixfmt
              tree
            ];
            shellHook = ''
              echo "Welcome to bazelix dev shell!"
            '';
          };
        }
      );

      packages = forAllSystems (
        system:
        let
          pkgs = nixpkgs.legacyPackages.${system};
        in
        rec {
          bazelix-gen = pkgs.stdenv.mkDerivation {
            pname = "bazelix-gen";
            version = "0.1.0";
            src = ./bazelix-gen;
            nativeBuildInputs = [ pkgs.go ];
            buildPhase = ''
              export GOCACHE=$TMPDIR/go-cache
              export GOMODCACHE=$TMPDIR/go-mod
              go build -o bazelix-gen .
            '';
            installPhase = ''
              mkdir -p $out/bin
              cp bazelix-gen $out/bin/
            '';
          };
          default = bazelix-gen;
        }
      );

      apps = forAllSystems (system: {
        bazelix-gen = {
          type = "app";
          program = "${self.packages.${system}.bazelix-gen}/bin/bazelix-gen";
        };
        default = self.apps.${system}.bazelix-gen;
      });
    };
}
