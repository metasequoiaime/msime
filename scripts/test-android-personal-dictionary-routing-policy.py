#!/usr/bin/env python3
"""Android 个人词条队列只经 Go Core 路由。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/dictionary/DictionaryCollectionsStore.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    start = source.find("private static String personalDictionaryRequest")
    end = source.find("\n    /**", start)
    body = source[start:end]
    if start < 0 or end < 0:
        print(f"{SOURCE}: 找不到个人词条请求 helper", file=sys.stderr)
        return 1
    if "CoreClientCalls.personalDictionaryRequest" not in body:
        print(f"{SOURCE}: 个人词条请求应经 Go Core", file=sys.stderr)
        return 1
    if "NativeClient.personalDictionaryRequest" in body:
        print(f"{SOURCE}: 个人词条请求不应回退 JNI Rust", file=sys.stderr)
        return 1
    if 'personal_dictionary_unavailable' not in body:
        print(f"{SOURCE}: Core 不可用时应返回结构化失败", file=sys.stderr)
        return 1
    print("Android personal dictionary queue uses Go Core without a JNI fallback")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
