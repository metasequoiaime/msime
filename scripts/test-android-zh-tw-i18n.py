#!/usr/bin/env python3
"""驗證 Android 台灣繁體中文（zh-rTW）資源完整性與用語合約。

檢查項目：
1. platforms/android/res/values/strings.xml 與 values-zh-rTW/strings.xml 的可翻譯鍵名與格式化預留位置一致；
2. 每個非 full 版本（editions/*/res/values/strings.xml）都有對應的 values-zh-rTW/strings.xml 且鍵名一致；
3. res/layout/*.xml 與 res/menu/*.xml 不含硬編碼中文 UI 屬性（註解除外）；
4. 所有 values-zh-rTW/strings.xml 不含簡體殘留字元或常見大陸資訊用語；
5. ZhTwTextCatalog.java 的簡繁字表長度一致且無重複來源字元。
"""
import re
import sys
import xml.etree.ElementTree as ET
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
ANDROID = ROOT / "platforms/android"
MAIN_VALUES = ANDROID / "res/values/strings.xml"
MAIN_TW = ANDROID / "res/values-zh-rTW/strings.xml"
EDITIONS_DIR = ANDROID / "editions"
CATALOG_JAVA = ANDROID / "java/app/msime/android/ZhTwTextCatalog.java"
S2T_SELF_MAP = ROOT / "scripts/data/zh-tw-s2t-self-map.txt"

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
            raise AssertionError(f"{path.relative_to(ROOT)}: 每行必須剛好一個字元：{line!r}")
        chars.add(line)
    if not chars:
        raise AssertionError(f"{path.relative_to(ROOT)}: 沒有任何字元")
    return chars


def check_tw_text(
    path: Path,
    key: str,
    value: str,
    simplified_map: dict[str, str],
    s2t_self_map: set[str],
    errors: list[str],
) -> None:
    rel = path.relative_to(ROOT)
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


def main() -> None:
    errors: list[str] = []

    if not CATALOG_JAVA.is_file():
        sys.exit(f"缺少 {CATALOG_JAVA.relative_to(ROOT)}")
    simp_chars, trad_chars = extract_catalog_chars(CATALOG_JAVA)
    if len(simp_chars) != len(trad_chars):
        errors.append(
            f"{CATALOG_JAVA.relative_to(ROOT)}: SIMPLIFIED_CHARS({len(simp_chars)}) != TRADITIONAL_CHARS({len(trad_chars)})"
        )
    if len(simp_chars.encode("utf-16-le")) != len(trad_chars.encode("utf-16-le")):
        errors.append(
            f"{CATALOG_JAVA.relative_to(ROOT)}: UTF-16 code-unit length mismatch (non-BMP surrogate char would shift charAt indices)"
        )
    if len(set(simp_chars)) != len(simp_chars):
        errors.append(f"{CATALOG_JAVA.relative_to(ROOT)}: SIMPLIFIED_CHARS 含重複字元")
    simplified_map = dict(zip(simp_chars, trad_chars))
    if not S2T_SELF_MAP.is_file():
        sys.exit(f"缺少 {S2T_SELF_MAP.relative_to(ROOT)}")
    s2t_self_map = load_s2t_self_map(S2T_SELF_MAP)

    # 1. 主資源 values/strings.xml 與 values-zh-rTW/strings.xml
    if not MAIN_TW.is_file():
        sys.exit(f"缺少 {MAIN_TW.relative_to(ROOT)}")
    base_strings = parse_strings(MAIN_VALUES)
    tw_strings = parse_strings(MAIN_TW)

    expected_keys = {k for k, (_, translatable) in base_strings.items() if translatable}
    actual_keys = set(tw_strings.keys())
    missing = sorted(expected_keys - actual_keys)
    extra = sorted(actual_keys - expected_keys)
    if missing:
        errors.append(f"{MAIN_TW.relative_to(ROOT)} 缺少鍵名：{', '.join(missing)}")
    if extra:
        errors.append(f"{MAIN_TW.relative_to(ROOT)} 含多餘或不可翻譯鍵名：{', '.join(extra)}")

    for key in sorted(expected_keys & actual_keys):
        base_val, _ = base_strings[key]
        tw_val, _ = tw_strings[key]
        if PLACEHOLDER_RE.findall(base_val) != PLACEHOLDER_RE.findall(tw_val):
            errors.append(
                f"{MAIN_TW.relative_to(ROOT)} [{key}] 預留位置不一致："
                f"base={PLACEHOLDER_RE.findall(base_val)} tw={PLACEHOLDER_RE.findall(tw_val)}"
            )
        check_tw_text(MAIN_TW, key, tw_val, simplified_map, s2t_self_map, errors)

    # 2. 各子版本 editions/*/res/values-zh-rTW/strings.xml
    edition_count = 0
    for edition_base in sorted(EDITIONS_DIR.glob("*/res/values/strings.xml")):
        edition_count += 1
        edition_tw = edition_base.parents[1] / "values-zh-rTW/strings.xml"
        if not edition_tw.is_file():
            errors.append(f"缺少版本繁體資源：{edition_tw.relative_to(ROOT)}")
            continue
        eb = parse_strings(edition_base)
        et = parse_strings(edition_tw)
        eb_keys = {k for k, (_, tr) in eb.items() if tr}
        et_keys = set(et.keys())
        if eb_keys != et_keys:
            errors.append(
                f"{edition_tw.relative_to(ROOT)} 鍵名與 {edition_base.relative_to(ROOT)} 不一致："
                f"missing={sorted(eb_keys - et_keys)} extra={sorted(et_keys - eb_keys)}"
            )
        for key, (val, _) in et.items():
            check_tw_text(edition_tw, key, val, simplified_map, s2t_self_map, errors)

    # 3. layout / menu XML 不可含硬編碼中文屬性
    for folder in (ANDROID / "res/layout", ANDROID / "res/menu"):
        if not folder.is_dir():
            continue
        for xml_file in sorted(folder.glob("*.xml")):
            stripped = XML_COMMENT_RE.sub("", xml_file.read_text(encoding="utf-8"))
            for line_no, line in enumerate(stripped.splitlines(), 1):
                if CJK_RE.search(line):
                    errors.append(
                        f"{xml_file.relative_to(ROOT)}:{line_no}: 發現硬編碼中文屬性，請抽離至 strings.xml：{line.strip()}"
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
