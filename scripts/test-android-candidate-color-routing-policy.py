#!/usr/bin/env python3
"""Android 候选颜色补丁只经带 Context 的 Go Core。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/home/CandidateSelectedTextUpdate.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    if "CoreClientCalls.candidateColorUpdate(context" not in source:
        print(f"{SOURCE}: 候选颜色应经 Go Core", file=sys.stderr)
        return 1
    if "NativeClient.candidateColorUpdate" in source or "apply(JSONObject preferences" in source:
        print(f"{SOURCE}: 不应保留无上下文候选颜色 JNI 入口", file=sys.stderr)
        return 1
    print("Android candidate color update uses the Context-bound Go Core path")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
