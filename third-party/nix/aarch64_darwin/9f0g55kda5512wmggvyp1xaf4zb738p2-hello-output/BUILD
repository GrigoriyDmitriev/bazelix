load("//rules:nix.bzl", "nix_blob", "nix_copy")

nix_blob(
    name = "hello_msg_blob",
    nix_store_path = "/nix/store/9f0g55kda5512wmggvyp1xaf4zb738p2-hello-output",
    nar_group = "//third-party/nix/aarch64_darwin/nars:hello_msg_nar_group",
    derivation_ref = "/nix/store/hih2zvxdz7bv8c4gwl10hk9p3nh2i9b1-hello-output.drv",
    visibility = ["//visibility:public"],
)

nix_copy(
    name = "hello_msg",
    nix_blob = ":hello_msg_blob",
    visibility = ["//visibility:public"],
)
