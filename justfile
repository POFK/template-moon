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
