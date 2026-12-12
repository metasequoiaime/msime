#!/usr/bin/env python3
"""Android 简繁转换连接 Core 后不回退到 JNI Rust。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/InputSessionTransport.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    start = source.index("    String convertToTraditional(")
    end = source.index("    String candidateGlosses(", start)
    method = source[start:end]
    if "core.convertToTraditional(text, variant)" not in method:
        print(f"{SOURCE}: 简繁转换必须调用 Go Core", file=sys.stderr)
        return 1
    if method.count("NativeClient.convertToTraditional") != 1:
        print(f"{SOURCE}: Core 已连接后不应回退到 JNI Rust", file=sys.stderr)
        return 1
    if ": text;" not in method or "return text;" not in method:
        print(f"{SOURCE}: Core 转换失败时必须保留原文", file=sys.stderr)
        return 1
    print("Android traditional conversion stays on Go Core after connection")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
