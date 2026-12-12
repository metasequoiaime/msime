#!/usr/bin/env python3
"""Android 候选翻译只经 Go Core。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/candidate/UserTranslationClient.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    if "UserTranslationClient(CandidateTranslationRoute" in source:
        print(f"{SOURCE}: 不应保留无上下文构造器", file=sys.stderr)
        return 1
    if "NativeClient." in source or "context == null" in source:
        print(f"{SOURCE}: 候选翻译不应保留 JNI 或空上下文分支", file=sys.stderr)
        return 1
    for method in (
        "CoreClientCalls.customTranslationHttpRequest(context",
        "CoreClientCalls.niutransTranslationHttpRequest(context",
        "CoreClientCalls.tencentTranslationHttpRequest(context",
        "CoreClientCalls.aliyunTranslation(context",
        "CoreClientCalls.aiTranslationHttpRequest(context",
        "CoreClientCalls.parseCustomTranslationResponse(context",
        "CoreClientCalls.parseNiuTransTranslationResponse(context",
        "CoreClientCalls.parseAiTranslationResponse(context",
        "CoreClientCalls.parseTencentTranslationResponse(context",
    ):
        if method not in source:
            print(f"{SOURCE}: 缺少 Go Core 调用 {method}", file=sys.stderr)
            return 1
    print("Android user translation uses Go Core without a JNI fallback")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
