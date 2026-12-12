#!/usr/bin/env python3
"""Android 翻译接口校验只经 Go Core。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/home/TranslationServicePage.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    if "CoreClientCalls.translationEndpointIssue(context" not in source:
        print(f"{SOURCE}: 接口校验应经 Go Core", file=sys.stderr)
        return 1
    if "NativeClient.translationEndpointIssue" in source:
        print(f"{SOURCE}: 不应保留翻译接口 JNI 回退", file=sys.stderr)
        return 1
    if "endpointProblem(Context context" not in source:
        print(f"{SOURCE}: 编辑校验应显式接收 Context", file=sys.stderr)
        return 1
    print("Android translation endpoint validation uses Go Core without a JNI fallback")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
