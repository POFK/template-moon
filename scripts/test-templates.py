#!/usr/bin/env python3
"""L1 生成器 E2E：通过本模板创建新项目并运行其任务。仅依赖 Python stdlib。

用法：
  python3 scripts/test-templates.py                 # 四语言全测
  python3 scripts/test-templates.py python rust     # 只测指定语言
  python3 scripts/test-templates.py --timeout=1800 --keep

说明：
  - 每个语言在独立临时工作区：符号链接本地模板 → moon init →
    moon generate <lang> -- --name smoke → 产物断言 → moon run smoke:test/:check
  - generate + 产物是可靠核心（必须通过）；任务执行尽力而为，语言主工具
    缺失时警告并跳过（typescript 需 bun；python :check 需 prek）
  - 退出码：0 = 全部通过；1 = 存在失败；2 = 用法错误
"""
from __future__ import annotations

import argparse
import os
import re
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

REPO = Path(__file__).resolve().parent.parent
KNOWN_LANGS = ("python", "golang", "rust", "typescript")
# 各语言任务执行所需主工具（用于跳过守卫）
TOOL_FOR_LANG = {"python": "uv", "golang": "go", "rust": "cargo", "typescript": "bun"}
# 生成物关键文件（generate 成功的最小证据）
MARKERS = {
    "python": "packages/smoke/pyproject.toml",
    "golang": "packages/smoke/go.mod",
    "rust": "packages/smoke/Cargo.toml",
    "typescript": "packages/smoke/package.json",
}

FAILS = 0


def fail(msg: str) -> None:
    global FAILS
    FAILS += 1
    print(f"FAIL  {msg}")


def ok(msg: str) -> None:
    print(f"ok    {msg}")


def apply_export_lines(lines: list[str]) -> None:
    """解析 `export KEY=VALUE;` / `unset KEY;` 行并应用到 os.environ。

    等价于 bash 的 `source <(...)`；用于 proto activate 这类以 shell export
    行表达的环境注入。无法解析的行安全忽略。
    """
    for raw in lines:
        line = raw.strip().rstrip(";")
        m = re.fullmatch(r"export\s+(\w+)=(.*)", line)
        if m:
            key, val = m.group(1), m.group(2)
            if len(val) >= 2 and val[0] == val[-1] and val[0] in "\"'":
                val = val[1:-1]
            os.environ[key] = val
            continue
        m = re.fullmatch(r"unset\s+(\w+)", line)
        if m:
            os.environ.pop(m.group(1), None)


def proto_activate() -> None:
    """应用 proto 的 shell 激活（shims/bin 入 PATH）；失败时静默。"""
    r = subprocess.run(["proto", "activate", "bash", "--export"],
                       capture_output=True, text=True)
    if r.returncode == 0:
        apply_export_lines(r.stdout.splitlines())


def run_logged(cmd: list[str], cwd: Path, logf, timeout: int,
              env: dict[str, str] | None = None) -> int:
    """执行命令并把输出追加进日志；超时按 124 计。"""
    try:
        r = subprocess.run(cmd, cwd=cwd, timeout=timeout, env=env,
                           stdout=logf, stderr=subprocess.STDOUT)
        return r.returncode
    except subprocess.TimeoutExpired:
        logf.write(f"\n[timeout {timeout}s] {cmd!r}\n")
        logf.flush()
        return 124


def workspace_and_run(lang: str, ws: Path, logf, timeout: int) -> int:
    """单语言主体（cwd = 全新 scratch 工作区；每步显式检查退出码）。返回 0 = 成功。"""

    def run(cmd: list[str], t: int | None = None) -> int:
        return run_logged(cmd, ws, logf, t or timeout)

    # 1) 确保 moon 可用 + 激活 proto shims
    if not shutil.which("moon"):
        rc = run(["proto", "install", "moon"], 300)
        if rc:
            return rc
    proto_activate()

    # 2) moon init + 本地模板 locator（符号链接 + 相对路径；
    #    literal locator 相对工作区根解析；file:// 绝对路径实测不支持）
    rc = run(["moon", "init", "--yes"])
    if rc:
        return rc
    (ws / ".moon" / "workspace.yml").open("a", encoding="utf-8").write(
        "generator:\n  templates:\n    - './.templates'\n")
    (ws / ".templates").symlink_to(REPO)

    # 3) 非交互生成（-- --name 传变量；全新目录无需 --force）
    rc = run(["moon", "generate", lang, "--", "--name", "smoke"])
    if rc:
        return rc

    # 4) 生成物存在（可靠核心）
    if not (ws / MARKERS[lang]).is_file():
        logf.write(f"missing marker: {MARKERS[lang]}\n")
        return 1

    # 5) 任务执行（尽力而为）：语言主工具缺失则警告并跳过
    tool = TOOL_FOR_LANG[lang]
    if not shutil.which(tool):
        msg = f"warn: {tool} 不可用，跳过 {lang} 任务执行（generate + 产物已验证）"
        logf.write(msg + "\n")
        print(msg)
        return 0
    rc = run(["moon", "run", "smoke:test"])
    if rc:
        return rc
    if lang == "python" and not shutil.which("prek"):
        msg = "warn: prek 不可用，跳过 python :check（uv tool install prek）"
        logf.write(msg + "\n")
        print(msg)
    else:
        rc = run(["moon", "run", "smoke:check"])
        if rc:
            return rc
    return 0


def run_lang(lang: str, timeout: int, keep: bool) -> None:
    base = Path(tempfile.mkdtemp(prefix=f"moon-l1-{lang}-", dir="/tmp"))
    ws = base / "ws"
    ws.mkdir()
    logpath = base / "run.log"

    print(f"== {lang} ==")
    subprocess.run(["git", "init", "-q", "."], cwd=ws, capture_output=True)
    with open(logpath, "w", encoding="utf-8") as logf:
        rc = workspace_and_run(lang, ws, logf, timeout)

    if rc == 0:
        ok(f"{lang}: generate + 任务通过")
    else:
        fail(f"{lang}: 退出码 {rc}，日志尾部：")
        lines = logpath.read_text(encoding="utf-8", errors="replace").splitlines()
        for line in lines[-20:]:
            print(f"    | {line}")

    if keep:
        print(f"    保留工作区: {ws}（日志: {logpath}）")
    else:
        shutil.rmtree(base, ignore_errors=True)


def main() -> int:
    p = argparse.ArgumentParser(description="L1 生成器 E2E（仅 stdlib）")
    p.add_argument("langs", nargs="*", help=f"要测试的语言（默认全部：{' '.join(KNOWN_LANGS)}）")
    p.add_argument("--timeout", type=int, default=900, help="单条命令超时秒数（默认 900）")
    p.add_argument("--keep", action="store_true", help="保留 scratch 工作区与日志")
    args = p.parse_args()

    langs = args.langs or list(KNOWN_LANGS)
    unknown = [x for x in langs if x not in KNOWN_LANGS]
    if unknown:
        print(f"未知语言: {' '.join(unknown)}（可选: {' '.join(KNOWN_LANGS)}）",
              file=sys.stderr)
        return 2

    for lang in langs:
        run_lang(lang, args.timeout, args.keep)

    print()
    if FAILS:
        print(f"L1: {FAILS} 项失败")
        return 1
    print("L1: 全部通过")
    return 0


if __name__ == "__main__":
    sys.exit(main())
