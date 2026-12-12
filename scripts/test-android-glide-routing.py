#!/usr/bin/env python3
"""Android 滑行输入连接 Core 后不回退到 JNI Rust。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/InputSessionTransport.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    start = source.index("    String glide(")
    end = source.index("    String smartPunctuationArm(", start)
    method = source[start:end]
    if "return call(() -> core.glide(session, request));" not in method:
        print(f"{SOURCE}: 滑行输入必须调用 Go Core", file=sys.stderr)
        return 1
    if method.count("NativeClient.glide") != 1:
        print(f"{SOURCE}: Core 已连接后不应回退到 JNI Rust", file=sys.stderr)
        return 1
    if "startsWith(\"{\\\"ok\\\":false\")" in method:
        print(f"{SOURCE}: 不应按错误信封回退 JNI Rust", file=sys.stderr)
        return 1
    print("Android glide input stays on Go Core after connection")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
