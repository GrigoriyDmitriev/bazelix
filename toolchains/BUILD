load("//rules:nix.bzl", "nix_toolchain")
load("@nix//:defs.bzl", "NIX_BINARY")

nix_toolchain(
    name = "default_nix",
    nix_binary = NIX_BINARY,
    visibility = ["//visibility:public"],
)

toolchain(
    name = "nix_toolchain_def",
    toolchain = ":default_nix",
    toolchain_type = "//rules:nix_toolchain_type",
    visibility = ["//visibility:public"],
)
