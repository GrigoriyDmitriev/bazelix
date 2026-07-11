load("//rules:nix.bzl", "nix_blob", "nix_copy")

nix_blob(
    name = "librdkafka_blob",
    nix_store_path = "/nix/store/mjzyfp7ma063vziib6c3l2zapgx4318c-rdkafka-2.13.0",
    nar_group = "//third-party/nix/amd64_linux/nars:librdkafka_nar_group",
    derivation_ref = "/nix/store/3m0blqffk7w2fwpz32zqp6a7qhsgsp7v-rdkafka-2.13.0.drv",
    visibility = ["//visibility:public"],
)

nix_copy(
    name = "librdkafka",
    nix_blob = ":librdkafka_blob",
    visibility = ["//visibility:public"],
)
