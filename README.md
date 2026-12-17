
This repository provides moon generator templates: `python` / `golang` / `rust` / `typescript` / `proto` / `golang-inplace-proto` / `astro` (used via `moon generate <name>`).

### init a new monorepo

```bash
nix develop github:POFK/template-moon
# or
nix develop github:POFK/template-moon#fhs
# or (homelab/离线网：gca 镜像路由等内网专属环境变量)
nix develop github:POFK/template-moon#airgap
```

and the run

```bash
just init
```

### without nix

Install [moon](https://github.com/moonrepo/moon) (official install script or your package manager) and `just`; additionally install the toolchains for the languages you use (`go`, `uv`, `buf` + `protoc-gen-go*`).

Then run what `just init` does:

```bash
moon init --yes
printf "generator:\n  templates:\n    - 'git://github.com/POFK/template-moon#master'\n" >> .moon/workspace.yml
```

Everything else (`moon generate python`, …) works exactly as above.
### using template

edit the `.moon/workspace.yml`
```
generator:
  templates:
    - 'git://github.com/POFK/template-moon#master'
```

#### add a python package

```bash
moon generate python
```

It will create a new package directory at packages/[name]

You can use the following commands to add python related toolchains for moon@2.0.0-rc.0

```bash
moon toolchain add unstable_python
moon toolchain add unstable_uv
```

### astro static site

```bash
# one-time workspace prerequisites (toolchains + preset tag files)
just astro-workspace

# generate a new astro project (prompts for the name)
just astro            # = just astro-workspace + moon generate astro
# or
moon generate astro

# inside the generated project: full initialization (scaffold, deps, config, shadcn)
cd packages/<name>
just init

# build / dev via moon tasks
moon run <name>:check
moon run <name>:build
```

初始化流程与模板说明见 `astro/README.md`。
### golang

#### enable gowork

```bash
go work init
```
