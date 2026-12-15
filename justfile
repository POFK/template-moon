template_locator := "generator:\n  templates:\n    - 'git://github.com/POFK/template-moon#master'"

default:
    @just --list

# add generator from git://github.com/POFK/template-moon#master
init_generator:
    @echo "add templates locator..."
    @echo "{{template_locator}}" >> .moon/workspace.yml

# init moon repo and add generator from git://github.com/POFK/template-moon#master
init:
    moon init --yes
    just init_generator

# 为 astro 项目准备工作区前置: .moon/toolchains.yml (javascript+bun) 与
# .moon/tasks/tag-astro.yml、tag-shadcn.yml (extends moon 官方 preset)。幂等。
astro-workspace:
    mkdir -p .moon/tasks
    [ -f .moon/toolchains.yml ] && echo ".moon/toolchains.yml 已存在 — 请手动确认其中包含 javascript (packageManager: 'bun') 与 bun" || printf '%s\n' \
        '# 工作区级 toolchain 配置' \
        'javascript:' \
        "  packageManager: 'bun'" \
        'bun: {}' > .moon/toolchains.yml
    [ -f .moon/tasks/tag-astro.yml ] || printf '%s\n' \
        '# 继承 moon 官方 astro 任务 preset' \
        "extends: 'https://raw.githubusercontent.com/moonrepo/moon-configs/master/javascript/astro/tasks.yml'" > .moon/tasks/tag-astro.yml
    [ -f .moon/tasks/tag-shadcn.yml ] || printf '%s\n' \
        '# 继承 moon 官方 shadcn 任务 preset' \
        "extends: 'https://raw.githubusercontent.com/moonrepo/moon-configs/master/javascript/shadcn/tasks.yml'" > .moon/tasks/tag-shadcn.yml
    echo "astro 工作区前置已就绪"

# 生成一个 astro 项目: 工作区前置 + moon generate astro
astro:
    just astro-workspace
    moon generate astro
    @echo "→ 生成后进入 packages/<项目名> 目录执行 just init 完成初始化"

# 写入工作区级 .moon/toolchains.yml: 启用 moon 工具链层, 版本经 versionFromPrototools
# (默认 true) 继承自根 .prototools, 工具本体复用 proto store。全部工具链插件指向 gca
# 镜像 (github.com/ghcr 内网不可达; 镜像代理 github release 资产); 版本钉住 moon 2.5.6
# 默认插件版本 (go_toolchain-v1.5.1 等), 升级 moon 后需核对同步。幂等。
toolchains:
    mkdir -p .moon
    [ -f .moon/toolchains.yml ] && echo ".moon/toolchains.yml 已存在 — 请手动确认与模板一致 (plugin 镜像 URL、版本继承 .prototools)" || printf '%s\n' \
        '# 工作区级工具链配置: 版本继承自根 .prototools (versionFromPrototools 默认 true),' \
        '# 工具本体复用 proto store; 插件指向 gca 镜像 (github.com 不可达)。' \
        'go:' \
        "  plugin: 'https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/go_toolchain-v1.5.1/go_toolchain.wasm'" \
        'rust:' \
        "  plugin: 'https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/rust_toolchain-v1.0.9/rust_toolchain.wasm'" \
        'javascript:' \
        "  packageManager: 'bun'" \
        "  plugin: 'https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/javascript_toolchain-v1.3.1/javascript_toolchain.wasm'" \
        'bun:' \
        "  plugin: 'https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/bun_toolchain-v1.0.4/bun_toolchain.wasm'" \
        'unstable_python:' \
        "  plugin: 'https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/python_toolchain-v0.3.0/python_toolchain.wasm'" \
        'unstable_uv:' \
        "  plugin: 'https://mirror.svc.datalab/gh/moonrepo/plugins/releases/download/python_uv_toolchain-v0.1.5/python_uv_toolchain.wasm'" > .moon/toolchains.yml
    echo "toolchains 配置已就绪"
# 依次安装 .prototools 顶部钉住的工具链（moon/node/python/go/rust）。
# 需在 nix develop 内运行（依赖 gca 导出的 RUSTUP_*/UV_* 等环境变量）。
# 不用裸 `proto install`（会加载未代理的内置工具插件而卡死），也不用
# `proto status --json` 探测（status 同样要加载插件，冷缓存下更慢）——
# 直接解析 .prototools 顶层键，零额外网络请求。
install-toolchains:
    @if [ -z "${RUSTUP_DIST_SERVER:-}" ]; then echo "⚠️ 不在 nix develop 内运行：rust 可能因缺少 RUSTUP_DIST_SERVER 而失败" >&2; fi
    @for t in $(sed -n '1,/^\[/p' .prototools | grep -oE '^[A-Za-z][A-Za-z0-9_-]*[[:space:]]*=' | tr -d ' ='); do \
        echo "==> proto install $t"; \
        proto install "$t" || exit 1; \
    done
