# template-moon 重构方案（重切版：模板仓库保持简单）

> 依据：`nixos-config/docs/coding/AIRGAP-CI.md`。
>
> **重切决策**（2026 与用户确认）：模板仓库的职责边界 = 让 `moon generate` 产出
> **能构建、能测试、能 lint 的项目** + **离线安全由构造保证**。AIRGAP-CI 中的
> 工作区级基建（`.prototools`、toolchains、WARM/COLD 门控、Forgejo CI）**移出模板
> 仓库**，归消费者工作区 / nixos-config。目标：仓库尽可能简单，便于理解与维护。

---

## 0. 范围边界

**纳入**：
- 四语言模板（python/golang/rust/typescript）能产出可构建、可测试的项目；
- 离线安全「由构造保证」（零依赖 / 版本确定 / 统一包管理器）；
- 最小静态测试（L0）+ 生成 E2E（L1）。

**移出**（归工作区 / nixos-config，本仓库不实现）：
- `just workspace` recipe 及 6 产物（`.prototools`/`toolchains.yml`/`check-store.sh`/`env.sh`/`ci.yaml`/根 `package.json`）；
- WARM/COLD 门控与离线环境变量注入；
- Forgejo CI workflow；
- L2 air-gap 门控测试。

**保持不变**：
- `flake.nix`（nixpkgs 的 proto/moon 对 dev shell 足够；air-gap 钉死是工作区的事）；
- `justfile`（现有 `init`/`init_generator`/`astro-*` 不动；不新增 `workspace`/`init-local`/`e2e`）；
- `proto/`、`golang-inplace-proto/`、`astro/` 模板（离线限制仅在 README 标注）。

---

## 1. 问题清单（P0 依据）

| # | 问题 | 严重度 | 处置 |
|---|------|--------|------|
| P1 | `golang/` 无 `go.mod`、无源码、无测试，生成的项目不可构建 | 高 | §3.2 补齐 |
| P2 | 缺 `rust/` 模板 | 高 | §3.3 新建 |
| P3 | `typescript/` 内容用 `[name]` 占位。moon 只在**路径**替换 `[varName]`，内容需 Tera `{{ varName }}`；实测生成 `"name": "[name]"`、import 路径坏掉 → vitest 必失败 | 高 | §3.4 修复 |
| P4 | typescript 用 pnpm，astro 路径用 bun；moon javascript toolchain 一个工作区只认一个 `packageManager`，冲突 | 中 | §3.4 统一 bun |
| P7 | python `moon.yml` fileGroups/inputs 引用 `uv.lock`，模板不带 lockfile → missing-input 告警 | 低 | §3.1 移除 |
| P10 | `golang/moon.yml` 含 `proto-generate`（依赖外部 `moonx`）与 proto fileGroup——基础 golang 模板不应承担 proto 职责 | 低 | §3.2 移除 |
| P11 | python `:test` 带 `--benchmark-skip`，但依赖组无 pytest-benchmark → pytest usage error（实测 uv exit 4） | 高 | §3.1 去掉 |
| P12 | python 自定义依赖组（test/lint/type）不被 `uv sync`/`uv run` 默认同步 → `uv run pytest/mypy/ptw` 全部 spawn 失败 | 高 | §3.1 加 `--group` |
| P13 | python smoke 测试仅 `fast`+`smoke` 标记，被 `:test` 的 `-m '(stone or stable or alpha)'` 全部排除（0 个测试执行） | 中 | §3.1 补 `stable` |

> P8（proto 系依赖 `@latest`/buf 远程插件）、P5/P6/P9（工作区/CI 相关）随范围调整移出或标注，不在 P0。

---

## 2. 目标结构

```
template-moon/
├── python/                     # 修复（P7/P11/P12/P13）
├── golang/                     # 补齐（P1/P10）
├── rust/                       # 新建（P2）
├── typescript/                 # 修复（P3/P4 + test task）
├── proto/ · golang-inplace-proto/ · astro/   # 保持原样
├── scripts/
│   ├── test-static.py          # L0 静态（结构/YAML/[name] 残留）
│   └── test-templates.py       # L1 生成 E2E（generate + 文件断言；任务尽力而为）
├── justfile · flake.nix        # 不变
└── README.md / AGENTS.md       # 更新（quickstart + 离线限制标注）
```

---

## 3. 模板修复明细（P0）

### 3.1 `python/`（P7/P11/P12/P13）

- `moon.yml`：
  - `fileGroups.sources` 与 `install`/`dev` 的 inputs 移除 `uv.lock`（P7）。
  - `test`：`uv run --group test pytest tests --no-cov -m '(stone or stable or alpha)' -n 4`
    —— 去 `--benchmark-skip`（P11）、加 `--group test`（P12）。
  - `watch`：`uv run --group test ptw ...`（P12）。
  - `type-check`：`uv run --group type mypy ./src`（P12）。
  - `check` 保持 `deps: [lint, type-check]`（不改语义；test 由 L1/CI 单独跑）。
- `tests/test_smoke.py`：`test_import` 追加 `@pytest.mark.stable`（P13）。
- `README.md`：补「首次 `uv sync` 生成 `uv.lock` 后提交入库」；保留 Cython 双模式、prek 段落。
- 其余（pyproject/setup.py/.pre-commit-config/src 结构）不动。

### 3.2 `golang/`（P1/P10）

新增：
- `go.mod`：`module {{name}}` + `go 1.27`（对齐钉死的 go 1.27.1；裸 module path）。
- `{{name}}.go`：`package {{name}}`，导出 `Greet(name string) string`。
- `{{name}}_test.go`：表驱动 smoke 测试（标准库，零第三方依赖）。

`moon.yml`：删除 `proto` fileGroup 与 `proto-generate` task（P10）；其余
（test/test-race/test-coverage/lint(`go fmt`)/tidy/build/build-debug/build-release/check）保留。
`template.yml`：描述 "Go 1.25.0" → "Go 1.27"。

### 3.3 `rust/`（P2，新建）

```
rust/
├── template.yml        # 变量 name，destination /packages/[name]
├── moon.yml
├── Cargo.toml          # name="{{name}}" edition="2024"，[dependencies] 为空
├── src/lib.rs          # pub fn greet(name: &str) -> String
├── tests/smoke.rs      # use {{name}}::greet 集成测试
├── .gitignore           # /target
└── README.md
```

`moon.yml` tasks：build / build-release / test(`cargo test`) / lint(`cargo clippy --all-targets -- -D warnings`) /
fmt(`cargo fmt --all -- --check`) / fmt-fix / check(`deps: [lint, test]`) / clean。
fileGroups：sources=`src/**`+`Cargo.toml`；tests=`tests/**`。

约束：
- **不带 `rust-toolchain.toml`**（rustup 会绕过 proto 钉死）；
- **零第三方依赖**（crates.io 无 gca 镜像）；
- edition 2024 要求 rust ≥ 1.85，钉死 1.97.1 满足。

### 3.4 `typescript/`（P3/P4 + test task）

- `package.json`：`"name": "[name]"` → `"{{name}}"`（P3）；加 `"packageManager": "bun@1.2"`（P4）；devDependencies 不变。
- `tests/test_smoke.ts`：import `'../src/[name]/index'` → `'../src/{{name}}/index'`（P3）。
- `src/[name]/index.ts`：头注释 `[name]` → `{{name}}`（P3）。
- `README.md`：`[name]`→`{{name}}`；pnpm 段落 → bun + 根 workspaces 说明。
- `moon.yml`：
  - **新增 `test`**：`bunx vitest run`（inputs sources+tests）。
  - `typecheck`/`lint`/`build`：`pnpm exec X` → `bunx X`（P4）。
  - `install`：`bun install --frozen-lockfile`（inputs 仅 `package.json`）。
  - `dev`：`bun install`。
  - `run`：`bunx tsx src/{{name}}/index.ts`（修正原 `src/index.ts` 路径错误）。
  - `check` deps：`[lint, typecheck]` → `[lint, typecheck, test]`（check 成为真门）。
- `tsconfig.json`/`eslint.config.js`/`.gitignore` 不变。

---

## 4. 离线安全「由构造保证」（零成本）

- rust / golang **零第三方依赖**（crates.io、GOPROXY 无 gca 镜像）→ 生成物离线天然可构建；
- rust **不带 `rust-toolchain.toml`** → proto 钉死生效；
- JS **统一 bun** → 与 astro 路径不冲突；TS 依赖经 gca npmjs（已部署）；
- 无 `@latest`、无远程插件、无 git 依赖 → 构建期行为确定。

> 边界：python/TS 的**运行时依赖**（typer/vitest 等）离线仍需工作区镜像配置
> （`UV_*` / gca npmjs）——那是工作区/nixos-config 的事；模板只保证包定义正确 + 构建期确定。

---

## 5. 测试

| 层 | 脚本 | 验证 | 状态 |
|----|------|------|------|
| L0 | `scripts/test-static.py` | 结构 / YAML 可解析 / `[name]` 内容残留 | 保留（裁掉 workspace 产物两组） |
| L1 | `scripts/test-templates.py` | `moon generate` + 关键文件断言；任务执行**尽力而为**（工具不在 PATH 则警告跳过） | 保留（裁掉 `just workspace` 步骤） |
| L2 | — | air-gap 门控 | **移出范围**（归工作区/nixos-config） |

- L0 是回归门：模板改动后秒级跑，抓结构/占位残留回归。
- L1 的 `moon generate` 只需 moon+proto（flake 提供）；`moon run` 需 go/cargo/bun/uv 在 PATH
  —— 缺则警告跳过（生成+文件断言仍验证），有则真实跑测试。

---

## 6. 实施顺序

1. **M1**：golang 补齐（§3.2）+ rust 新建（§3.3）。
2. **M2**：typescript 修复（§3.4）+ python 修复（§3.1）。
3. **M3**：裁剪测试脚本（L0 去 workspace 两组；L1 去 `just workspace` 步骤 + 工具守卫），跑 L0 至全绿。
4. **M4**：README/AGENTS.md 更新（quickstart + 离线限制标注）。

flake / justfile / proto 系 / astro 不动。

---

## 7. 风险与遗留

1. **crates.io / GOPROXY 无 gca 镜像** → go/rust 模板零依赖规避；带依赖的项目归工作区/nixos-config 立项。
2. **TS 依赖**经 gca npmjs（已部署）；路径不符时工作区侧用 registry 配置对齐。
3. **python/TS 运行时依赖**离线需工作区镜像（`UV_DEFAULT_INDEX` / bun registry）——模板不处理。
4. **proto 系/astro** 的 `@latest`/buf 远程插件离线不可用——README 标注，不解决。
5. **moon 版本**：flake 用 nixpkgs moon（本机 2.6.7）；工作区 air-gap 钉死 2.5.6 是工作区侧版本对齐问题，不影响模板正确性。