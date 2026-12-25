#!/usr/bin/env python3
"""Android 和 iOS 键盘对引擎英文诊断的处理是同一份：哪些不显示、哪些译成什么中文。

引擎的按键诊断是英文原文，两端各有一张静默表和一张中文表，按整句文字匹配。引擎改了一句措辞，或者一端加了一条、另一端没加，两边照样能编译、能打字，只是英文又回到候选条上。这里逐条比较两端的表，并核对每一条都还是引擎 `diagnostics.rs` 里的原文、引擎的每条英文按键诊断都有归属。
"""

from __future__ import annotations

import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
ENGINE = ROOT / "crates/engine/src/diagnostics.rs"
ANDROID = ROOT / "platforms/android/java/app/msime/android/policy/InputDiagnosticPolicy.java"
IOS = ROOT / "platforms/ios/KeyboardExtension/Sources/input/InputDiagnosticPolicy.swift"
IOS_CONTROLLER = ROOT / "platforms/ios/KeyboardExtension/Sources/keyboard/KeyboardViewController.swift"

STRING = r'"([^"]*)"'


def block(path: pathlib.Path, start: str, end: str) -> str:
    text = path.read_text(encoding="utf-8")
    if start not in text or end not in text.split(start, 1)[1]:
        sys.exit(f"FAIL {path.relative_to(ROOT)} 里找不到「{start}」到「{end}」这一段")
    return text.split(start, 1)[1].split(end, 1)[0]


def pairs(strings: list[str]) -> dict[str, str]:
    return dict(zip(strings[::2], strings[1::2], strict=True))


def main() -> int:
    engine = set(re.findall(STRING, block(ENGINE, "// ---- KeyResult diagnostics", "// ---- Engine errors")))
    # 引擎里本来就是中文的那几条原样显示，不进表。
    english = {text for text in engine if text.isascii()}
    android_silent = set(re.findall(STRING, block(ANDROID, "SILENT = java.util.Set.of(", ");")))
    android_chinese = pairs(re.findall(STRING, block(ANDROID, "CHINESE = java.util.Map.of(", ");")))
    ios_silent = set(re.findall(STRING, block(IOS, "static let silent: Set<String> = [", "\n  ]")))
    ios_chinese = pairs(re.findall(STRING, block(IOS, "static let chinese: [String: String] = [", "\n  ]")))

    findings = []
    for text in sorted(android_silent ^ ios_silent):
        findings.append(f"只有一端静默：{text}")
    for text in sorted(android_chinese.keys() | ios_chinese.keys()):
        if android_chinese.get(text) != ios_chinese.get(text):
            findings.append(f"译文不同：{text}（Android {android_chinese.get(text)}，iOS {ios_chinese.get(text)}）")
    listed = ios_silent | ios_chinese.keys()
    for text in sorted(listed - english):
        findings.append(f"引擎没有这条诊断：{text}")
    for text in sorted(english - listed):
        findings.append(f"引擎的英文诊断没有归属，会原样显示：{text}")
    if "showDiagnostic(snapshot.diagnosticText)" in IOS_CONTROLLER.read_text(encoding="utf-8"):
        findings.append("iOS 键盘把引擎诊断原文直接送上候选条，没有经过 InputDiagnosticPolicy")

    for finding in findings:
        print(f"FAIL {finding}", file=sys.stderr)
    if findings:
        return 1
    print(f"引擎诊断：Android 与 iOS 一致（静默 {len(ios_silent)} 条，中文 {len(ios_chinese)} 条）")
    return 0


if __name__ == "__main__":
    sys.exit(main())
