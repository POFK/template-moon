#!/usr/bin/env python3
"""L0 静态检查（无网络、无副作用；仅依赖 Python stdlib）。

检查项：
  1. 四语言模板结构（template.yml + moon.yml 存在）
  2. template.yml / moon.yml 可被 YAML 解析（pyyaml 可用时；否则 uv 兜底；都不可用则 skip）
  3. 模板文件内容不得残留 [name] 占位（[name] 仅允许出现在文件路径中，
     内容必须使用 Tera 语法 {{name}}；template.yml 的 destination 豁免）

用法：python3 scripts/test-static.py   （在模板仓库任意位置执行）
退出码：0 = 全部通过；1 = 存在失败项
"""
from __future__ import annotations

import shutil
import subprocess
import sys
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
TEMPLATE_LANGS = ("python", "golang", "rust", "typescript")

FAILS = 0


def fail(msg: str) -> None:
    global FAILS
    FAILS += 1
    print(f"FAIL  {msg}")


def ok(msg: str) -> None:
    print(f"ok    {msg}")


def skip(msg: str) -> None:
    print(f"skip  {msg}")


# ---- YAML 引擎：进程内 pyyaml → uv 临时环境兜底 → 无引擎（整组 skip）---------
def _detect_yaml_engine() -> str | None:
    try:
        import yaml  # noqa: F401
        return "pyyaml"
    except ImportError:
        pass
    if shutil.which("uv"):
        r = subprocess.run(
            ["uv", "run", "--no-project", "--quiet", "--with", "pyyaml", "--",
             "python", "-c", "import yaml"],
            capture_output=True,
        )
        if r.returncode == 0:
            return "uv"
    return None


YAML_ENGINE = _detect_yaml_engine()


def yaml_check(path: Path) -> bool:
    """True = 解析成功；False = 解析失败。无引擎时返回 True（调用方应整组 skip）。"""
    if YAML_ENGINE == "pyyaml":
        import yaml
        try:
            yaml.safe_load(path.read_text(encoding="utf-8"))
            return True
        except Exception:  # noqa: BLE001 —— 任何解析异常都视为失败
            return False
    if YAML_ENGINE == "uv":
        r = subprocess.run(
            ["uv", "run", "--no-project", "--quiet", "--with", "pyyaml", "--",
             "python", "-c", "import sys, yaml; yaml.safe_load(open(sys.argv[1]))",
             str(path)],
            capture_output=True,
        )
        return r.returncode == 0
    return True


# --- 1. 模板结构 -----------------------------------------------------------
for lang in TEMPLATE_LANGS:
    d = REPO / lang
    if (d / "template.yml").is_file() and (d / "moon.yml").is_file():
        ok(f"{lang}: template.yml + moon.yml 存在")
    else:
        fail(f"{lang}: 缺少 template.yml 或 moon.yml")

# --- 2. YAML 可解析 ---------------------------------------------------------
if YAML_ENGINE is None:
    skip("YAML 解析（pyyaml/uv 均不可用，由 L1 覆盖）")
else:
    for lang in TEMPLATE_LANGS:
        for name in ("template.yml", "moon.yml"):
            f = REPO / lang / name
            if not f.is_file():
                continue
            if yaml_check(f):
                ok(f"YAML: {f.relative_to(REPO)}")
            else:
                fail(f"YAML 解析失败: {f.relative_to(REPO)}")

# --- 3. 内容 [name] 残留 ----------------------------------------------------
# 规则：文件内容出现字面 [name] 即失败（路径中的 [name] 合法，不检查路径）
for lang in TEMPLATE_LANGS:
    d = REPO / lang
    if not d.is_dir():
        continue
    found = False
    for f in sorted(d.rglob("*")):
        if not f.is_file() or f.name == "template.yml":
            continue  # destination 为路径语义，豁免
        try:
            text = f.read_text(encoding="utf-8", errors="replace")
        except OSError:
            continue
        if "[name]" in text:
            fail(f"{lang}: 内容残留 [name] → {f.relative_to(REPO)}（内容应使用 {{{{name}}}}）")
            found = True
    if not found:
        ok(f"{lang}: 内容无 [name] 残留")

print()
if FAILS:
    print(f"L0: {FAILS} 项失败")
    sys.exit(1)
print("L0: 全部通过")
