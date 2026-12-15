# {{name}}

Basic Rust project (edition 2024, zero third-party dependencies).

## Tasks

Run from the workspace root:

```bash
moon run {{name}}:build         # cargo build
moon run {{name}}:test          # cargo test
moon run {{name}}:lint          # cargo clippy --all-targets -- -D warnings
moon run {{name}}:fmt           # cargo fmt --all -- --check
moon run {{name}}:check         # lint + test
```

## Notes

- No `rust-toolchain.toml` on purpose: the toolchain version is pinned by the
  workspace `.prototools` (via proto), not by rustup.
- Zero dependencies keeps the package offline-friendly (crates.io is not
  mirrored by gca).
