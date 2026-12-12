#!/usr/bin/env python3
"""Android 账号昵称校验只保留 Go Core 路由。"""

from pathlib import Path
import sys


ROOT = Path(__file__).resolve().parents[1]
POLICY = ROOT / "platforms/android/java/app/msime/android/account/AccountNamePolicy.java"
NATIVE = ROOT / "platforms/android/java/app/msime/android/core/NativeClient.java"


def main() -> int:
    policy = POLICY.read_text(encoding="utf-8")
    native = NATIVE.read_text(encoding="utf-8")
    if "present(Context context, String name)" not in policy:
        print(f"{POLICY}: 缺少 Go Core 账号昵称入口", file=sys.stderr)
        return 1
    if "present(String name)" in policy or "NativeClient.accountName" in policy:
        print(f"{POLICY}: 不应保留无上下文 JNI 入口", file=sys.stderr)
        return 1
    if "accountNameRaw" in native or "public static String accountName(" in native:
        print(f"{NATIVE}: 不应保留无调用方的昵称 JNI 导出", file=sys.stderr)
        return 1
    print("Android account-name validation uses Go Core only")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
