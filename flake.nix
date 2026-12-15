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
        pkgs = import nixpkgs {
          inherit system;
          config.allowUnfree = true;
        };
        shellPkgs =
          pkgs: with pkgs; [
            proto
            # moon 改由 proto 按 .prototools pin 安装（AIRGAP-CI §10），nix 不再提供；proto 保留作引导

            cacert
            openssl
            zlib
	    rustup

            # 如果你的系统需要编译 Go 代码，可能还需要 gcc/glibc
            gcc

            # tools for better command
            just

            # proto buf
            buf
            protoc-gen-go
            protoc-gen-go-grpc
            grpcurl      # 类似 curl，但用于 gRPC
          ];

        justfileContent = builtins.readFile ./justfile;

        scriptAddJustfile = ''
          if [ ! -f justfile ]; then
            echo "📝 justfile not found, creating from flake..."
            # 使用 cat 结合 EOF 写入内容，确保格式原样保留
            cat << 'EOF' > justfile
          ${justfileContent}
          EOF
            echo "✅ justfile created."
          else
            echo "ℹ️  justfile already exists."
          fi
        '';

        # --- 环境变量：gca 冷启动路由（AIRGAP-CI §5.2），纯导出，均可被外部覆盖 ---
        gcaEnv = ''
          # proto url-rewrites（.prototools）覆盖 go/node/python 二进制下载；
          # 以下覆盖 rust/uv/插件层（它们有各自下载器，不经 url-rewrites）。
          # 干净 proto 环境（仅测试用）：重定位 proto store+shims，隔离 ambient 工具。
          export PROTO_HOME=''${PROTO_HOME:-$HOME/.proto-clean}
          # proto shims 目录前置 PATH：静态导出，零调用 proto/moon/buf、无网络请求；
          # 缺省则 nix develop 继承的 home-manager profile 会遮蔽 .prototools 钉住版本。
          export PATH="$PROTO_HOME/bin:$PATH"
          # proto trust 门控（0.63+）：默认信任工作区下配置，免每仓库 proto trust（须绝对路径；0.65+ 忽略相对路径）。
          export PROTO_TRUSTED_PATHS=''${PROTO_TRUSTED_PATHS:-$HOME/workspace}
          export RUSTUP_DIST_SERVER=''${RUSTUP_DIST_SERVER:-https://mirror.svc.datalab/rustup-dist}
          export RUSTUP_UPDATE_ROOT=''${RUSTUP_UPDATE_ROOT:-https://mirror.svc.datalab/rustup-init}
          export UV_PYTHON_INSTALL_MIRROR=''${UV_PYTHON_INSTALL_MIRROR:-https://mirror.svc.datalab/gh/astral-sh/python-build-standalone/releases/download}
          export MOON_PLUGINS_USE_URL_DIST=''${MOON_PLUGINS_USE_URL_DIST:-true}
          export MOON_TELEMETRY=''${MOON_TELEMETRY:-false}
          # moon 直接走 PATH 上的钉住工具（proto shims 已前置），跳过内嵌 proto 插件集成——
          # 其宿主 API 旧于 .prototools 钉住的插件集（缺 load_tool_versions），加载必败。
          export MOON_TOOLCHAIN_FORCE_GLOBALS=''${MOON_TOOLCHAIN_FORCE_GLOBALS:-true}
          export PROTO_TELEMETRY=''${PROTO_TELEMETRY:-false}
          export DO_NOT_TRACK=''${DO_NOT_TRACK:-1}
          export XDG_DATA_HOME=''${XDG_DATA_HOME:-$HOME/.local/share}
          export no_proxy=''${no_proxy:+$no_proxy,}.datalab,10.0.0.0/8,localhost,127.0.0.1
          export NO_PROXY=$no_proxy
        '';

        # --- 环境变量：homelab 内部 CA 信任 ---
        # nix shell 默认把 TLS 指向 nixpkgs cacert（Mozilla 包，缺 homelab 内部 CA，致 curl 报 unable to get local issuer certificate）；
        # 系统 bundle /etc/ssl/certs/ca-certificates.crt 已由 security.pki.certificateFiles 并入内部 CA。
        certEnv = ''
          export SSL_CERT_FILE=''${SSL_CERT_FILE:-/etc/ssl/certs/ca-certificates.crt}
          export CURL_CA_BUNDLE=''${CURL_CA_BUNDLE:-$SSL_CERT_FILE}
          export NIX_SSL_CERT_FILE=/etc/ssl/certs/ca-certificates.crt
        '';

        # 组合：justfile → 证书信任 → gca 环境变量（工具激活脚本已移除，避免 shellHook 调用 moon/proto/buf 触发 ghcr.io 拉取卡死）
        shellEnv = scriptAddJustfile + certEnv + gcaEnv;

        # FHS env
        myFhs = pkgs.buildFHSEnv {
          name = "fhs-dev-shell";
          targetPkgs = shellPkgs;
          profile = ''
                      ${shellEnv}

            	  export MY_CUSTOM_VAR="fhs-mode"
            	  echo "🚀 Entered FHS environment!"
            	'';
          runScript = "bash";
        };

      in
      {
        devShells.fhs = myFhs.env;

        devShells.default = pkgs.mkShell {
          buildInputs = shellPkgs pkgs;
          shellHook = ''
                      ${shellEnv}

            	  export MY_CUSTOM_VAR="default-mode"
            	'';
        };
      }
    );
}
