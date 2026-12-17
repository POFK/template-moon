{
  description = "monorepo development environment";

  inputs = {
    nixpkgs.url = "github:NixOS/nixpkgs/nixos-unstable";
    flake-utils.url = "github:numtide/flake-utils";
  };

  outputs =
    {
      self,
      nixpkgs,
      flake-utils,
    }:
    flake-utils.lib.eachDefaultSystem (
      system:
      let
        pkgs = import nixpkgs { inherit system; };

        # dev shell 工具集。moon 不在 nixpkgs：由 proto 按 .prototools pin 安装，
        # nixpkgs 的 proto 仅作引导（见 protoEnv / justfile install-toolchains）。
        shellPkgs =
          pkgs: with pkgs; [
            proto
            just
            buf
            protoc-gen-go
            protoc-gen-go-grpc
            grpcurl # 类似 curl，但用于 gRPC
            rustup
            gcc # Go cgo 等 C 编译
            openssl
            zlib
            cacert # certEnv 的便携兜底
          ];

        # justfile 引导：内容经 store 路径复制，避免 heredoc 内嵌带来的
        # 转义/EOF 碰撞问题（justfile 中出现独立 EOF 行即会截断）。
        justfileSrc = pkgs.writeText "justfile" (builtins.readFile ./justfile);
        scriptAddJustfile = ''
          if [ ! -f justfile ]; then
            echo "📝 justfile not found, copying from flake..."
            cp ${justfileSrc} ./justfile
            echo "✅ justfile created."
          else
            echo "ℹ️  justfile already exists."
          fi
        '';

        # CA 信任：宿主系统 bundle 存在则优先（homelab 内部 CA 经
        # security.pki.certificateFiles 并入其中）；否则回退随 shell 提供的
        # nixpkgs cacert，保证非 NixOS/容器/CI 等主机 TLS 可用。均可外部覆盖。
        certEnv = ''
          if [ -f /etc/ssl/certs/ca-certificates.crt ]; then
            export SSL_CERT_FILE=''${SSL_CERT_FILE:-/etc/ssl/certs/ca-certificates.crt}
          else
            export SSL_CERT_FILE=''${SSL_CERT_FILE:-${pkgs.cacert}/etc/ssl/certs/ca-bundle.crt}
          fi
          export CURL_CA_BUNDLE=''${CURL_CA_BUNDLE:-$SSL_CERT_FILE}
          # nix develop 会注入指向 nix cacert 的 NIX_SSL_CERT_FILE；无条件跟随上面选定的
          # bundle，保证内部 CA（系统 bundle 分支）对 shell 内 nix 同样生效。
          export NIX_SSL_CERT_FILE=$SSL_CERT_FILE
        '';

        # proto 引导：工具链（含 moon）经 proto 安装到 $PROTO_HOME，
        # shim 目录前置 PATH（shellHook 不调用 proto/moon/buf，避免冷启动拉取卡死）。
        protoEnv = ''
          export PROTO_HOME=''${PROTO_HOME:-$HOME/.proto}
          export PATH="$PROTO_HOME/bin:$PATH"
        '';

        baseEnv = scriptAddJustfile + certEnv;

        # --- 仅 devShells.airgap：homelab/离线网专属（gca 镜像路由、proto 隔离、
        # no_proxy）。模板主体不内置内网默认值，通用开发请用 devShells.default。---
        airgapEnv = ''
          # proto trust 门控（0.63+）：默认信任 $HOME/workspace 下配置，免每仓库
          # proto trust（须绝对路径；0.65+ 忽略相对路径）。
          export PROTO_TRUSTED_PATHS=''${PROTO_TRUSTED_PATHS:-$HOME/workspace}
          # proto url-rewrites（.prototools）覆盖 go/node/python 二进制下载；
          # 以下覆盖 rust/uv/插件层（它们有各自下载器，不经 url-rewrites）。
          export RUSTUP_DIST_SERVER=''${RUSTUP_DIST_SERVER:-https://mirror.svc.datalab/rustup-dist}
          export RUSTUP_UPDATE_ROOT=''${RUSTUP_UPDATE_ROOT:-https://mirror.svc.datalab/rustup-init}
          export UV_PYTHON_INSTALL_MIRROR=''${UV_PYTHON_INSTALL_MIRROR:-https://mirror.svc.datalab/gh/astral-sh/python-build-standalone/releases/download}
          export MOON_PLUGINS_USE_URL_DIST=''${MOON_PLUGINS_USE_URL_DIST:-true}
          export MOON_TELEMETRY=''${MOON_TELEMETRY:-false}
          # moon 直接走 PATH 上的钉住工具（proto shims 已前置），跳过内嵌 proto
          # 插件集成——其宿主 API 旧于 .prototools 钉住的插件集（缺
          # load_tool_versions），加载必败。
          export MOON_TOOLCHAIN_FORCE_GLOBALS=''${MOON_TOOLCHAIN_FORCE_GLOBALS:-true}
          export PROTO_TELEMETRY=''${PROTO_TELEMETRY:-false}
          export DO_NOT_TRACK=''${DO_NOT_TRACK:-1}
          export XDG_DATA_HOME=''${XDG_DATA_HOME:-$HOME/.local/share}
          export no_proxy=''${no_proxy:+$no_proxy,}.datalab,10.0.0.0/8,localhost,127.0.0.1
          export NO_PROXY=$no_proxy
        '';

        myFhs = pkgs.buildFHSEnv {
          name = "fhs-dev-shell";
          targetPkgs = shellPkgs;
          profile = ''
            ${baseEnv}
            ${protoEnv}
          '';
          runScript = "bash";
        };
      in
      {
        devShells.default = pkgs.mkShell {
          packages = shellPkgs pkgs;
          shellHook = baseEnv + protoEnv;
        };

        devShells.fhs = myFhs.env;

        devShells.airgap = pkgs.mkShell {
          packages = shellPkgs pkgs;
          shellHook = baseEnv + protoEnv + airgapEnv;
        };
      }
    );
}
