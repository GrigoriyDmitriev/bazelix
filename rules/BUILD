load("@bazel_skylib//:bzl_library.bzl", "bzl_library")

bzl_library(
    name = "nix",
    srcs = ["nix.bzl"],
    visibility = ["//visibility:public"],
)

# Toolchain type for the nix binary.
toolchain_type(
    name = "nix_toolchain_type",
    visibility = ["//visibility:public"],
)
