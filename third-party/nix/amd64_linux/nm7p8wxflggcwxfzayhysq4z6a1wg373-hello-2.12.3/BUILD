load("//rules:nix.bzl", "nix_blob", "nix_copy")

nix_blob(
    name = "hello_blob",
    nix_store_path = "/nix/store/nm7p8wxflggcwxfzayhysq4z6a1wg373-hello-2.12.3",
    nar_group = "//third-party/nix/amd64_linux/nars:hello_nar_group",
    derivation_ref = "/nix/store/0j6kpwz4dm9964pssxn1zf5vql05y3fl-hello-2.12.3.drv",
    visibility = ["//visibility:public"],
)

nix_copy(
    name = "hello",
    nix_blob = ":hello_blob",
    visibility = ["//visibility:public"],
)
