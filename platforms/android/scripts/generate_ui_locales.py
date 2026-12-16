#!/usr/bin/env python3
"""用锁定的共享转换器生成 Android 台湾和香港繁体资源。"""
from __future__ import annotations

import argparse
import copy
import json
from pathlib import Path
import re
import subprocess
import sys
import xml.etree.ElementTree as ET

from edition_android import FULL, ROOT, android_editions

ANDROID = ROOT / "platforms/android"
LOCALES = (("values-zh-rTW", "tw"), ("values-zh-rHK", "hk"))
FORMAT = re.compile(r"%(?:[1-9][0-9]*\$)?[-#+ 0,(<]*[0-9]*(?:\.[0-9]+)?(?:[tT][A-Za-z]|[bBhHsScCdoxXeEfgGaA%n])")
GENERATED = " 由 platforms/android/scripts/generate_ui_locales.py 生成，原文在 values/strings.xml。 "

ET.register_namespace("xliff", "urn:oasis:names:tc:xliff:document:1.2")
ET.register_namespace("tools", "http://schemas.android.com/tools")


def read_strings(source: Path) -> list[ET.Element]:
    root = ET.parse(source).getroot()
    if root.tag != "resources":
        raise ValueError(f"{source.relative_to(ROOT)} 缺少 resources 根元素")
    names = set()
    for element in root:
        name = element.get("name")
        if element.tag != "string" or not name or name in names:
            raise ValueError(f"{source.relative_to(ROOT)} 无效的字符串键 {name!r}")
        names.add(name)
    return list(root)


def text_slots(element: ET.Element):
    # 内联标记与属性保持原样，遍历标记内外的文本。
    for node in element.iter():
        if node.text and not node.text.isspace():
            yield node, "text"
        if node is not element and node.tail and not node.tail.isspace():
            yield node, "tail"


def convert(texts: dict[str, None]) -> dict[str, list[str]]:
    originals = list(texts)
    process = subprocess.run(
        ["cargo", "run", "--quiet", "--locked", "-p", "msime-client-base",
         "--example", "convert_ui_chinese"],
        cwd=ROOT, input=json.dumps(originals, ensure_ascii=False), capture_output=True,
        text=True, encoding="utf-8", check=True,
    )
    localized = json.loads(process.stdout)
    if len(localized) != len(originals) or any(len(row) != len(LOCALES) for row in localized):
        raise ValueError("共享转换器返回的资源数量不一致")
    for source, pair in zip(originals, localized, strict=True):
        if any(FORMAT.findall(candidate) != FORMAT.findall(source) for candidate in pair):
            raise ValueError(f"转换改变了格式参数 {FORMAT.findall(source)!r}")
    return dict(zip(originals, localized, strict=True))


def render(elements: list[ET.Element], translations: dict[str, list[str]],
           index: int, variant: str) -> bytes:
    root = ET.Element("resources")
    root.append(ET.Comment(GENERATED))
    for original in elements:
        element = copy.deepcopy(original)
        if element.get("name") == "ui_variant":
            element.text = variant
        else:
            for node, attribute in text_slots(element):
                setattr(node, attribute, translations[getattr(node, attribute)][index])
        root.append(element)
    root.text = "\n    "
    for child in root:
        child.tail = "\n    "
    root[-1].tail = "\n"
    return b'<?xml version="1.0" encoding="utf-8"?>\n' + ET.tostring(root, encoding="utf-8") + b"\n"


def resource_contract(element: ET.Element) -> tuple:
    return (
        element.tag, element.attrib,
        FORMAT.findall(element.text or ""), FORMAT.findall(element.tail or ""),
        [resource_contract(child) for child in element],
    )


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--check", action="store_true", help="检查提交的繁体资源与生成结果一致")
    mode.add_argument("--check-structure", action="store_true", help="检查资源键、标记与格式参数")
    arguments = parser.parse_args()

    directories = [ANDROID / "res"] + [
        ANDROID / "editions" / edition["id"] / "res"
        for edition in android_editions() if edition["id"] != FULL
    ]
    sources = {
        directory: [
            element for element in read_strings(directory / "values/strings.xml")
            if element.get("translatable") != "false"
        ]
        for directory in directories
    }
    markers = [node.text for node in sources[ANDROID / "res"] if node.get("name") == "ui_variant"]
    if markers != ["hans"] or any(
        node.get("name") == "ui_variant"
        for directory in directories[1:] for node in sources[directory]
    ):
        raise ValueError("ui_variant 只应在主简体资源声明一次，值为 hans")
    texts = {
        getattr(node, attribute): None
        for elements in sources.values() for element in elements
        if element.get("name") != "ui_variant"
        for node, attribute in text_slots(element)
    }
    translations = {} if arguments.check_structure else convert(texts)
    stale = []
    for directory, elements in sources.items():
        for index, (qualifier, variant) in enumerate(LOCALES):
            destination = directory / qualifier / "strings.xml"
            if arguments.check_structure:
                localized = read_strings(destination)
                markers = [node.text for node in localized if node.get("name") == "ui_variant"]
                expected_markers = [variant] if directory == ANDROID / "res" else []
                if markers != expected_markers or (
                    [resource_contract(node) for node in localized]
                    != [resource_contract(node) for node in elements]
                ):
                    stale.append(str(destination.relative_to(ROOT)))
                continue
            expected = render(elements, translations, index, variant)
            if arguments.check:
                if not destination.is_file() or destination.read_bytes() != expected:
                    stale.append(str(destination.relative_to(ROOT)))
            else:
                destination.parent.mkdir(parents=True, exist_ok=True)
                destination.write_bytes(expected)
    if stale:
        print("以下繁体资源需要重新生成：", file=sys.stderr)
        print(*stale, sep="\n", file=sys.stderr)
        return 1
    print(f"Android 繁体资源：{len(sources)} 组简体资源，{len(sources) * len(LOCALES)} 个地区文件")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except subprocess.CalledProcessError as error:
        print(error.stderr, file=sys.stderr, end="")
        sys.exit(error.returncode)
    except (OSError, ValueError, ET.ParseError) as error:
        print(error, file=sys.stderr)
        sys.exit(1)
