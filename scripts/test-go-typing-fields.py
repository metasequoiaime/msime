#!/usr/bin/env python3
"""在临时目录生成打字访问器并逐字节检查新鲜度，不改工作树。"""

from __future__ import annotations

import argparse
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import tempfile


ROOT = Path(__file__).resolve().parent.parent
TIMEOUT_SECONDS = 45


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--generated", type=Path, default=ROOT / "core/prefs/typing_gen.go", help="待检查的生成物；可用临时文件验证陈旧检测")
    parser.add_argument("--require-go", action="store_true", help="缺少精确 Go 工具链时失败，供 Go 阶段使用")
    args = parser.parse_args()
    env = os.environ.copy()
    go = shutil.which("go")
    available = False
    if go is not None:
        try:
            # 普通契约检查不能为了验新鲜度自动下载另一份工具链。
            version = subprocess.run([go, "version"], cwd=ROOT, env={**env, "GOTOOLCHAIN": "local"}, capture_output=True, timeout=10)
            available = version.returncode == 0 and version.stdout.startswith(b"go version go1.27.4 ")
        except (OSError, subprocess.TimeoutExpired):
            available = False
    if not available:
        message = "Go 1.27.4 is required for typing accessor freshness"
        if args.require_go:
            print(f"typing fields: {message}", file=sys.stderr)
            return 1
        print(f"skipped: {message}")
        return 0
    env["GOTOOLCHAIN"] = "go1.27.4"
    with tempfile.TemporaryDirectory(prefix="msime-typing-freshness-") as temp:
        output = Path(temp) / "typing_gen.go"
        command = [go, "run", "-p", "1", "./core/prefs/internal/gentyping", "-in", "shared/contracts/preferences/typing-fields.json", "-o", str(output)]
        try:
            process = subprocess.Popen(command, cwd=ROOT, env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE, start_new_session=os.name == "posix")
        except OSError as error:
            print(f"typing fields: cannot start generator: {error}", file=sys.stderr)
            return 1
        try:
            stdout, stderr = process.communicate(timeout=TIMEOUT_SECONDS)
        except subprocess.TimeoutExpired:
            # 超时同时收掉 Go 驱动及编译子进程，避免遗留脱离父进程的编译器。
            if os.name == "posix":
                try:
                    os.killpg(process.pid, signal.SIGKILL)
                except ProcessLookupError:
                    pass
            else:
                process.kill()
            process.communicate()
            print("typing fields: generator timed out", file=sys.stderr)
            return 1
        if process.returncode:
            sys.stderr.buffer.write(stdout + stderr)
            return 1
        try:
            actual = args.generated.read_bytes()
        except OSError as error:
            print(f"typing fields: cannot read generated file: {error}", file=sys.stderr)
            return 1
        if output.read_bytes() != actual:
            print("typing fields: typing_gen.go is stale; run go generate ./core/prefs", file=sys.stderr)
            return 1
    print("typing fields: generated Go accessors are fresh")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
