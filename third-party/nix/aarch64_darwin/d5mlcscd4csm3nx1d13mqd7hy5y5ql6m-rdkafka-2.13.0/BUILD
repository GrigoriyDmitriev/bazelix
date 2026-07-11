load("//rules:nix.bzl", "nix_blob", "nix_copy")

nix_blob(
    name = "librdkafka_blob",
    nix_store_path = "/nix/store/d5mlcscd4csm3nx1d13mqd7hy5y5ql6m-rdkafka-2.13.0",
    nar_group = "//third-party/nix/aarch64_darwin/nars:librdkafka_nar_group",
    derivation_ref = "/nix/store/gk7yq7jwc6bajdblriza19ph9lql89zb-rdkafka-2.13.0.drv",
    visibility = ["//visibility:public"],
)

nix_copy(
    name = "librdkafka",
    nix_blob = ":librdkafka_blob",
    visibility = ["//visibility:public"],
)
