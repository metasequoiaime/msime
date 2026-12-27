#!/usr/bin/env python3
"""Keep the settings page's Preferences shape and the Rust document in step.

设置页能写、Rust 偏好结构里却没有字段的键，是一个永远不生效的开关。偏好结构以前带 `deny_unknown_fields`，这样的键会让整次保存失败，三个智能标点子开关就因此让设置窗口什么都存不下来；现在偏好文档容忍并保留本版本不认识的键（见 `.agents/notes/implemented/architecture/2026-10-15-preferences-keep-unknown-fields.md`），保存不再失败，键原样留在文档里，但没有任何代码读它。失败变得悄无声息，所以这道检查仍然必要。

A field only Rust has is the milder direction: a setting nobody can reach from
the settings page. Those exist on purpose sometimes, so they are listed here
with the reason rather than being reported.

Types are paired two ways. Same-named types are compared as before, and every Rust struct reachable from `Preferences` is also paired with whatever the page declares for the field that holds it - a named type, possibly from another file under `packages/ui/src`, or an inline object such as `diagnostic_log?: { server?: boolean; tsf?: boolean }`. Pairing by name alone left seven reachable structs uncompared because the page spells them inline, and a reachable struct with no page counterpart at all now fails instead of being skipped. Struct-level `rename_all = "camelCase"` is applied to the Rust side, since that is the spelling the page has to write.
"""

from __future__ import annotations

import pathlib
import re
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
UI = ROOT / "packages/ui/src/index.tsx"
RUST = ROOT / "crates/client-core/src/preferences.rs"

# Rust fields with no control on the settings page, and why.
RUST_ONLY: dict[str, set[str]] = {
    "Preferences": {
        # #11521 的模式图标选择等待 macOS 正式原生设置入口；迁移期间不向 React 或冻结的 AppKit 回退设置新增控件。
        "input_mode_glyph_icons",
        # 阿里云翻译只在 Android 原生翻译设置页提供；packages/ui 不新增设置入口。
        "aliyun_translation",
        # 嵌入式翻译只接三个桌面的原生入口；AGENTS.md 禁止向 React 新增设置，入口随同草稿 PR 接线。
        "local_translation",
        # 智能标点默认开的一次性迁移标记，不是设置：读入时由 client-core 设上，保存时只增不减，设置页不显示也不写它。
        "smart_punctuation_migrated",
        # AI 辅助翻译统一成显式选择时的一次性迁移标记，不是设置：读入时由 client-core 设上，保存时只增不减，设置页不显示也不写它。
        "translation_ai_migrated",
        # 整句联想默认「增强」的一次性迁移标记，不是设置：读入时由 client-core 设上，保存时只增不减，设置页不显示也不写它。
        "keyboard_reranker_migrated",
        # 快捷符号当前只有 iOS 原生设置页提供编辑，其他宿主保留共享字段，不在 React 设置页重复增加入口。
        "touch_quick_punctuation_symbols",
        # 英文 26 键滑动符号只在 Android 原生键盘手势页编辑。
        "touch_english_swipe_symbols",
        # 「输入后返回主键盘」只在 iOS 原生键盘页提供编辑，其他宿主没有这组符号页，React 设置页不显示。
        "touch_return_to_letters_symbols",
        # 分离式键盘右侧重复 G、V 只由 iOS 原生「键盘」设置提供，其他宿主保留该共享字段。
        "touch_keyboard_split_letter_duplicates",
        # 日语九键连点切换只在 Android 原生输入设置页提供，其他宿主保留共享字段，React 设置页不显示。
        "touch_japanese_toggle_input",
        # 「空格选联想词」只在 Android 原生表达页提供，其他平台沿用原规则，React 设置页不显示。
        "next_word_prediction_space_selects",
        # 文本编辑触控板仅由 Android 原生设置页呈现，其他宿主保留文档字段，不在 React 页提供无效入口。
        "android_text_trackpad",
        # 九键滑动拼音和方向仅由 Android 原生键盘设置页提供。
        "android_nine_key_flick_pinyin",
        "android_nine_key_flick_layout",
        # 拼写编辑只由 Android 原生键盘设置页提供，React 页不承载该面板。
        "touch_spelling_editor",
        "touch_spelling_editor_above_keyboard",
        # 「仅联想一次」只在 Android 原生表达页提供，其他平台沿用原规则，React 设置页不显示。
        "next_word_prediction_once",
        # 键盘浅色与深色皮肤只在 Android 原生皮肤页编辑，React 设置页不承载 Android 键盘。
        "android_keyboard_skin_light",
        "android_keyboard_skin_dark",
        # 组字时保留 Shift 只由 Android 与 iOS 的原生键盘设置页提供，其他宿主没有触屏全拼 26 键，React 设置页不显示。
        "touch_quanpin_shift",
        # 全拼九键精确拼写只在 Android 与 iOS 的原生键盘设置页提供。
        "touch_pinyin_alternate_hints",
        "touch_nine_key_precise",
        # 浮动键盘外观只在 Android 原生键盘设置页提供。
        "android_floating_keyboard",
        "touch_space_double_tap_period",  # iOS 与鸿蒙原生触屏键盘设置。
        # 18 键反向滑动选项只由 Android 原生键盘设置页提供。
        "touch_eighteen_key_swipe_options",
        # 全拼九键上滑输入数字只在 Android 原生键盘设置中提供。
        "android_nine_key_flick_up_digit",
        # 词库 WebDAV 同步（#9880）的核心先合入，各平台的设置界面随之后的平台 PR 接入。
        "dictionary_sync_webdav",
        # 五笔自造词落库位置（#11863）：共享 Rust 与 host-api 先行，AGENTS.md 禁止向 React 新增设置；控件在 Windows、iOS 的原生设置页，以及 macOS 输入菜单「更多设置…」打开的原生设置窗口（shared/settings-ui）的「输入」组里，冻结的 AppKit 回退窗口不加，其余宿主随各自原生设置页接入。
        "wubi_phrase_placement",
        # 崩溃上报授权代次是共享基础的本机内部状态；平台设置入口留给后续各宿主 PR，不在共享 React 页提前暴露。
        "usage_reporting_consent",
        # 候选字重（#10748）：packages/ui 迁移期只修缺陷，控件只在 Windows 原生设置页；macOS 随原生设置迁移再加，期间经 MCP 或偏好文档设置。
        "candidate_font_weight",
        # 粤拼输出简体（#10435）只由 iOS、Android、HarmonyOS 键盘在粤拼方案下的简繁按钮切换，桌面没有对应入口，React 设置页不显示。
        "cantonese_simplified_output",
        # 完整粤拼读音（#12340）由 Linux IBus 和 Fcitx5 原生输入菜单控制。
        "cantonese_reading",
        # 注音输出简体（#11128）只由 HarmonyOS 键盘在注音方案下的简繁按钮切换，React 设置页不显示。
        "zhuyin_simplified_output",
        # 14/18 键字母键宽度（#11051）先只在 Android 原生「按键布局」页提供；packages/ui 只修缺陷、不加新设置，iOS 与鸿蒙随各自的原生设置页接入。
        "touch_fourteen_key_letter_widths",
        # WebDAV 设置同步连接属于本机凭据配置；原生设置页尚未在六端开放，packages/ui 迁移期不新增设置入口。
        "settings_sync_webdav",
        # 后台下载更新包（#11681）：共享 Rust 与宿主行为先行；packages/ui 迁移期不加新设置，冻结的 AppKit 回退窗口也不加。macOS 的开关在输入菜单「更多设置…」打开的原生设置窗口（shared/settings-ui）的「更新」组里，Windows 的在原生设置「关于」页的「版本与更新」组里（#12562）。
        "update_auto_download",
        # 按键保留英文（#11890）：规则在 client-core 与 View，六个宿主都读；控件在 Windows、iOS、Android 的原生标点设置，以及 macOS 输入菜单「更多设置…」打开的原生设置窗口（shared/settings-ui）里。packages/ui 迁移期只修缺陷、不加新设置，冻结的 AppKit 回退窗口也不加控件，Linux、HarmonyOS 的入口随各自原生设置迁移接入，期间经偏好文档设置。
        "preserve_english_punctuation",
        # 引号、括号包裹选中文字只由 iOS 键盘读取（选区要宿主自己读、自己写回去，引擎不参与）；两个开关在 iOS 原生「表达 › 标点」组里，其他宿主保留共享字段但不使用。packages/ui 迁移期只修缺陷、不加新设置。
        "quote_wrap_selection",
        "bracket_wrap_selection",

    },
    "TouchKeyboardSkinDesign": {
        # 原生键盘底板只在 iOS 自定义皮肤背景页提供。其他宿主继续使用设计中的颜色和图片。
        "iosNativeBackground",
        # 自定义皮肤的间距只由 iOS 原生「布局」页编辑，其他宿主仍使用各自的布局偏好。
        "iosLayout",
    },
    "QuanpinPreferences": {
        # #12346 的独立纠错字段已由共享运行时读取，控件随各平台原生设置接入，冻结的 React 页不新增入口。
        "autocorrect_missing",
        "autocorrect_extra",
    },
    "NavigationPreferences": {
        # Windows 原生「输入 › 选词与翻页」提供 Tab 移动候选（#12089），共享 React 页保留原来的设置入口。
        "tab_moves_candidate",
    },
    "KeybindingPreferences": {
        # 左右 Shift 选词由 Windows 和 macOS 原生设置与输入宿主提供。
        "shift_tap_select_candidates",
        # 单按 Shift 进入大写英文（#11846）只由 macOS 宿主读取；控件在 macOS 输入菜单「更多设置…」打开的原生设置窗口（shared/settings-ui 的「按键」组）里。packages/ui 迁移期只修缺陷、不加新设置，冻结的 AppKit 回退窗口也不加控件。
        "shift_tap_uppercase_english",
        # 长按左 Option 打开水杉表情面板（#11859）同样只由 macOS 宿主读取，控件在同一个原生设置窗口的「按键」组里。
        "symbol_panel_left_option_hold",
        # 选中文字造词（#11949）由 Windows、macOS、Linux 的输入宿主读取；录键控件在 Windows 原生设置的「快捷键」页和 macOS 输入菜单「更多设置…」打开的原生设置窗口（shared/settings-ui 的「按键」组）。packages/ui 迁移期只修缺陷、不加新设置，冻结的 AppKit 回退窗口也不加，Linux 随原生设置迁移接入，期间经偏好文档设置。
        "add_selected_word",
        # 打开云剪贴板的快捷键（#11677）：录键在 Windows 原生设置「剪贴板」页和 macOS 原生设置窗口（shared/settings-ui）的「按键」组里；packages/ui 迁移期只修缺陷、不加新设置，Linux 的录键随 Linux 原生设置迁移接入，期间经偏好文档设置。
        "open_cloud_clipboard",
        "open_local_clipboard",
    },
    "LocalModePreferences": {
        # 组字后按 / 转超级简拼（#10860）只在 Windows 与 iOS 的原生设置页提供开关；packages/ui 只修缺陷、不加新设置，macOS、Linux、HarmonyOS 按默认开，等原生设置迁移时补上。
        "super_jianpin_slash",
    },
    "TouchToolbarPreferences": {
        # 撤销与重做仅在 Android 原生工具栏设置页提供入口，其他宿主保留共享字段，React 设置页不显示。
        "undo",
        "redo",
    },
    "SentenceAssociationPreferences": {
        # 增强模型的逐键评分偏好只通过配置文件或 msime-mcp 设置。
        "prefer_stable_candidates",
        # octagram 搭配调参系数：与 Windows `[association]` 同名七键一致，两边都不进设置页，只在 preferences.json 里手调。
        "sentence_collocation_weight",
        "sentence_collocation_max_length",
        "sentence_collocation_min_length",
        "sentence_collocation_penalty",
        "sentence_collocation_non_penalty",
        "sentence_collocation_weak_penalty",
        "sentence_collocation_rear_penalty",
    },
    "GameCompatibilityPreferences": {
        # Windows 游戏候选兜底点挪到客户区上部的开关，给聊天行在画面上沿的游戏（DNF）用；按设计没有设置界面入口（WinUI、React 页和 MCP 白名单都不含它），只能手改 preferences.json，见 .agents/notes/implemented/feature/2026-10-08-windows-game-candidate-overlay.md。
        "overlay_anchor_top",
    },
    "HelpcodePreferences": {
        # 14/18 键辅助码（上滑分词键放下分隔符）只有 Android 键盘有入口，开关只在 Android 原生「输入 › 辅助码」里；桌面没有字母网格，React 设置页不显示。见 .agents/notes/implemented/feature/2026-11-04-grid-helpcode.md。
        "grid",
        # 全拼反引号后按部件拼音筛选（#11804）的开关在 iOS 原生「辅助码」页，以及 macOS 输入菜单「更多设置…」打开的原生设置窗口（shared/settings-ui）的「输入」组；packages/ui 迁移期只修缺陷、不加新设置，冻结的 AppKit 回退窗口也不加控件。
        "component_filter_backtick",
        # 辅助码命中时原首选后移（默认关）的开关在 WinUI、Win7、Android、iOS 的原生辅助码设置里；packages/ui 迁移期只修缺陷、不加新设置，macOS、Linux、HarmonyOS 暂时只能改偏好文件。见 .agents/notes/implemented/feature/2026-12-02-helpcode-demote-first-toggle.md。
        "demote_first",
    },
}


MEMBER = re.compile(r"\s*(\w+)\??\s*:")
TS_OBJECT_DECLARATION = re.compile(r"export type (\w+) = ((?:\w+\s*&\s*)*)\{")


def strip_comments(source: str) -> str:
    return re.sub(r"/\*.*?\*/|//[^\n]*", "", source, flags=re.S)


def ts_members(body: str) -> dict[str, str]:
    """An object type body's own members -> their type text, skipping nested objects' members."""
    members: dict[str, str] = {}
    body = strip_comments(body)
    index, depth = 0, 0
    while index < len(body):
        char = body[index]
        if char in "{([<":
            depth += 1
        elif char in "})]>":
            depth -= 1
        elif depth == 0:
            # A member starts at the beginning of the body or after a `;` or a newline.
            match = MEMBER.match(body, index) if index == 0 or body[index - 1] in ";\n" else None
            if match:
                start, level = match.end(), 0
                end = start
                while end < len(body):
                    c = body[end]
                    if c in "{([<":
                        level += 1
                    elif c in "})]>":
                        if level == 0:
                            break
                        level -= 1
                    elif level == 0 and c == ";":
                        break
                    elif level == 0 and c == "\n" and re.match(r"\s*(?:\w+\??\s*:|$)", body[end + 1 :]):
                        break
                    end += 1
                members[match.group(1)] = body[start:end].strip()
                index = end
                continue
        index += 1
    return members


def ts_union_members(source: str) -> dict[str, list[str]]:
    """`export type Name = "a" | "b";` -> its string-literal members."""
    out: dict[str, list[str]] = {}
    for name, body in re.findall(r"export type (\w+) =([^;{]*);", source):
        literals = re.findall(r'"([^"]+)"', body)
        if literals:
            out[name] = literals
    return out


def ts_record_bodies(source: str) -> dict[str, str]:
    """`export type Name = Record<Union, V>` -> an object body over that union.

    The mapped spelling has no braces to match, so it has to be written out as the
    object it stands for: each string member of the union becomes a key. Without
    this, a field the page declares that way (`local_modes?: LocalModePreferences`
    is one) reads as a type this check cannot see, and a reachable struct goes
    uncompared.
    """
    unions = ts_union_members(source)
    out: dict[str, str] = {}
    for match in re.finditer(r"export type (\w+) = Record<\s*(\w+)\s*,\s*([^>;]+?)\s*>", source):
        members = unions.get(match.group(2))
        if members:
            value = match.group(3)
            out[match.group(1)] = "\n".join(f"  {member}: {value};" for member in members)
    return out


def ts_object_bodies(source: str) -> dict[str, str]:
    """读取对象声明自身的成员；命名交叉部分在模块类型收集完毕后展开。"""
    out: dict[str, str] = {}
    for match in TS_OBJECT_DECLARATION.finditer(source):
        start = match.end() - 1
        depth = 0
        for index in range(start, len(source)):
            if source[index] == "{":
                depth += 1
            elif source[index] == "}":
                depth -= 1
                if depth == 0:
                    out[match.group(1)] = source[start + 1 : index]
                    break
    out.update(ts_record_bodies(source))
    return out


def ts_types(source: str) -> dict[str, set[str]]:
    """Type name -> its own top-level keys.

    Brace matching rather than a line-anchored pattern: these declarations come
    both as one line and as many, and a regex that assumes the multi-line shape
    runs past the closing brace and collects whatever follows. The bodies come from
    `ts_object_bodies`, so the mapped spelling is read here too.
    """
    out: dict[str, set[str]] = {}
    for name, body in ts_object_bodies(source).items():
        # Only this type's own keys; a nested inline object is reached through
        # whichever named type owns it, not counted twice here.
        keys: set[str] = set()
        depth = 0
        for piece in re.split(r"([{}])", body):
            if piece == "{":
                depth += 1
                continue
            if piece == "}":
                depth -= 1
                continue
            if depth == 0:
                keys.update(re.findall(r"(?:^|[;\n])\s*(\w+)\??:", piece))
        out[name] = keys
    return out


def rust_structs(source: str) -> dict[str, set[str]]:
    out: dict[str, set[str]] = {}
    pattern = r"((?:#\[[^\n]*\]\s*\n)*)pub struct (\w+)\s*\{(.*?)\n\}\n"
    for attributes, name, body in re.findall(pattern, source, re.S):
        rename_all = 'rename_all = "camelCase"' in attributes
        fields: set[str] = set()
        field_pattern = r"((?:#\[[^\n]*\]\s*\n)*)\s*pub (\w+):"
        for field_attributes, field in re.findall(field_pattern, body):
            explicit = re.search(r'rename\s*=\s*"([^"]+)"', field_attributes)
            if explicit:
                fields.add(explicit.group(1))
            elif rename_all:
                fields.add(camel(field))
            else:
                fields.add(field)
        out[name] = fields
    return out


def camel(name: str) -> str:
    head, *rest = name.split("_")
    return head + "".join(part[:1].upper() + part[1:] for part in rest)


def rust_field_types(source: str) -> dict[str, dict[str, str]]:
    """Struct -> {serialized field name -> declared type}, with struct-level camelCase renaming applied."""
    out: dict[str, dict[str, str]] = {}
    pattern = r"((?:#\[[^\n]*\]\s*\n)*)pub struct (\w+)\s*\{(.*?)\n\}\n"
    for attributes, name, body in re.findall(pattern, source, re.S):
        rename = camel if 'rename_all = "camelCase"' in attributes else (lambda field: field)
        out[name] = {
            rename(field): kind.strip()
            for field, kind in re.findall(r"^\s*pub (\w+):\s*([^\n]+?),?\s*$", body, re.M)
        }
    return out


def reachable_pairs(
    rust: dict[str, dict[str, str]], ts: dict[str, str]
) -> tuple[list[tuple[str, str, str]], list[str]]:
    """Walk `Preferences` field by field. Returns (Rust struct, page type label, page body) pairs for every struct reached, and the reachable structs the page has no object type for."""
    pairs: list[tuple[str, str, str]] = []
    missing: list[str] = []
    seen: set[tuple[str, str]] = set()
    queue = [("Preferences", "Preferences", ts["Preferences"])]
    while queue:
        struct, label, body = queue.pop(0)
        if (struct, label) in seen:
            continue
        seen.add((struct, label))
        pairs.append((struct, label, body))
        members = ts_members(body)
        for field, kind in sorted(rust[struct].items()):
            nested = [word for word in re.findall(r"\w+", kind) if word in rust]
            if not nested or field not in members:
                # A missing member is reported by the key comparison itself.
                continue
            page_kind = members[field]
            where = f"{struct}.{field}"
            if page_kind.startswith("{"):
                queue.append((nested[-1], f"{label}.{field} (inline)", page_kind[1:-1]))
                continue
            named = [word for word in re.findall(r"\w+", page_kind) if word in ts]
            if named:
                queue.append((nested[-1], named[0], ts[named[0]]))
            else:
                missing.append(
                    f"{where} holds {nested[-1]}, but the page declares it as `{page_kind}`, "
                    "which is neither an inline object nor a type this check can read"
                )
    return pairs, missing


def page_object_bodies() -> dict[str, str]:
    """收集入口及其他模块中唯一命名的对象，递归展开命名交叉类型。"""
    source = UI.read_text(encoding="utf-8")
    bodies = ts_object_bodies(source)
    bases = {match[1]: re.findall(r"\w+", match[2]) for match in TS_OBJECT_DECLARATION.finditer(source)}
    elsewhere: dict[str, list[tuple[str, list[str]]]] = {}
    for path in sorted(UI.parent.rglob("*")):
        if path == UI or path.suffix not in {".ts", ".tsx"} or not path.is_file():
            continue
        source = path.read_text(encoding="utf-8")
        inherited = {match[1]: re.findall(r"\w+", match[2]) for match in TS_OBJECT_DECLARATION.finditer(source)}
        for name, body in ts_object_bodies(source).items():
            elsewhere.setdefault(name, []).append((body, inherited.get(name, [])))
    for name, found in elsewhere.items():
        if name not in bodies and len(found) == 1:
            bodies[name], bases[name] = found[0]

    resolved: dict[str, str] = {}

    def expand(name: str, visiting: set[str]) -> str:
        if name in resolved:
            return resolved[name]
        if name in visiting or name not in bodies:
            raise ValueError(f"Cannot resolve intersection object type: {name}")
        inherited = [expand(base, visiting | {name}) for base in bases.get(name, [])]
        resolved[name] = ";\n".join([*inherited, bodies[name]])
        return resolved[name]

    # 只展开偏好可达的组合；无关 UI 组件可能继承这里不解析的接口。
    pending = ["Preferences"] if "Preferences" in bodies else []
    visited: set[str] = set()
    while pending:
        name = pending.pop()
        if name in visited:
            continue
        visited.add(name)
        body = expand(name, set())
        for kind in ts_members(body).values():
            pending.extend(word for word in re.findall(r"\w+", kind) if word in bodies)
    return {name: body for name, body in bodies.items() if not bases.get(name)} | resolved


def main() -> int:
    try:
        page_bodies = page_object_bodies()
    except ValueError as error:
        print(str(error), file=sys.stderr)
        return 1
    # Preferences imports several object types from sibling files under
    # packages/ui/src. Build the same type index used for reachable pairs so
    # those imported declarations are available for the top-level comparison.
    ts = {name: set(ts_members(body)) for name, body in page_bodies.items()}
    rust_source = RUST.read_text(encoding="utf-8")
    rust = rust_structs(rust_source)
    if "Preferences" not in ts or "Preferences" not in rust:
        print("Preferences type not found; the parser needs updating", file=sys.stderr)
        return 1

    failures = []
    checked = 0

    def compare(name: str, label: str, page: set[str], fields: set[str]) -> None:
        unmapped = sorted(page - fields)
        if unmapped:
            failures.append(
                f"{label}: the settings page can write {unmapped}, which "
                f"client_core::preferences::{name} has no field for. "
                "The key is kept in the document as unknown and never takes effect."
            )
        unreachable = sorted(fields - page - RUST_ONLY.get(name, set()))
        if unreachable:
            failures.append(
                f"{label}: {unreachable} exist in client_core::preferences::{name} with no "
                "control on the settings page. Add one, or record the reason in RUST_ONLY."
            )

    compared: set[tuple[str, str]] = set()
    for name in sorted(set(ts) & set(rust)):
        checked += 1
        compared.add((name, name))
        compare(name, name, ts[name], rust[name])

    # Structs reached through a Preferences field, paired with what the page declares for that field. Same-named pairs were compared above.
    typed = rust_field_types(rust_source)
    pairs, missing = reachable_pairs(typed, page_bodies)
    for name, label, body in pairs:
        if (name, label) in compared:
            continue
        compared.add((name, label))
        checked += 1
        compare(name, label if label == name else f"{name} (page: {label})", set(ts_members(body)), set(typed[name]))
    failures.extend(missing)

    for failure in failures:
        print(f"FAIL {failure}", file=sys.stderr)
    if failures:
        return 1
    print(f"Preferences field parity: {checked} shared types agree")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
