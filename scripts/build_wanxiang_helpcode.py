#!/usr/bin/env python3
"""从万象 v18.4.0 的万象辅助版生成可导入的单字辅助码表。"""

import argparse
import hashlib
import re
import zipfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
RELEASE = "https://github.com/amzxyz/rime-wanxiang/releases/tag/v18.4.0"
ARCHIVE_SIZE = 30_307_169
ARCHIVE_SHA256 = "7bcf1cf7b6adfa58ed57d2ac823af2c5f6d55e74f06ab69ea04fe8a7a860ca13"
MEMBER = "dicts/zi.pro.dict.yaml"
MEMBER_SHA256 = "b61e317c5f85f7044dee351f047672cdd6d2aac5896f6e17a077fefd10f50ea9"
OUTPUT = ROOT / "resources/helpcodes/import/wanxiang-wx-helpcode.txt"
HEADER = (
    "# name: 万象辅助码\n"
    "# name_en: Wanxiang auxiliary codes\n"
    "# 来源：amzxyz / Rime 万象拼音增强版的万象辅助数据，源词库作者 amzxyz。\n"
    f"# 发布：{RELEASE}（rime-wanxiang-wx-fuzhu.zip / {MEMBER}）\n"
    "# 许可：CC BY 4.0，https://creativecommons.org/licenses/by/4.0/\n"
    "# 转换：只保留单字及分号后的双字母辅助码，合并同字同码的读音行，略过无辅助码的字，按码位排序。\n"
)


def read_dictionary(source: Path) -> str:
    with source.open("rb") as handle:
        size = handle.seek(0, 2)
        handle.seek(0)
        if size != ARCHIVE_SIZE or hashlib.file_digest(handle, "sha256").hexdigest() != ARCHIVE_SHA256:
            raise ValueError("请使用 v18.4.0 官方发布的 rime-wanxiang-wx-fuzhu.zip")
        with zipfile.ZipFile(handle) as bundle:
            raw = bundle.read(MEMBER)
    if hashlib.sha256(raw).hexdigest() != MEMBER_SHA256:
        raise ValueError("上游单字词典的摘要不符")
    return raw.decode("utf-8-sig")


def render_table(dictionary: str) -> bytes:
    header, separator, rows = dictionary.partition("\n...\n")
    if not separator or "\nname: zi\n" not in header:
        raise ValueError("单字词典缺少名称或正文分隔符")

    codes: dict[str, str] = {}
    for number, row in enumerate(rows.split("\n"), start=header.count("\n") + 3):
        if not row or row.startswith("#"):
            continue
        columns = row.split("\t")
        if len(columns) != 3:
            raise ValueError(f"第 {number} 行应有字、编码和权重三列")
        character, spelling, _ = columns
        if len(character) != 1 or character.isascii() or character.isspace():
            raise ValueError(f"第 {number} 行不是单字")
        reading, separator, code = spelling.partition(";")
        if not reading or not separator or (code and re.fullmatch(r"[a-z]{2}", code) is None):
            raise ValueError(f"第 {number} 行不是「读音;辅助码」")
        if codes.setdefault(character, code) != code:
            raise ValueError(f"第 {number} 行的「{character}」存在不同的辅助码")

    if len(codes) != 43_329 or sum(not code for code in codes.values()) != 41:
        raise ValueError("单字或空码数量与 v18.4.0 万象辅助版不符")
    rendered = "".join(f"{character}={code}\n" for character, code in sorted(codes.items()) if code)
    return (HEADER + rendered).encode("utf-8")


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("archive", type=Path, help="官方发布的 rime-wanxiang-wx-fuzhu.zip")
    parser.add_argument("--check", action="store_true", help="逐字节核对仓库中的表")
    args = parser.parse_args()
    try:
        table = render_table(read_dictionary(args.archive))
        if args.check:
            if OUTPUT.read_bytes() != table:
                raise ValueError("仓库中的万象辅助码表与生成结果不符")
        else:
            OUTPUT.write_bytes(table)
    except (OSError, ValueError, zipfile.BadZipFile) as error:
        parser.error(str(error))


if __name__ == "__main__":
    main()
