load("//rules:nix.bzl", "nix_blob", "nix_copy")

nix_blob(
    name = "hello_msg_blob",
    nix_store_path = "/nix/store/cfiyvnaf30qyavpbw864pyilxjx4s8ip-hello-output",
    nar_group = "//third-party/nix/amd64_linux/nars:hello_msg_nar_group",
    derivation_ref = "/nix/store/znjpl7nwlbg426r03yzfskpfvrxk3961-hello-output.drv",
    visibility = ["//visibility:public"],
)

nix_copy(
    name = "hello_msg",
    nix_blob = ":hello_msg_blob",
    visibility = ["//visibility:public"],
)
