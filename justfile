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

# TODO need to check it later
# 校验 .prototools [plugins.tools] 与 sync config.toml 是否匹配 flake 钉住 proto
# 版本的内置插件集：proto --version → gca 镜像取对应 tag 源码 tarball（按版本缓存）
# → urls-parse 解析 locator 表 → check 比对。需在 nix develop 内运行。
check-plugin-set:
    @set -euo pipefail; \
    ver=$(timeout 60 proto --version | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -1); \
    echo "==> proto $ver"; \
    cache="${XDG_CACHE_HOME:-$HOME/.cache}/moonrepo-plugins-sync/$ver"; \
    mkdir -p "$cache/src"; \
    if [ ! -f "$cache/src/crates/core/src/config.rs" ]; then \
        echo "==> fetch proto source v$ver"; \
        timeout 180 curl -sfL "https://mirror.svc.datalab/gh/moonrepo/proto/archive/refs/tags/v$ver.tar.gz" | tar xz -C "$cache/src" --strip-components=1; \
    fi; \
    cd scripts/moonrepo-plugins-sync && \
    timeout 300 go run ./cmd/moonrepo-plugins-sync check --source "$cache/src" --version "$ver" --prototools ../../.prototools --config config.toml
