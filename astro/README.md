# [name]

moon monorepo 的 Astro 静态站点模板:bun + Astro 7 + TypeScript 6 + Tailwind v4 + @astrojs/react + shadcn(nova / radix)。

初始化(脚手架 → 依赖 → 配置 → shadcn)由项目内 `justfile` 的 `just init` 一键完成;moon 只负责生成项目骨架与后续构建任务。

## Requirements

工作区根目录需具备以下前置(一次性)。在模板仓库根目录可用 `just astro-workspace` 自动生成:

- `.moon/toolchains.yml` 包含:
  ```yaml
  javascript:
    packageManager: 'bun'
  bun: {}
  ```
- `.moon/tasks/tag-astro.yml` 与 `.moon/tasks/tag-shadcn.yml`(extends moon 官方 preset,见仓库根 `justfile`)

## Usage

```bash
# 工作区根: 生成项目(交互式输入项目名)
just astro            # = just astro-workspace + moon generate astro
# 或手动:
moon generate astro   # 需要已配置 generator 指向本仓库

# 进入生成的项目: 完成初始化
cd packages/<name>
just init
just --list           # 查看各初始化步骤与开发命令

# 构建 / 开发(标准用法走 moon 任务, 语法: moon run <project>:<task>)
moon run <name>:check     # astro check(.astro 类型检查)
moon run <name>:build     # astro build → dist
moon run <name>:dev       # 开发服务器
moon run <name>:test      # bun test
# 项目内快捷方式: just check / just build / just dev / just test
```

## 初始化步骤(just init 分解)

1. `scaffold` — 在 `/tmp/astro-scaffold/<name>` 用 `create-astro --template minimal` 脚手架,拷回当前目录(排除模板自带 README)。不就地脚手架是因为 create-astro 拒绝向非空目录写入。
2. `deps` — `bun install`,再装 `typescript@^6`(锁定 6.x,astro check 拒绝 TS 7)、`@astrojs/check`、`@types/bun`、`tailwindcss`、`@tailwindcss/vite`、`vite`、`@astrojs/react`、`react`、`react-dom`。
3. `config` — 写 `astro.config.mjs`(react 集成 + tailwindcss vite 插件)、`tsconfig.json`(astro/strict + `@/*` 别名 + `types: ["bun"]`)、`src/styles/global.css`(Tailwind v4 入口);`.gitignore` 追加内容数据排除。
4. `shadcn-init` — `shadcn init -p nova --base radix --no-monorepo --yes`:生成 `components.json`、`src/lib/utils.ts`,给 global.css 追加主题变量。
5. `shadcn-button` — `shadcn add button`。
6. `skeleton` — 写布局 `src/layouts/main.astro`、首页 `src/pages/index.astro`、`src/lib/utils.test.ts`。

## Structure

- `src/pages/` — Astro 页面
- `src/layouts/` — 布局(引入 global.css)
- `src/components/ui/` — shadcn 组件
- `src/lib/utils.ts` — `cn()` 工具(shadcn 生成)
- `src/styles/global.css` — Tailwind v4 入口 + shadcn 主题变量
- `dist/` — 构建产物(moon build 输出)

## Notes

- **moon 依赖安装按哈希触发**:只在 `package.json` / `bun.lock` 变化时自动重装;手动删除 `node_modules` 后 moon 不会自愈,需手动 `bun install` 或 `just deps`。
- **build 任务撞名**:astro 与 shadcn 两个 preset 都定义了 `build`,继承合并时 shadcn 的会覆盖 astro 的,故 `moon.yml` 用本地任务显式覆盖为 `astro build`。
- **内容数据不入版本库**:markdown 源与 sqlite 库由 `.gitignore` 排除(liteweb 约定);markdown 源目录确定后,取消 `.gitignore` 中对应行的注释。
- **备选初始化路径**:shadcn CLI 自带 astro 模板(`shadcn init --name <name> -t astro ...`),可一步脚手架整个项目;本模板的 `just init` 实现的是 create-astro minimal 流程,二者取其一即可。
