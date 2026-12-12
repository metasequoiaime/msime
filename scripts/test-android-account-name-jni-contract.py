#!/usr/bin/env python3
"""Android 账号昵称产品路由和设备 JNI 合同同时存在。"""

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
    if "CoreClientCalls.accountName(context" not in policy:
        print(f"{POLICY}: 账号昵称产品路径未接入 Go Core", file=sys.stderr)
        return 1
    if "present(String name)" not in policy or "NativeClient.accountName(request)" not in policy:
        print(f"{POLICY}: 设备冒烟所需的兼容合同缺失", file=sys.stderr)
        return 1
    if "accountNameRaw" not in native or "public static String accountName(" not in native:
        print(f"{NATIVE}: 设备冒烟所需的 JNI 合同缺失", file=sys.stderr)
        return 1
    print("Android account-name product path uses Go Core and keeps the JNI smoke contract")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
