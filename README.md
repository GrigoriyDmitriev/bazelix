# Bazelix. Nix <-> Bazel integration layer.
Just an MVP, not a production-ready solution.
I'd be happy if someone gets inspired by this.

AI-assisted. README and TASK are human-made tho.

## Preamble

Few months ago I stubled on the article by Tweag describing problems of integrating 
rules_nixpkgs with remote execution. To be short, the key problem with such setup
using rules_nixpkgs is that, citing "rules_nixpkgs still installs dependencies locally, while the build happens on another machine, which will not have those paths available, so it will inevitably fail."
(https://www.tweag.io/blog/2024-02-29-remote-execution-rules-nixpkgs/)

I've also discovered a wonderful talk on BazelCon by Artem Leshchev (https://www.youtube.com/watch?v=HI7LwgyOQO4). Ideas described there are simillar (I guess?) to what I implemented here.

So I tried to approach the problem in the new way.

## The big ideas

1. Artefacts that are used in Bazel build should be present in bazel-out 
2. Bazel should be able to rebuild missing paths in nix store
3. Avoid nix evaluation as much as possible, use direct store paths for realisation

(1) and (2) together should be enough to enable remote execution (of course if multi-user nix and /nix/store are present and available in the sandbox)

(3) realising direct nix store paths is just much faster than evaluating nix first

(2) and (3) together force the implementation to store .drv files (or nar files for .drv files) directly in Bazel repo

So the final flow is something like this:

Describe repo targets in nix flake ->

Call generator to generate such targets and commit it into the repo ->

Build stuff via Bazel

## Implementation

### Bazel rules

`nix_nar` describes .nar and .narinfo files

`nix_nar_group` describes set of `nix_nar` that builds a directory usable for `nix copy --all --from ...`

`nix_blob` describes a way to construct the script to rebuild the /nix/store path whereever the execution happens if the path is missing (uses the result of `nix_nar_group`)

`nix_copy` calls the script from `nix_blob` and copies the files from the path in /nix/store to outputs

Anything else that Bazel uses should be a downstream of `nix_copy`.
Probably there also should be a `nix_copy` alternative for full runtime closure.

### Nix repo description

Right now there are only 3 functions used for repo structure generation.

`mkBlob` takes alias name and derivation. Returns attrset with name, derivation.drvPath and type "blob" (this one is kinda useless)

`mkCopy` takes alias name and derivation. Returns attrset with name, derivation.drvPath and type "copy"

`mkRepo` takes set of platforms for generation and a function from platform to set of derivations

So example output looks like this
```sh
> nix eval path:nix#repo --json
```

```json
{
  "aarch64-darwin": [
    {
      "alias-name": "hello",
      "bazelix-type": "copy",
      "derivation-ref": "/nix/store/gsnnaglyb9vpvqcgw3i4czy3n892smms-hello-2.12.3.drv"
    },
    {
      "alias-name": "librdkafka",
      "bazelix-type": "copy",
      "derivation-ref": "/nix/store/gk7yq7jwc6bajdblriza19ph9lql89zb-rdkafka-2.13.0.drv"
    },
    {
      "alias-name": "hello-msg",
      "bazelix-type": "copy",
      "derivation-ref": "/nix/store/hih2zvxdz7bv8c4gwl10hk9p3nh2i9b1-hello-output.drv"
    }
  ],
  "x86_64-linux": [
    {
      "alias-name": "hello",
      "bazelix-type": "copy",
      "derivation-ref": "/nix/store/0j6kpwz4dm9964pssxn1zf5vql05y3fl-hello-2.12.3.drv"
    },
    {
      "alias-name": "librdkafka",
      "bazelix-type": "copy",
      "derivation-ref": "/nix/store/3m0blqffk7w2fwpz32zqp6a7qhsgsp7v-rdkafka-2.13.0.drv"
    },
    {
      "alias-name": "hello-msg",
      "bazelix-type": "copy",
      "derivation-ref": "/nix/store/znjpl7nwlbg426r03yzfskpfvrxk3961-hello-output.drv"
    }
  ]
}
```

### Generator

Calls 
1. `nix derivation show` to get /nix/store output path for `nix_blob`
2. `nix copy --derivation --to ...` to get all the .nar and .narinfo files, and organizes them

Built and called with nix
Arguments are path to the flake, target attribute, and path for generation in the repo
```sh
> nix run path:nix#bazelix-gen -- "$(pwd)/nix/flake.nix" repo third-party/nix
```

This one creates a repo structure that looks like this
```
third-party/nix
├── aarch64_darwin
│   ├── 9f0g55kda5512wmggvyp1xaf4zb738p2-hello-output
│   │   └── BUILD
│   ├── d5mlcscd4csm3nx1d13mqd7hy5y5ql6m-rdkafka-2.13.0
│   │   └── BUILD
│   ├── nars
│   │   ├── 00bqi5dlkl8q532fxgpn4a9sazc9rg7k
│   │   │   ├── 00bqi5dlkl8q532fxgpn4a9sazc9rg7k.narinfo
│   │   │   ├── 0zhi05cidmpccjdljlyr83in1wg91yacwlbrnnpbbxv0nr9zviw5.nar
│   │   │   └── BUILD
│   │   ├── 01gahr13mk3p411jhgxk7ab3pnl0c9yv
│   │   │   ├── 01gahr13mk3p411jhgxk7ab3pnl0c9yv.narinfo
│   │   │   ├── 0phr7gbi15dqnnnmq2jhs7y02ckskhnzdwj19p7bdwvayrp3in01.nar
│   │   │   └── BUILD
```

with additional top-level BUILD file that contains aliases like this

```python
alias(
    name = "hello",
    actual = select({
        ":aarch64_darwin": "//third-party/nix/aarch64_darwin/srhnlxadg479lhf3r6ijjc0arsxaimzs-hello-2.12.3:hello",
        ":amd64_linux": "//third-party/nix/amd64_linux/nm7p8wxflggcwxfzayhysq4z6a1wg373-hello-2.12.3:hello",
        "//conditions:default": "//third-party/nix/aarch64_darwin/srhnlxadg479lhf3r6ijjc0arsxaimzs-hello-2.12.3:hello",
    }),
    visibility = ["//visibility:public"],
)
```

## Usage

### Describe the repo in a flake

```nix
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
```

### Call generator

```sh
> nix run path:nix#bazelix-gen -- "$(pwd)/nix/flake.nix" repo third-party/nix
```

### Try building with Bazel

```sh
> bazel build //third-party/nix:hello
```
And check bazel-out for outputs
