#!/usr/bin/env python3
"""The Windows installer must say what is missing before it installs, and must not ask for the Visual C++ runtime.

The WebView2 Runtime does not ship in the package: it has its own evergreen update channel. Without it the emoji, handwriting and other WebView panels open onto nothing *after* a successful install, and the user has no way to know why, so the installer checks it first and lets the user choose to continue.

The Visual C++ Redistributable is no longer a prerequisite: every binary in the package links the C runtime statically (.agents/notes/implemented/architecture/2026-12-02-windows-static-crt.md; release-windows.yml checks the import tables). A check left behind would block installs that work, as #11561 and a 0.7.0 report did with an up-to-date runtime installed, so this pins that it is gone.

The check lives in Inno Setup's Pascal Script, which nothing on a non-Windows host can compile. So this pins the parts that are easy to get wrong and that a later edit could quietly drop, while a Windows run is still what proves it compiles and behaves.

The call checks read only the prerequisite code - from `function ReadWebView2Version` to the end of `InitializeSetup` - with Pascal comments removed, and each routine by its own body. Searching the whole script let the uninstaller's `RegDeleteKeyIncludingSubkeys(HKLM64, ...)` and a comment that names both views satisfy the registry-view requirement with the real calls deleted.
"""

from __future__ import annotations

import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
SETUP = ROOT / "platforms/windows/installer/msime_setup.iss"


def strip_pascal_comments(code: str) -> str:
    """Drop `{ }`, `(* *)` and `//` comments, leaving `'...'` string literals (which may contain `//` in a URL) intact."""
    out: list[str] = []
    index = 0
    while index < len(code):
        char = code[index]
        if char == "'":
            end = code.find("'", index + 1)
            end = len(code) if end < 0 else end + 1
            out.append(code[index:end])
            index = end
        elif char == "{":
            end = code.find("}", index + 1)
            index = len(code) if end < 0 else end + 1
            out.append(" ")
        elif code.startswith("(*", index):
            end = code.find("*)", index + 2)
            index = len(code) if end < 0 else end + 2
            out.append(" ")
        elif code.startswith("//", index):
            end = code.find("\n", index)
            index = len(code) if end < 0 else end
        else:
            out.append(char)
            index += 1
    return "".join(out)


def prerequisite_code(script: str) -> str:
    """From `function ReadWebView2Version` to the `end;` closing `InitializeSetup`, comments removed; empty if either end is missing."""
    start = script.find("function ReadWebView2Version")
    setup = script.find("function InitializeSetup: Boolean;", max(start, 0))
    if start < 0 or setup < 0:
        return ""
    end = re.compile(r"^end;", re.M).search(script, setup)
    if end is None:
        return ""
    return strip_pascal_comments(script[start : end.end()])


def routine(code: str, name: str) -> str:
    """The text of one top-level function in `code`, from its header to its closing `end;`."""
    match = re.search(rf"^function {name}\b.*?^end;", code, re.M | re.S)
    return match.group(0) if match else ""


def main() -> int:
    script = SETUP.read_text(encoding="utf-8")
    failures: list[str] = []

    def require(condition: bool, message: str) -> None:
        if not condition:
            failures.append(message)

    require("function InitializeSetup: Boolean;" in script,
            "no InitializeSetup: nothing runs before the first wizard page")
    code = prerequisite_code(script)
    require(code != "", "no ReadWebView2Version ... InitializeSetup block to check")
    webview = routine(code, "ReadWebView2Version")
    setup = routine(code, "InitializeSetup")

    require("EdgeUpdate\\Clients\\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}" in script,
            "WebView2 is not read from the EdgeUpdate client key")
    for root in ("HKLM32", "HKLM64"):
        require(re.search(rf"RegQueryStringValue\(\s*{root}\s*,\s*WebView2ClientKey\s*,\s*'pv'", webview) is not None,
                f"ReadWebView2Version does not read WebView2's pv from the {root} view")
    require(re.search(r"\bReadWebView2Version\b", setup) is not None,
            "InitializeSetup does not read the WebView2 version")

    # WebView2 缺失时让用户选择继续，静默安装默认继续，缺什么写进日志。
    require("SuppressibleMsgBox" in setup,
            "prerequisite prompt would block a silent install")
    require(re.search(r"SuppressibleMsgBox\([^;]*MB_YESNO[^;]*IDNO\)", setup, re.S) is not None,
            "the WebView2 prompt is not a yes/no choice that a silent install answers with continue")
    require("Log('Prerequisite missing: Microsoft Edge WebView2 Runtime.')" in setup,
            "a missing WebView2 Runtime is not recorded in the install log")
    require("https://developer.microsoft.com/zh-cn/microsoft-edge/webview2" in script,
            "missing WebView2 download page")
    require(re.search(r"'http://", script) is None,
            "a download page is offered over plain http")

    # 包里的程序都静态链接 C 运行库，安装器不再检查、提示或下载 Visual C++ 运行库。
    lowered = strip_pascal_comments(script).lower()
    for token in ("vcruntime", "vc_redist", "msvcp140", "vcruntimeprerequisite"):
        require(token not in lowered,
                f"the installer still refers to the Visual C++ runtime ({token})")
    require(not SETUP.with_name("VcRuntimePrerequisite.iss").exists(),
            "VcRuntimePrerequisite.iss is back")

    for failure in failures:
        print(f"FAIL {failure}", file=sys.stderr)
    if failures:
        return 1
    print("installer prerequisites: WebView2 is checked before install; the Visual C++ runtime is not required")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
