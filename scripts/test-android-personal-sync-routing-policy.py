#!/usr/bin/env python3
"""Android 输入法启动个人词库同步只经 Go Core。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/core/MSIMEInputService.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    start = source.find("String rawSync = CoreClientCalls.personalDictionarySync")
    end = source.find("long syncMillis", start)
    body = source[start:end]
    if start < 0 or end < 0:
        print(f"{SOURCE}: 找不到启动同步代码", file=sys.stderr)
        return 1
    if "CoreClientCalls.personalDictionarySync(this" not in body:
        print(f"{SOURCE}: 启动同步应经 Go Core", file=sys.stderr)
        return 1
    if "NativeClient.personalDictionarySync" in body:
        print(f"{SOURCE}: 启动同步不应回退 JNI Rust", file=sys.stderr)
        return 1
    if 'throw new IllegalStateException("personal dictionary sync unavailable")' not in body:
        print(f"{SOURCE}: Core 不可用时应显式失败并沿用可选维护容错", file=sys.stderr)
        return 1
    print("Android personal dictionary startup sync uses Go Core without a JNI fallback")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
