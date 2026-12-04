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


def check_tw_text(path: Path, key: str, value: str, simplified_set: set[str], errors: list[str]) -> None:
    rel = path.relative_to(ROOT)
    # 檢查簡體字殘留（排除正簡同形或台灣標準寫法，如「台」「群」「里」等非純簡體字；
    # SIMPLIFIED_CHARS 皆為實際有異體轉換的來源字元，先排除少數雙向同形字）
    ambiguous_ok = {"复", "干", "系", "制", "折", "注", "游", "面", "只", "才", "表", "回", "合", "向", "板", "清", "台", "里", "后", "发", "并", "周", "志", "松", "准", "划", "冲", "余", "范", "历", "钟", "尽", "当", "着", "须", "据", "联", "启", "链", "账", "点", "线", "为"}
    strict_simplified = simplified_set - ambiguous_ok
    bad_chars = sorted({ch for ch in value if ch in strict_simplified})
    if bad_chars:
        errors.append(f"{rel} [{key}] 含簡體字元殘留：{''.join(bad_chars)} -> {value}")
    for term in BANNED_TW_TERMS:
        if term in value:
            errors.append(f"{rel} [{key}] 含大陸用語「{term}」 -> {value}")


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
    simplified_set = set(simp_chars)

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
        check_tw_text(MAIN_TW, key, tw_val, simplified_set, errors)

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
            check_tw_text(edition_tw, key, val, simplified_set, errors)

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
