#!/usr/bin/env python3
"""Android 五笔查码只经 Go Core 路由。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/home/WubiLookupPage.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    if "CoreClientCalls.personalDictionaryRequest(context" not in source:
        print(f"{SOURCE}: 五笔查码应经 Go Core", file=sys.stderr)
        return 1
    if "NativeClient.personalDictionaryRequest" in source:
        print(f"{SOURCE}: 五笔查码不应回退 JNI Rust", file=sys.stderr)
        return 1
    if "if (!CoreClientCalls.isEnvelope(raw)) return Result.failure();" not in source:
        print(f"{SOURCE}: 五笔查码缺少信封检查", file=sys.stderr)
        return 1
    print("Android Wubi lookup uses Go Core without a JNI fallback")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
