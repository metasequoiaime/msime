#!/usr/bin/env python3
"""驗證 Android 台灣繁體中文（zh-rTW）資源完整性與用語合約。

檢查項目：
1. platforms/android/res/values/strings.xml 與 values-zh-rTW/strings.xml 的可翻譯鍵名與格式化預留位置一致；
2. 每個非 full 版本（editions/*/res/values/strings.xml）都有對應的 values-zh-rTW/strings.xml 且鍵名一致
   （主檔有、版本缺；版本多出主檔沒有的鍵）；
3. res/layout/*.xml 與 res/menu/*.xml 不含硬編碼中文 UI 屬性（註解除外）；
4. 所有 values-zh-rTW/strings.xml 不含簡體殘留字元或常見大陸資訊用語；
5. ZhTwTextCatalog.java 的簡繁字表長度一致且無重複來源字元。

CLI 契約：
  --help                exit 0
  發現問題              exit 1
  乾淨                  exit 0
  --root PATH           對指定工作樹執行（預設：本腳本所在 repo）
  --verify-evidence     以 OpenCC s2t 重算 scripts/data/zh-tw-s2t-self-map.txt 並比對
"""
import argparse
import re
import sys
import xml.etree.ElementTree as ET
from pathlib import Path

DEFAULT_ROOT = Path(__file__).resolve().parents[1]

PLACEHOLDER_RE = re.compile(r"%(?:\d+\$)?[-#+ 0,(]*\d*(?:\.\d+)?[a-zA-Z%]")
CJK_RE = re.compile(r"[\u4e00-\u9fff]")
XML_COMMENT_RE = re.compile(r"<!--.*?-->", re.S)

# 台灣繁體資源中嚴禁出現的大陸常見用語（含簡體與僅轉字形之版本）
BANNED_TW_TERMS = [
    "设置", "設置", "默认", "默認", "剪贴板", "剪貼板", "屏幕", "网络", "網絡",
    "信息", "数据", "數據", "文件夹", "文件夾", "搜索", "复制", "粘贴", "粘貼",
    "撤销", "撤銷", "登录", "登錄", "退出登录", "退出登錄", "账号", "賬號",
    "菜单", "菜單", "润色", "潤色", "服务器", "服務器", "刷新", "反馈", "反饋",
    "导入", "導入", "导出", "導出", "自定义", "自定義", "光标", "光標",
    "字体", "字體", "字号", "字號", "缓存", "緩存", "链接", "鏈接", "插件",
    "接口", "令牌", "凭据", "憑據", "鉴权", "鑒權", "网盘", "網盤",
    "软件", "軟件", "硬件", "视频", "視頻", "音频", "音頻", "内存", "內存",
    "调试", "調試", "卸载", "卸載", "加载", "加載", "点击", "點擊", "社区", "社區",
]


def parse_strings(path: Path) -> dict[str, tuple[str, bool]]:
    tree = ET.parse(path)
    result: dict[str, tuple[str, bool]] = {}
    for elem in tree.getroot().findall("string"):
        name = elem.attrib["name"]
        translatable = elem.attrib.get("translatable", "true").lower() != "false"
        text = "".join(elem.itertext())
        result[name] = (text, translatable)
    return result


def extract_catalog_chars(path: Path) -> tuple[str, str]:
    src = path.read_text(encoding="utf-8")

    def read_const(const_name: str) -> str:
        m = re.search(rf"static final String {const_name}\s*=\s*(.*?);", src, re.S)
        if not m:
            raise AssertionError(f"找不到 {const_name}")
        return "".join(re.findall(r'"([^"]*)"', m.group(1)))

    return read_const("SIMPLIFIED_CHARS"), read_const("TRADITIONAL_CHARS")


def load_s2t_self_map(path: Path) -> set[str]:
    """OpenCC s2t 無簡繁差異的字元（見資料檔開頭的來源與產生方式）。"""
    chars: set[str] = set()
    for line in path.read_text(encoding="utf-8").splitlines():
        line = line.strip()
        if not line or line.startswith("#"):
            continue
        if len(line) != 1:
            raise AssertionError(f"{path}: 每行必須剛好一個字元：{line!r}")
        chars.add(line)
    if not chars:
        raise AssertionError(f"{path}: 沒有任何字元")
    return chars


def regenerate_s2t_self_map(simplified_map: dict[str, str]) -> set[str]:
    """以 OpenCC s2t 重算「字表內、s2t 轉換後不變」的字元集合。"""
    import opencc

    converter = opencc.OpenCC("s2t")
    return {ch for ch in simplified_map if converter.convert(ch) == ch}


def check_tw_text(
    path: Path,
    root: Path,
    key: str,
    value: str,
    simplified_map: dict[str, str],
    s2t_self_map: set[str],
    errors: list[str],
) -> None:
    rel = path.relative_to(root)
    # 簡體殘留判定需同時滿足兩個有依據的條件：
    # 1. 專案字表（ZhTwTextCatalog）把該字對應到不同的繁體字；
    # 2. OpenCC s2t 也把該字轉成不同字（s2t_self_map 列出無差異的字）。
    # 不再使用手寫白名單。
    bad_chars = sorted(
        {
            ch
            for ch in value
            if ch in simplified_map and simplified_map[ch] != ch and ch not in s2t_self_map
        }
    )
    if bad_chars:
        errors.append(f"{rel} [{key}] 含簡體字元殘留：{''.join(bad_chars)} -> {value}")
    for term in BANNED_TW_TERMS:
        if term in value:
            errors.append(f"{rel} [{key}] 含大陸用語「{term}」 -> {value}")


def compare_key_sets(
    base_path: Path,
    base_keys: set[str],
    target_path: Path,
    target_keys: set[str],
    root: Path,
    errors: list[str],
) -> None:
    """主檔與目標檔的可翻譯鍵名必須完全相同（缺鍵或多鍵都算錯）。"""
    missing = sorted(base_keys - target_keys)
    extra = sorted(target_keys - base_keys)
    if missing:
        errors.append(
            f"{target_path.relative_to(root)} 缺少鍵名（{base_path.relative_to(root)} 有）：{', '.join(missing)}"
        )
    if extra:
        errors.append(
            f"{target_path.relative_to(root)} 含多餘鍵名（{base_path.relative_to(root)} 沒有）：{', '.join(extra)}"
        )


# 前一版腳本的手寫白名單，僅保留在 fixture 中用來示範行為差異，不參與實際檢查。
LEGACY_AMBIGUOUS_OK = {"复", "干", "系", "制", "折", "注", "游", "面", "只", "才", "表", "回", "合", "向", "板", "清", "台", "里", "后", "发", "并", "周", "志", "松", "准", "划", "冲", "余", "范", "历", "钟", "尽", "当", "着", "须", "据", "联", "启", "链", "账", "点", "线", "为"}

# (字元, 新規則是否應判定為簡體殘留, 說明)
FIXTURE_CASES = [
    ("准", True, "舊規則漏（白名單放行），新規則抓"),
    ("里", True, "舊規則漏（白名單放行），新規則抓"),
    ("后", True, "舊規則漏（白名單放行），新規則抓"),
    ("棱", False, "舊規則誤報，新規則不報（OpenCC s2t 無差異）"),
    ("周", False, "台灣標準寫法，不應誤報"),
    ("志", False, "台灣標準寫法，不應誤報"),
    ("松", False, "台灣標準寫法，不應誤報"),
    ("着", False, "台灣標準寫法，不應誤報"),
    ("台", False, "台灣標準寫法，不應誤報"),
    ("裡", False, "台灣標準寫法，不應誤報"),
    ("著", False, "台灣標準寫法，不應誤報"),
]


def legacy_is_simplified(ch: str, simplified_map: dict[str, str]) -> bool:
    return ch in simplified_map and simplified_map[ch] != ch and ch not in LEGACY_AMBIGUOUS_OK


def is_simplified(ch: str, simplified_map: dict[str, str], s2t_self_map: set[str]) -> bool:
    return ch in simplified_map and simplified_map[ch] != ch and ch not in s2t_self_map


def run_simplified_fixture(simplified_map: dict[str, str], s2t_self_map: set[str]) -> list[str]:
    errors: list[str] = []
    missed_by_legacy = 0
    caught_by_new = 0
    flagged_by_legacy = 0
    cleared_by_new = 0
    print("fixture: simplified detection (legacy whitelist vs catalog+OpenCC evidence)")
    for ch, expected, note in FIXTURE_CASES:
        legacy = legacy_is_simplified(ch, simplified_map)
        new = is_simplified(ch, simplified_map, s2t_self_map)
        if not legacy and new:
            missed_by_legacy += 1
            caught_by_new += 1
        if legacy and not new:
            flagged_by_legacy += 1
            cleared_by_new += 1
        status = "ok" if new == expected else "FAIL"
        print(f"  {ch}  legacy={'flag' if legacy else 'miss':4s} new={'flag' if new else 'miss':4s} "
              f"expected={'flag' if expected else 'miss':4s} {status}  ({note})")
        if new != expected:
            errors.append(f"fixture [{ch}] 新規則結果不符預期（expected={expected} new={new}）")
    print(
        f"  fixture summary: legacy missed {missed_by_legacy} / new caught {caught_by_new}; "
        f"legacy false-positive {flagged_by_legacy} / new cleared {cleared_by_new}"
    )
    return errors


def parse_args(argv: list[str] | None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="驗證 Android zh-rTW 資源完整性、用語合約與簡體殘留。",
        epilog="exit 0：乾淨；exit 1：發現問題。",
    )
    parser.add_argument(
        "--root",
        type=Path,
        default=DEFAULT_ROOT,
        help="要檢查的工作樹根目錄（預設：本腳本所在的 repo）。",
    )
    parser.add_argument(
        "--verify-evidence",
        action="store_true",
        help="用 OpenCC s2t 重算 scripts/data/zh-tw-s2t-self-map.txt 並比對（需 pip install opencc）。",
    )
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> None:
    args = parse_args(argv)
    root = args.root.resolve()
    android = root / "platforms/android"
    main_values = android / "res/values/strings.xml"
    main_tw = android / "res/values-zh-rTW/strings.xml"
    editions_dir = android / "editions"
    catalog_java = android / "java/app/msime/android/ZhTwTextCatalog.java"
    s2t_self_map_path = root / "scripts/data/zh-tw-s2t-self-map.txt"

    errors: list[str] = []

    if not catalog_java.is_file():
        sys.exit(f"缺少 {catalog_java.relative_to(root)}")
    simp_chars, trad_chars = extract_catalog_chars(catalog_java)
    if len(simp_chars) != len(trad_chars):
        errors.append(
            f"{catalog_java.relative_to(root)}: SIMPLIFIED_CHARS({len(simp_chars)}) != TRADITIONAL_CHARS({len(trad_chars)})"
        )
    if len(simp_chars.encode("utf-16-le")) != len(trad_chars.encode("utf-16-le")):
        errors.append(
            f"{catalog_java.relative_to(root)}: UTF-16 code-unit length mismatch (non-BMP surrogate char would shift charAt indices)"
        )
    if len(set(simp_chars)) != len(simp_chars):
        errors.append(f"{catalog_java.relative_to(root)}: SIMPLIFIED_CHARS 含重複字元")
    simplified_map = dict(zip(simp_chars, trad_chars))
    if not s2t_self_map_path.is_file():
        sys.exit(f"缺少 {s2t_self_map_path.relative_to(root)}")
    s2t_self_map = load_s2t_self_map(s2t_self_map_path)
    stale = sorted(s2t_self_map - set(simplified_map))
    if stale:
        errors.append(
            f"{s2t_self_map_path.relative_to(root)} 含字表已不存在的字元：{''.join(stale)}"
        )

    if args.verify_evidence:
        try:
            regenerated = regenerate_s2t_self_map(simplified_map)
        except ImportError:
            sys.exit("--verify-evidence 需要 OpenCC：pip install opencc")
        if regenerated != s2t_self_map:
            errors.append(
                f"{s2t_self_map_path.relative_to(root)} 與 OpenCC s2t 重算結果不一致："
                f"缺少={''.join(sorted(regenerated - s2t_self_map)) or '-'} "
                f"多出={''.join(sorted(s2t_self_map - regenerated)) or '-'}"
            )
        else:
            print(f"evidence ok: {s2t_self_map_path.relative_to(root)} 與 OpenCC s2t 一致（{len(regenerated)} 字）")

    # 1. 主資源 values/strings.xml 與 values-zh-rTW/strings.xml
    if not main_tw.is_file():
        sys.exit(f"缺少 {main_tw.relative_to(root)}")
    base_strings = parse_strings(main_values)
    tw_strings = parse_strings(main_tw)

    expected_keys = {k for k, (_, translatable) in base_strings.items() if translatable}
    actual_keys = set(tw_strings.keys())
    compare_key_sets(main_values, expected_keys, main_tw, actual_keys, root, errors)

    for key in sorted(expected_keys & actual_keys):
        base_val, _ = base_strings[key]
        tw_val, _ = tw_strings[key]
        if PLACEHOLDER_RE.findall(base_val) != PLACEHOLDER_RE.findall(tw_val):
            errors.append(
                f"{main_tw.relative_to(root)} [{key}] 預留位置不一致："
                f"base={PLACEHOLDER_RE.findall(base_val)} tw={PLACEHOLDER_RE.findall(tw_val)}"
            )
        check_tw_text(main_tw, root, key, tw_val, simplified_map, s2t_self_map, errors)

    # 2. 各子版本 editions/*/res/values-zh-rTW/strings.xml
    edition_count = 0
    for edition_base in sorted(editions_dir.glob("*/res/values/strings.xml")):
        edition_count += 1
        edition_tw = edition_base.parents[1] / "values-zh-rTW/strings.xml"
        if not edition_tw.is_file():
            errors.append(f"缺少版本繁體資源：{edition_tw.relative_to(root)}")
            continue
        eb = parse_strings(edition_base)
        et = parse_strings(edition_tw)
        eb_keys = {k for k, (_, tr) in eb.items() if tr}
        et_keys = set(et.keys())
        compare_key_sets(edition_base, eb_keys, edition_tw, et_keys, root, errors)
        for key, (val, _) in et.items():
            check_tw_text(edition_tw, root, key, val, simplified_map, s2t_self_map, errors)

    # 3. layout / menu XML 不可含硬編碼中文屬性
    for folder in (android / "res/layout", android / "res/menu"):
        if not folder.is_dir():
            continue
        for xml_file in sorted(folder.glob("*.xml")):
            stripped = XML_COMMENT_RE.sub("", xml_file.read_text(encoding="utf-8"))
            for line_no, line in enumerate(stripped.splitlines(), 1):
                if CJK_RE.search(line):
                    errors.append(
                        f"{xml_file.relative_to(root)}:{line_no}: 發現硬編碼中文屬性，請抽離至 strings.xml：{line.strip()}"
                    )

    # 4. fixture：舊規則（手寫白名單）與新規則（字表＋OpenCC 證據）的行為差異
    fixture_errors = run_simplified_fixture(simplified_map, s2t_self_map)
    errors.extend(fixture_errors)

    if errors:
        for err in errors:
            print(err)
        sys.exit(f"android zh-rTW i18n 檢查失敗（共 {len(errors)} 項）")

    print(
        f"android zh-rTW i18n ok: {len(expected_keys)} main strings, "
        f"{edition_count} editions, {len(simp_chars)} catalog chars, 0 hardcoded layout CJK"
    )


if __name__ == "__main__":
    main()
