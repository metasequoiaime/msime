#!/usr/bin/env python3
"""Android 云同步词库读写只经 Go Core。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/home/CloudSync.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    start = source.find("static JSONObject dictionaryValue")
    end = source.find("\n    static Map<String, Object>", start)
    body = source[start:end]
    if start < 0 or end < 0:
        print(f"{SOURCE}: 找不到词库请求 helper", file=sys.stderr)
        return 1
    if "CoreClientCalls.dictionary(context" not in body:
        print(f"{SOURCE}: 词库请求应经 Go Core", file=sys.stderr)
        return 1
    if "NativeClient.dictionary" in body:
        print(f"{SOURCE}: 云同步词库请求不应回退 JNI Rust", file=sys.stderr)
        return 1
    if 'throw new IOException("dictionary core unavailable")' not in body:
        print(f"{SOURCE}: Core 不可用时应显式失败", file=sys.stderr)
        return 1
    print("Android cloud dictionary operations use Go Core without a JNI fallback")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
