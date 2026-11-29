#!/usr/bin/env python3
"""shared/settings-ui 要能同时编进 macOS 13 的输入法和 iOS 的设置 App。

这个目录现在只有 macOS 编（platforms/macos/scripts/build_backend_swift.sh），iOS 要等迁移的 M2(c) 才接进来；macOS 的 CI 和本机又都用最新的 SDK，用了只有 macOS 14 才有的 API 照样编得过，要到 macOS 13 用户打开窗口才崩。所以在最低版本还是 13 的期间，这里逐行拦住三类写法：

- 在 `#if` 之外 `import UIKit` 或 `import AppKit`：另一端编不过。平台专属的代码放进 `#if os(...)`。
- 两个参数的 `onChange(of:) { old, new in }` 和带 `initial:` 的 `onChange`：macOS 14 / iOS 17 才有，macOS 13 上用单参数的写法。
- `ContentUnavailableView` 和 `@Observable`：同样是 macOS 14 才有。

注释里提到这些名字不算。最低版本提到 14 之后（迁移的 M5），这个检查随之删掉或放宽。

Usage: check-settings-ui-portability.py [<repository root>]
"""

from __future__ import annotations

import re
import sys
from pathlib import Path

PLATFORM_IMPORT = re.compile(r"^\s*import\s+(UIKit|AppKit)\b")
TWO_ARGUMENT_ON_CHANGE = re.compile(r"\.onChange\(of:[^{]*\{\s*[A-Za-z_]\w*\s*,\s*[A-Za-z_]\w*\s+in\b")
INITIAL_ON_CHANGE = re.compile(r"\.onChange\(of:[^)]*,\s*initial:")
NEWER_TYPES = re.compile(r"\bContentUnavailableView\b|@Observable\b")


def code_part(line: str) -> str:
    """去掉行尾 `//` 注释；字符串里的 `//` 不当注释。"""
    in_string = False
    index = 0
    while index < len(line):
        char = line[index]
        if char == "\\" and in_string:
            index += 2
            continue
        if char == '"':
            in_string = not in_string
        elif not in_string and line.startswith("//", index):
            return line[:index]
        index += 1
    return line


def problems(path: Path, text: str) -> list[str]:
    found = []
    depth = 0
    in_block_comment = False
    for number, raw in enumerate(text.splitlines(), start=1):
        line = raw
        if in_block_comment:
            end = line.find("*/")
            if end < 0:
                continue
            line = line[end + 2:]
            in_block_comment = False
        start = line.find("/*")
        if start >= 0 and "*/" not in line[start:]:
            in_block_comment = True
            line = line[:start]
        line = code_part(line)
        stripped = line.strip()
        if stripped.startswith("#if"):
            depth += 1
            continue
        if stripped.startswith("#endif"):
            depth = max(0, depth - 1)
            continue
        where = f"{path}:{number}"
        match = PLATFORM_IMPORT.match(line)
        if match and depth == 0:
            found.append(f"{where}: `import {match.group(1)}` outside `#if os(...)`")
        if TWO_ARGUMENT_ON_CHANGE.search(line) or INITIAL_ON_CHANGE.search(line):
            found.append(f"{where}: this `onChange` form needs macOS 14; use the single-value closure")
        newer = NEWER_TYPES.search(line)
        if newer:
            found.append(f"{where}: `{newer.group(0)}` needs macOS 14")
    return found


def main() -> int:
    if len(sys.argv) > 2:
        print("usage: check-settings-ui-portability.py [<repository root>]", file=sys.stderr)
        return 2
    root = Path(sys.argv[1]) if len(sys.argv) == 2 else Path(__file__).resolve().parent.parent
    directory = root / "shared/settings-ui"
    sources = sorted(path for path in directory.rglob("*.swift") if path.name != "Package.swift")
    if not sources:
        print(f"no Swift sources under {directory}", file=sys.stderr)
        return 1
    failures = []
    for path in sources:
        failures.extend(problems(path.relative_to(root), path.read_text(encoding="utf-8")))
    for failure in failures:
        print(failure, file=sys.stderr)
    if failures:
        return 1
    print(f"settings-ui portability: {len(sources)} files ok")
    return 0


if __name__ == "__main__":
    sys.exit(main())
