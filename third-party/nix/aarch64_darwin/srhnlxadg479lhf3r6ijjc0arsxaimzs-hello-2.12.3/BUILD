load("//rules:nix.bzl", "nix_blob", "nix_copy")

nix_blob(
    name = "hello_blob",
    nix_store_path = "/nix/store/srhnlxadg479lhf3r6ijjc0arsxaimzs-hello-2.12.3",
    nar_group = "//third-party/nix/aarch64_darwin/nars:hello_nar_group",
    derivation_ref = "/nix/store/gsnnaglyb9vpvqcgw3i4czy3n892smms-hello-2.12.3.drv",
    visibility = ["//visibility:public"],
)

nix_copy(
    name = "hello",
    nix_blob = ":hello_blob",
    visibility = ["//visibility:public"],
)
