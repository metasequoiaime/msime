#!/usr/bin/env python3
"""驗證 Android 台灣繁體中文（zh-rTW）資源完整性與用語合約。

檢查項目：
1. platforms/android/res/values/strings.xml 與 values-zh-rTW/strings.xml 的可翻譯鍵名與格式化預留位置一致；
2. 每個非 full 版本（editions/*/res/values/strings.xml）都有對應的 values-zh-rTW/strings.xml 且鍵名一致
   （主檔有、版本缺；版本多出主檔沒有的鍵）；
3. res/layout/*.xml 與 res/menu/*.xml 不含硬編碼中文 UI 屬性（註解除外）；
4. 所有 values-zh-rTW/strings.xml 不含簡體殘留字元或常見大陸資訊用語
   （一對多映射字元在 scripts/data/zh-tw-ambiguous-phrases.txt 的合法詞境內不判定）；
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


def load_ambiguous_phrases(path: Path) -> list[tuple[str, str]]:
    """一對多映射字元的合法繁體詞境白名單（片語, 字元）。

    每行格式 <片語>\\t<字元>；片語必須含該字元。片語外的同字出現不受影響。
    """
    entries: list[tuple[str, str]] = []
    for line in path.read_text(encoding="utf-8").splitlines():
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        parts = line.split("\t")
        if len(parts) != 2:
            raise AssertionError(f"{path}: 每行必須是 <片語>\\t<字元>：{line!r}")
        phrase, ch = parts[0].strip(), parts[1].strip()
        if len(ch) != 1 or ch not in phrase:
            raise AssertionError(f"{path}: 片語 {phrase!r} 不含單一字元 {ch!r}")
        entries.append((phrase, ch))
    if not entries:
        raise AssertionError(f"{path}: 沒有任何片語")
    return entries


def regenerate_ambiguous_phrase_evidence(entries: list[tuple[str, str]]) -> list[str]:
    """以 OpenCC 片語級轉換重算白名單證據；回傳不成立的條目說明。"""
    import opencc

    s2t = opencc.OpenCC("s2t")
    t2s = opencc.OpenCC("t2s")
    problems: list[str] = []
    for phrase, ch in entries:
        # 該字元單獨轉換必須會變，否則不是一對多，白名單沒有意義。
        if s2t.convert(ch) == ch:
            problems.append(f"{phrase}/{ch}: 字元單獨 s2t 不變，不是一對多映射")
            continue
        # 片語級往返必須還原原片語，證明這是該詞境的合法繁體寫法。
        roundtrip = s2t.convert(t2s.convert(phrase))
        if roundtrip != phrase:
            problems.append(f"{phrase}/{ch}: 片語往返得到 {roundtrip!r}，不是合法繁體詞境")
    return problems


def regenerate_s2t_self_map(simplified_map: dict[str, str]) -> set[str]:
    """以 OpenCC s2t 重算「字表內、s2t 轉換後不變」的字元集合。"""
    import opencc

    converter = opencc.OpenCC("s2t")
    return {ch for ch in simplified_map if converter.convert(ch) == ch}


def load_opencc_s2t_source_chars() -> set[str]:
    """OpenCC s2t 對照表的來源字集（STCharacters.txt 的 key）。

    s2t 轉換後不變有兩種原因：表內把字映射回自己，或該字根本不在表內。
    self-map 無法區分兩者，--verify-evidence 用這份字集把涵蓋情況印出來。
    """
    import opencc

    path = Path(opencc.__file__).resolve().parent / "dictionary" / "STCharacters.txt"
    if not path.is_file():
        raise AssertionError(f"opencc 套件缺少 {path}")
    chars: set[str] = set()
    for line in path.read_text(encoding="utf-8").splitlines():
        if not line or line.startswith("#"):
            continue
        chars.add(line.split("\t", 1)[0])
    return chars


def flagged_positions(
    value: str,
    simplified_map: dict[str, str],
    s2t_self_map: set[str],
    ambiguous_phrases: list[tuple[str, str]],
) -> dict[int, str]:
    """回傳應判為簡體殘留的位置（位置 -> 字元）。

    先以字元級證據找出可疑位置，再扣除落在合法繁體詞境白名單片語內的位置。
    白名單只放行「該片語中的該字元」，片語外同字的出現仍保留。
    """
    suspects = {
        i: ch
        for i, ch in enumerate(value)
        if ch in simplified_map and simplified_map[ch] != ch and ch not in s2t_self_map
    }
    if not suspects:
        return {}
    excused: set[int] = set()
    for phrase, ch in ambiguous_phrases:
        start = value.find(phrase)
        while start != -1:
            excused.update(start + offset for offset, pc in enumerate(phrase) if pc == ch)
            start = value.find(phrase, start + 1)
    return {i: ch for i, ch in suspects.items() if i not in excused}


def check_tw_text(
    path: Path,
    root: Path,
    key: str,
    value: str,
    simplified_map: dict[str, str],
    s2t_self_map: set[str],
    ambiguous_phrases: list[tuple[str, str]],
    errors: list[str],
) -> None:
    rel = path.relative_to(root)
    # 簡體殘留判定需同時滿足兩個有依據的條件：
    # 1. 專案字表（ZhTwTextCatalog）把該字對應到不同的繁體字；
    # 2. OpenCC s2t 也把該字轉成不同字（s2t_self_map 列出無差異的字）。
    # 一對多映射字若落在片語級證據支持的合法詞境內（ambiguous_phrases），不判定。
    bad_chars = sorted(set(flagged_positions(value, simplified_map, s2t_self_map, ambiguous_phrases).values()))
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

# (字元, 新規則是否應判定為簡體殘留, 類別, 說明)
# 類別：
#   simplified      真陽性：簡體字元，必須判定
#   false-positive  誤報路徑：合法繁體或不在字表的繁體對應字，不得判定
#   ambiguous       一對多字元：字表與 OpenCC 都指向繁體；單字仍判定，
#                   但在片語白名單的合法詞境（如「准許」「皇后」「公里」）內不判定。
FIXTURE_CASES = [
    ("准", True, "ambiguous", "一對多 准／準：單字判定；「准許」「批准」詞境由片語白名單放行"),
    ("里", True, "ambiguous", "一對多 里／裡：單字判定；「公里」詞境由片語白名單放行"),
    ("后", True, "ambiguous", "一對多 后／後：單字判定；「皇后」詞境由片語白名單放行"),
    ("备", True, "simplified", "备→備"),
    ("说", True, "simplified", "说→說"),
    ("门", True, "simplified", "门→門"),
    ("车", True, "simplified", "车→車"),
    ("电", True, "simplified", "电→電"),
    ("写", True, "simplified", "写→寫"),
    ("见", True, "simplified", "见→見"),
    ("点", True, "simplified", "点→點"),
    ("线", True, "simplified", "线→線"),
    ("周", False, "false-positive", "OpenCC s2t 回傳原字（identity 對照）"),
    ("志", False, "false-positive", "OpenCC s2t 回傳原字（identity 對照）"),
    ("松", False, "false-positive", "OpenCC s2t 回傳原字（identity 對照）"),
    ("棱", False, "false-positive", "舊規則誤報，新規則不報（OpenCC s2t 無差異）"),
    ("着", False, "false-positive", "OpenCC s2t 回傳原字（identity 對照）"),
    ("準", False, "false-positive", "繁體對應字不在字表，本來就不該被檢查"),
    ("備", False, "false-positive", "繁體對應字不在字表，本來就不該被檢查"),
    ("裡", False, "false-positive", "繁體對應字不在字表，本來就不該被檢查"),
    ("臺", False, "false-positive", "繁體對應字不在字表，本來就不該被檢查"),
    ("後", False, "false-positive", "繁體對應字不在字表，本來就不該被檢查"),
    ("乾", False, "false-positive", "繁體對應字不在字表，本來就不該被檢查"),
    ("幹", False, "false-positive", "繁體對應字不在字表，本來就不該被檢查"),
]

# 字串層 fixture：整個字串交給真正的 check_tw_text，斷言被判定為簡體殘留的字元集合。
# 類別：
#   clean           合法繁體字串，不得有任何判定
#   simplified      真陽性字串，必須判定出指定的字元
STRING_FIXTURE_CASES = [
    ("周遭", set(), "clean", "周 為 identity 對照"),
    ("松山", set(), "clean", "松 為 identity 對照"),
    ("着實", set(), "clean", "着 為 identity 對照"),
    ("標準", set(), "clean", "準 不在字表"),
    ("備份", set(), "clean", "備 不在字表"),
    ("裡面", set(), "clean", "裡 不在字表"),
    ("臺灣", set(), "clean", "臺 不在字表"),
    ("後面", set(), "clean", "後 不在字表"),
    ("乾淨", set(), "clean", "淨 不在字表"),
    ("之後", set(), "clean", "後 不在字表"),
    ("玻璃", set(), "clean", "無字表字元"),
    ("", set(), "clean", "邊界：空字串"),
    ("准許", set(), "clean", "片語白名單：OpenCC 准许 -> 准許 保留 准"),
    ("批准", set(), "clean", "片語白名單：OpenCC 批准 -> 批准 保留 准"),
    ("皇后", set(), "clean", "片語白名單：OpenCC 皇后 -> 皇后 保留 后"),
    ("公里", set(), "clean", "片語白名單：OpenCC 公里 -> 公里 保留 里"),
    ("不准", {"准"}, "simplified", "邊界：不准 不在白名單（t2s 後 s2t 得到 不準），仍判定"),
    ("里面", {"里"}, "simplified", "邊界：里面 不在白名單（正確為 裏面），仍判定"),
    ("皇后标准", {"准", "标"}, "simplified", "混合：白名單片語外的 准 仍判定"),
    ("公里后面", {"后"}, "simplified", "混合：白名單片語外的 后 仍判定"),
    ("准許备份", {"备"}, "simplified", "混合：白名單片語內放行、其他簡體字仍判定"),
    ("标准", {"准", "标"}, "simplified", "簡體字串"),
    ("备份", {"备"}, "simplified", "簡體字串"),
    ("后面", {"后"}, "simplified", "簡體字串"),
    ("台湾", {"湾"}, "simplified", "簡體字串"),
    ("设置", {"设"}, "simplified", "簡體字串"),
    ("网络", {"网", "络"}, "simplified", "簡體字串"),
]

# --verify-evidence 時斷言這些 fixture 取樣字元都在 OpenCC s2t 對照表內（涵蓋率）。
OPENCC_COVERAGE_SAMPLE = ["准", "里", "后", "备", "说"]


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
    category_totals: dict[str, int] = {}
    category_ok: dict[str, int] = {}
    print("fixture: simplified detection (legacy whitelist vs catalog+OpenCC evidence)")
    for ch, expected, category, note in FIXTURE_CASES:
        legacy = legacy_is_simplified(ch, simplified_map)
        new = is_simplified(ch, simplified_map, s2t_self_map)
        if not legacy and new:
            missed_by_legacy += 1
            caught_by_new += 1
        if legacy and not new:
            flagged_by_legacy += 1
            cleared_by_new += 1
        ok = new == expected
        category_totals[category] = category_totals.get(category, 0) + 1
        category_ok[category] = category_ok.get(category, 0) + (1 if ok else 0)
        status = "ok" if ok else "FAIL"
        print(f"  {ch}  legacy={'flag' if legacy else 'miss':4s} new={'flag' if new else 'miss':4s} "
              f"expected={'flag' if expected else 'miss':4s} {status}  [{category}] ({note})")
        if not ok:
            errors.append(f"fixture [{ch}] 新規則結果不符預期（expected={expected} new={new}）")
    print(
        f"  fixture summary: legacy missed {missed_by_legacy} / new caught {caught_by_new}; "
        f"legacy false-positive {flagged_by_legacy} / new cleared {cleared_by_new}; "
        + "; ".join(f"{cat} {category_ok.get(cat, 0)}/{total}" for cat, total in sorted(category_totals.items()))
    )
    return errors


def run_string_fixture(
    simplified_map: dict[str, str],
    s2t_self_map: set[str],
    ambiguous_phrases: list[tuple[str, str]],
) -> list[str]:
    """字串層 fixture：驗證 check_tw_text 與字元規則一致，並斷言每個字串的判定集合。"""
    errors: list[str] = []
    fake_root = Path("fixture-root")
    fake_path = fake_root / "values-zh-rTW/strings.xml"
    category_totals: dict[str, int] = {}
    category_ok: dict[str, int] = {}
    print("fixture: string-level check_tw_text")
    for value, expected, category, note in STRING_FIXTURE_CASES:
        errs: list[str] = []
        check_tw_text(fake_path, fake_root, "fixture", value, simplified_map, s2t_self_map, ambiguous_phrases, errs)
        reported = any("含簡體字元殘留" in err for err in errs)
        flagged = set(flagged_positions(value, simplified_map, s2t_self_map, ambiguous_phrases).values())
        ok = flagged == expected and reported == bool(expected)
        category_totals[category] = category_totals.get(category, 0) + 1
        category_ok[category] = category_ok.get(category, 0) + (1 if ok else 0)
        status = "ok" if ok else "FAIL"
        print(f"  {value}  flagged={''.join(sorted(flagged)) or '-':4s} "
              f"expected={''.join(sorted(expected)) or '-':4s} {status}  [{category}] ({note})")
        if flagged != expected:
            errors.append(
                f"string fixture [{value}] 判定集合不符預期（expected={sorted(expected)} flagged={sorted(flagged)}）"
            )
        if reported != bool(expected):
            errors.append(
                f"string fixture [{value}] check_tw_text 回報={reported} 與判定集合={sorted(flagged)} 不一致"
            )
    print(
        "  fixture summary: "
        + "; ".join(f"{cat} {category_ok.get(cat, 0)}/{total}" for cat, total in sorted(category_totals.items()))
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
    ambiguous_phrases_path = root / "scripts/data/zh-tw-ambiguous-phrases.txt"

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
    if not ambiguous_phrases_path.is_file():
        sys.exit(f"缺少 {ambiguous_phrases_path.relative_to(root)}")
    ambiguous_phrases = load_ambiguous_phrases(ambiguous_phrases_path)
    for phrase, ch in ambiguous_phrases:
        if ch not in simplified_map or simplified_map[ch] == ch or ch in s2t_self_map:
            errors.append(
                f"{ambiguous_phrases_path.relative_to(root)}: {phrase}/{ch} 不是字表中會被判定的字元"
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

        # 涵蓋率：fixture 取樣字元必須真的在 OpenCC s2t 對照表內，
        # 否則「s2t 無差異」可能只是表裡沒有這個字，證據是空的。
        source_chars = load_opencc_s2t_source_chars()
        covered = [ch for ch in OPENCC_COVERAGE_SAMPLE if ch in source_chars]
        print(
            f"evidence coverage: fixture 取樣 {len(covered)}/{len(OPENCC_COVERAGE_SAMPLE)} "
            f"在 OpenCC s2t 對照表內（{''.join(OPENCC_COVERAGE_SAMPLE)}）"
            f"；表外={''.join(ch for ch in OPENCC_COVERAGE_SAMPLE if ch not in source_chars) or '-'}"
        )
        if len(covered) != len(OPENCC_COVERAGE_SAMPLE):
            errors.append(
                f"OpenCC s2t 對照表未涵蓋 fixture 取樣字元："
                f"{''.join(ch for ch in OPENCC_COVERAGE_SAMPLE if ch not in source_chars)}"
            )
        identity_mapped = sorted(s2t_self_map & source_chars)
        absent = sorted(s2t_self_map - source_chars)
        print(
            f"evidence coverage: self-map {len(s2t_self_map)} 字中 "
            f"{len(identity_mapped)} 字在表內映射回自己（{''.join(identity_mapped) or '-'}）、"
            f"{len(absent)} 字不在表內（{''.join(absent) or '-'}，同樣視為無簡繁差異）"
        )

        # 片語白名單：每個詞境都必須通過 OpenCC 片語級往返，且該字單獨轉換會變。
        phrase_problems = regenerate_ambiguous_phrase_evidence(ambiguous_phrases)
        if phrase_problems:
            errors.extend(
                f"{ambiguous_phrases_path.relative_to(root)}: {problem}" for problem in phrase_problems
            )
        else:
            print(
                f"evidence ok: {ambiguous_phrases_path.relative_to(root)} 片語級證據一致"
                f"（{len(ambiguous_phrases)} 詞：{'、'.join(phrase for phrase, _ in ambiguous_phrases)}）"
            )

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
        check_tw_text(main_tw, root, key, tw_val, simplified_map, s2t_self_map, ambiguous_phrases, errors)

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
            check_tw_text(edition_tw, root, key, val, simplified_map, s2t_self_map, ambiguous_phrases, errors)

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
    errors.extend(run_simplified_fixture(simplified_map, s2t_self_map))
    # 5. fixture：字串層（check_tw_text 的實際判定集合）
    errors.extend(run_string_fixture(simplified_map, s2t_self_map, ambiguous_phrases))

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
