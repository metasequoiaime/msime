#!/usr/bin/env python3
"""Android 英文边界纠错连接 Core 后不回退到 JNI Rust。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/InputSessionTransport.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    start = source.index("    String englishCorrections(")
    end = source.index("    String emojiCatalog(", start)
    method = source[start:end]
    required = "return call(() -> core.englishCorrections(request, resources));"
    if required not in method:
        print(f"{SOURCE}: 英文边界纠错必须调用 Go Core", file=sys.stderr)
        return 1
    if method.count("NativeClient.englishCorrections") != 1:
        print(f"{SOURCE}: Core 已连接后不应回退到 JNI Rust", file=sys.stderr)
        return 1
    if "return unsupported();" not in method:
        print(f"{SOURCE}: 协议异常必须返回不支持信封", file=sys.stderr)
        return 1
    print("Android English correction stays on Go Core after connection")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
