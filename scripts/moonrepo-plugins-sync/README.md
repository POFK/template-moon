# moonrepo-plugins-sync
Mirrors the [proto](https://moonrepo.dev/docs/proto) tool plugins (`.wasm`) into an
S3-compatible bucket so **air-gapped CI** can load them. This is the **fallback**
path — the workspace `.prototools` primarily loads plugins from the gca gh mirror
(`mirror.svc.datalab/gh/…`); see “Wiring the mirror into proto” below.
## Why this exists

`proto` loads its language plugins (go / node / python / rust / moon) through
built-in OCI locators such as `registry://ghcr.io/moonrepo/python_tool:0.16.0`.
Reading proto's source (`crates/core/src/loader.rs`, `crates/warpgate/src/
protocols/{oci,github}.rs`) shows two facts that decide the whole design:

- **`registry://` (OCI) and `github://` locators connect to `ghcr.io` /
  `api.github.com` directly.** They are *not* touched by `[settings.url-rewrites]`
  (only `https://` URL locators get rewritten), so a mirror cannot intercept them.
- **`https://` URL locators are the only form `url-rewrites` and offline mode
  honour.**

So the only air-gap-viable plugin distribution is: download each plugin's
`.wasm` once, host it on your own S3 bucket, and point proto at it with
`[plugins.tools] <tool> = "https://<your-s3>/…wasm"`. This tool does the
download / verify / upload half of that.

## Build

```bash
cd scripts/moonrepo-plugins-sync
go build -o moonrepo-plugins-sync ./cmd/moonrepo-plugins-sync
# or: go run ./cmd/moonrepo-plugins-sync …
```

Dependencies: `spf13/cobra` (CLI) and `BurntSushi/toml` (config). Nothing else.

## Quick start

```bash
# 1. Generate a config file (proto 0.64.0 plugin set + sha256 baseline)
./moonrepo-plugins-sync init

# 2. Add credentials to the repo-root .env (git-ignored). The tool loads
#    ./.env automatically (override with --env-file); the S3 endpoint is
#    already set in config.toml:
#      AWS_ACCESS_KEY_ID=…
#      AWS_SECRET_ACCESS_KEY=…
#    If your S3 host is not covered by NO_PROXY, bypass the proxy for it:
export NO_PROXY="$NO_PROXY,buzhou-02.s3.datalab"

# 3. Download + verify + upload in one step
./moonrepo-plugins-sync sync

# 4. Confirm the mirror matches upstream
./moonrepo-plugins-sync checksum --s3
```

## Configuration

`config.toml` (created by `init`) declares **which languages/plugins to mirror**
and the **destination**. Precedence: built-in defaults < config file < env vars.

```toml
proto_version = "0.64.0"          # informational: which proto the pins match

[s3]
endpoint = "http://buzhou-02.s3.datalab:9000"  # or S3_ENDPOINT; required for upload
bucket   = "moon-ci-env"          # or S3_BUCKET
prefix   = "moonrepo-plugins"     # or S3_PREFIX

[source]
base = "https://github.com/moonrepo/plugins/releases/download"

[[plugin]]                        # one block per language/tool
tool    = "python"
plugin  = "python_tool"
version = "0.16.0"
sha256  = "376afe1f…"             # optional; verified on every download
```

| Setting | Config key | Env override |
|---|---|---|
| S3 endpoint | `[s3].endpoint` | `S3_ENDPOINT` |
| S3 bucket | `[s3].bucket` | `S3_BUCKET` |
| S3 key prefix | `[s3].prefix` | `S3_PREFIX` |
| Release source | `[source].base` | — |
| Access key / secret | *(never in config)* | `AWS_ACCESS_KEY_ID` / `AWS_SECRET_ACCESS_KEY` |
| Region | — | `AWS_REGION` (default `us-east-1`) |

**Secrets are environment-only** and never written to the config file. Put them
in the repo-root `.env` (git-ignored); the tool loads `./.env` automatically
(override with `--env-file`), and real environment variables take precedence.
The HTTP client honours `HTTPS_PROXY` / `NO_PROXY` (Go `ProxyFromEnvironment`),
so GitHub downloads can go through a proxy while the LAN S3 endpoint is bypassed
via `NO_PROXY`.

## Commands

| Command | Purpose |
|---|---|
| `init` | Write a default `config.toml` (refuses to overwrite). |
| `list` | Show configured plugins, versions, sha256 and target S3 URLs. |
| `validate` | Check config + env without network access. |
| `download` | Download + verify; `--cache-dir` writes the `.wasm` files. |
| `upload` | Download + verify + upload to S3 (with read-back check). |
| `checksum` | Print sha256 per plugin; `--s3` fails if the mirror differs. |
| `sync` | `download` + `upload` in one step. |

Common flags: `--config <path>`, `--tool <a,b>` (subset), `--dry-run` (plan only),
`--timeout <dur>` (default 5m). Every network operation runs under the timeout
and verifies the WebAssembly magic bytes plus the configured sha256; uploads are
read back and byte-compared.

## Version provenance (important)

Plugin versions default to the set **built into proto 0.64.0**
(`crates/core/src/config.rs`, `find_debug_locator_with_fallback`):

| tool | plugin | version |
|---|---|---|
| go | go_tool | 0.17.0 |
| node | node_tool | 0.18.0 |
| python | python_tool | 0.16.0 |
| rust | rust_tool | 0.14.0 |
| moon | moon_tool | 0.5.0 |

The `sha256` values in `config.toml` are the **authoritative digests of the
released `.wasm` files**. Do **not** trust the upstream `.sha256` sidecar assets:
they are systematically stale (they hash a pre-release artifact, not the shipped
`.wasm`), so this tool verifies against the recorded wasm digest and treats the
sidecar as advisory only.

## Wiring the mirror into proto

The workspace `.prototools` loads plugins from the **gca gh mirror** (primary):
`https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/<tag>/<asset>`,
which transparently proxies the github.com release assets. The S3 bucket this
tool maintains is the **fallback**; `.prototools` keeps both URL sets, with the
S3 block commented out — swap the comment blocks to revert.

proto's plugin loader uses rustls (webpki-roots) and does **not** read the system
CA store, so an internal-CA https endpoint needs `root-cert` (a `.pem`, resolved
relative to `.prototools`). The Datalab root CA signs both `mirror.svc.datalab`
and `console.s3.datalab`, so one root-cert covers both:

```toml
[settings.http]
root-cert = "certs/datalab-root-ca.pem"

[plugins.tools]
# primary: gca gh mirror
go     = "https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/go_tool-v0.17.0/go_tool.wasm"
moon   = "https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/moon_tool-v0.5.0/moon_tool.wasm"
node   = "https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/node_tool-v0.18.0/node_tool.wasm"
python = "https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/python_tool-v0.16.0/python_tool.wasm"
rust   = "https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/rust_tool-v0.14.0/rust_tool.wasm"
# fallback (commented out in .prototools): S3 via this tool
# go = "https://console.s3.datalab/moon-ci-env/moonrepo-plugins/go_tool-v0.17.0.wasm"
# … node / python / rust / moon likewise
```

`list` prints the S3 target URLs. `[plugins.tools]` is security-sensitive, so
proto gates it behind trust: the dev shell sets `PROTO_TRUSTED_PATHS`, or set
`CI=1` in CI.
## Air-gap verification

```bash
# Clean PROTO_HOME, no ghcr.io traffic expected:
PROTO_HOME=/tmp/proto-airgap proto install   # plugins resolve from the gh mirror, toolchains via mirror
PROTO_OFFLINE=1 proto status                 # warm-cache path
```

Expect **no** `ghcr.io` / `api.github.com` connections; plugins come from the
gca gh mirror (S3 as fallback), toolchains from the gca mirror.

## Maintaining / upgrading proto

When proto is upgraded, the built-in plugin versions may change (e.g. proto
0.65.0 bumped node_tool to 0.18.1 and rust_tool to 0.14.1). Update `config.toml`:

1. Bump each `[[plugin]]` `version` to the new proto's built-in version.
2. Re-run `sync` (it re-verifies against the `sha256` field — update those too if
   you pin them) and refresh the `[plugins.tools]` URLs in `.prototools`.

The tool is config-driven for exactly this reason: no code change is needed to
track a new proto release, only the config file.
## Verifying the plugin set against the flake-pinned proto

`config.toml` and the `.prototools` `[plugins.tools]` URLs are snapshots; when the
flake bumps proto they silently drift. Two subcommands close that loop by
extracting the authoritative table from the proto source that nix builds:

- `urls-parse --source <proto src tree> [--version V]` parses
  `crates/core/src/config.rs` (the `tools.insert(Id::raw(..), find_debug_locator_with_fallback(..))`
  table) into JSON with tool/plugin/version plus the derived github release URL
  and `registry://` locator. Loop-variable ids (java, node_depman) parse with an
  empty tool; proto's own `proto_tool`/`schema_tool` are internal and excluded.
  A tree whose pattern no longer matches yields a hard error, never a silent
  empty set.
- `check --source <src> --version V [--prototools .prototools] [--config config.toml]`
  compares the parsed set against `config.toml` and the `.prototools` mirror
  URLs and exits non-zero on any drift. `[check] allow_override` maps tools
  On drift it also prints a paste-ready corrected `[plugins.tools]` block:
  the mirror base is preserved verbatim, only the `-v<version>` segment
  changes, and allow-override tools are compared against their expected
  version instead of the built-in one.

The root justfile wires this into `check-plugin-set`: it takes `proto --version`
from the nix shell, fetches the matching source tarball from the gca mirror
(cached under `$XDG_CACHE_HOME/moonrepo-plugins-sync/<ver>/`), and runs `check`.
Run it after any flake bump of proto; CI should run it as a gate.
