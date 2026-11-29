#!/usr/bin/env python3
"""`--native-settings` 进程（输入菜单「更多设置…」，shared/settings-ui）在 input_method_main.mm 里的位置。

这个进程只读写偏好文档，设置界面崩溃不能影响打字，所以它的分支必须在后端 dylib 收下 Rust 函数表、模式探针初始化之后，在 IMKServer、词库同步和设置同步之前返回，也不能装只给 imklaunchagent 拉起的输入法进程用的 ProcessExitGuard。这些只由代码位置保证，NativeSettingsLauncherTest 只测参数解析，这里按源码顺序钉住。
"""

from __future__ import annotations

import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SOURCE = "platforms/macos/src/input/input_method_main.mm"


def main() -> int:
    text = (ROOT / SOURCE).read_text(encoding="utf-8")
    failures = []

    def position(needle: str) -> int:
        index = text.find(needle)
        if index < 0:
            failures.append(f"{SOURCE}: `{needle}` not found")
        return index

    branch = position("if (nativeSettingsPage) {")
    guard = position("&& !nativeSettingsPage;")
    exit_guard = position("MSIMEInstallProcessExitGuard();")
    table = position("install(&table)")
    probe = position("MSIMEInputModeEnabledProbe = MSIMEInputSourceIsEnabled;")
    later = {
        "the AppKit fallback window": position("if (MSIMEShouldShowPreferences(argc, argv)) {"),
        "IMKServer": position("[[IMKServer alloc]"),
        "dictionary sync": position("MSIMEStartDictionarySync();"),
        "settings sync": position("MSIMEStartSettingsSync("),
    }
    if failures:
        return report(failures)
    if not guard < exit_guard:
        failures.append(f"{SOURCE}: the process exit guard must be decided with the --native-settings process excluded")
    for name, index in (("the Rust client table", table), ("the input mode probe", probe)):
        if not index < branch:
            failures.append(f"{SOURCE}: {name} must be set up before the --native-settings branch")
    for name, index in later.items():
        if not branch < index:
            failures.append(f"{SOURCE}: the --native-settings branch must return before {name}")
    return report(failures)


def report(failures: list[str]) -> int:
    for failure in failures:
        print(failure, file=sys.stderr)
    if failures:
        return 1
    print("the --native-settings process returns before IMKServer and the sync services, without the input method's exit guard")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
