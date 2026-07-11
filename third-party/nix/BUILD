config_setting(
    name = "aarch64_darwin",
    constraint_values = [
        "@platforms//cpu:aarch64",
        "@platforms//os:osx",
    ],
)

config_setting(
    name = "amd64_linux",
    constraint_values = [
        "@platforms//cpu:x86_64",
        "@platforms//os:linux",
    ],
)

alias(
    name = "hello",
    actual = select({
        ":aarch64_darwin": "//third-party/nix/aarch64_darwin/srhnlxadg479lhf3r6ijjc0arsxaimzs-hello-2.12.3:hello",
        ":amd64_linux": "//third-party/nix/amd64_linux/nm7p8wxflggcwxfzayhysq4z6a1wg373-hello-2.12.3:hello",
        "//conditions:default": "//third-party/nix/aarch64_darwin/srhnlxadg479lhf3r6ijjc0arsxaimzs-hello-2.12.3:hello",
    }),
    visibility = ["//visibility:public"],
)

alias(
    name = "hello-msg",
    actual = select({
        ":aarch64_darwin": "//third-party/nix/aarch64_darwin/9f0g55kda5512wmggvyp1xaf4zb738p2-hello-output:hello_msg",
        ":amd64_linux": "//third-party/nix/amd64_linux/cfiyvnaf30qyavpbw864pyilxjx4s8ip-hello-output:hello_msg",
        "//conditions:default": "//third-party/nix/aarch64_darwin/9f0g55kda5512wmggvyp1xaf4zb738p2-hello-output:hello_msg",
    }),
    visibility = ["//visibility:public"],
)

alias(
    name = "librdkafka",
    actual = select({
        ":aarch64_darwin": "//third-party/nix/aarch64_darwin/d5mlcscd4csm3nx1d13mqd7hy5y5ql6m-rdkafka-2.13.0:librdkafka",
        ":amd64_linux": "//third-party/nix/amd64_linux/mjzyfp7ma063vziib6c3l2zapgx4318c-rdkafka-2.13.0:librdkafka",
        "//conditions:default": "//third-party/nix/aarch64_darwin/d5mlcscd4csm3nx1d13mqd7hy5y5ql6m-rdkafka-2.13.0:librdkafka",
    }),
    visibility = ["//visibility:public"],
)
