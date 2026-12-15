# {{name}}

Basic TypeScript package template for a moon monorepo (package manager: bun).

## Requirements

Ensure `.moon/toolchains.yml` in your workspace root contains:

```yaml
javascript:
  packageManager: 'bun'
bun: {}
node: {}
```

And the workspace root `package.json` declares bun workspaces:

```json
{ "private": true, "workspaces": ["packages/*"] }
```

## Usage

```bash
# Generate a new package from this template
moon generate typescript
# → Package name? my-package

# Install dependencies (workspace root)
bun install

# Run tasks (syntax: moon run <project>:<task>)
moon run my-package:test
moon run my-package:typecheck
moon run my-package:lint
moon run my-package:check
moon run my-package:build
```

## Structure

- `src/` — source code
- `tests/` — vitest tests
- `tsconfig.json` — standalone TypeScript config (no root extends)
- `eslint.config.js` — ESLint flat config with typescript-eslint

## Notes

- **bun workspaces**: bun reads the `workspaces` field from the root
  `package.json` (no separate workspace file needed).
- **lockfile**: the first `bun install` generates `bun.lock`; commit it.
- **跨项目引用**: 使用 `paths` + `include` 直接引用源码，避免 `composite`/`references`
  的 build 顺序问题。
- **moon run 语法**: `moon run <project>:<task>`（如 `moon run my-package:test`）。
