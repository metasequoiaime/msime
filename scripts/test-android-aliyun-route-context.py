#!/usr/bin/env python3
"""Android 输入法阿里云候选翻译路由必须传入 Context。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/android/java/app/msime/android/core/MSIMEInputService.java"


def main() -> int:
    source = SOURCE.read_text(encoding="utf-8")
    expected = "AliyunTranslationPolicy.route(context, preferences.optBoolean(\"candidate_translations\", true), aliyun)"
    if expected not in source:
        print(f"{SOURCE}: 阿里云候选翻译路由必须传入 Context", file=sys.stderr)
        return 1
    print("Android Aliyun candidate translation routing uses Context-bound policy")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
