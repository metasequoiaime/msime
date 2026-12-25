#include "../../settings/InputSettingsModel.h"
#include <cstdio>
#include <set>
#include <string>

using namespace msime::settings::input;
namespace {
int failures = 0;
void check(bool condition, const char *what) {
  if (!condition) {
    std::fprintf(stderr, "FAIL: %s\n", what);
    ++failures;
  }
}

LocalMode const &mode(std::wstring_view id) {
  for (auto const &entry : local_modes)
    if (entry.id == id)
      return entry;
  std::fprintf(stderr, "FAIL: missing local mode\n");
  ++failures;
  return local_modes.front();
}
} // namespace

int main() {
  // 共享页 inputTabs、shortcutTabs、expressionTabs 的顺序和文字。
  check(tabs[0].id == L"scheme" && tabs[0].title == L"输入方案" && tabs[1].id == L"mode" &&
            tabs[1].title == L"中英模式" && tabs[2].id == L"selection" &&
            tabs[2].title == L"选词与翻页" && tabs[3].id == L"candidates" &&
            tabs[3].title == L"候选与联想" && tabs[4].id == L"output" &&
            tabs[4].title == L"输出设置" && tabs[5].id == L"advanced" &&
            tabs[5].title == L"高级选项",
        "the six input tabs of the shared page");
  check(shortcut_tabs[0].title == L"按键设置" && shortcut_tabs[1].title == L"按键速查",
        "the two shortcut tabs");
  check(expression_tabs[0].title == L"标点设置" && expression_tabs[1].title == L"候选释义" &&
            expression_tabs[2].title == L"翻译服务",
        "the three punctuation and translation tabs");

  // 五笔选词键：各是一个英文标点，并且不同。
  // 五笔码表版本：下拉框的顺序和名字与共享页 wubiProfileOptions 相同；不认识的存储值按 86。
  check(wubi_profiles.size() == 3 && wubi_profiles[0].id == L"wubi86" &&
            wubi_profiles[0].title == L"86 五笔" && wubi_profiles[1].id == L"wubi98" &&
            wubi_profiles[1].title == L"98 五笔" && wubi_profiles[2].id == L"wubixsj" &&
            wubi_profiles[2].title == L"新世纪五笔",
        "the three wubi profiles in the shared order and words");
  check(wubi_profile_index(L"wubi86") == 0 && wubi_profile_index(L"wubi98") == 1 &&
            wubi_profile_index(L"wubixsj") == 2,
        "each stored profile selects its own entry");
  check(wubi_profile_index(L"wubi06") == 0 && wubi_profile_index(L"") == 0,
        "an unknown stored profile reads as 86");
  // 文档里已有、Windows 上不能选的双拼方案要有名字可显示；可选的方案不重复列出，不认识的值不编名字。
  const auto shown = [](std::wstring_view id) {
    const auto *profile = display_only_shuangpin_profile(id);
    return profile && profile->id == id ? profile->title : std::wstring_view{};
  };
  check(shown(L"sogou") == L"搜狗双拼" && shown(L"jiajia") == L"加加双拼" &&
            shown(L"ziguang") == L"紫光双拼" && shown(L"guobiao") == L"国标双拼" &&
            shown(L"custom") == L"自定义双拼",
        "a synced shuangpin profile Windows cannot pick still has a title");
  for (const auto *id : {L"xiaohe", L"ziranma", L"shoudao", L"microsoft", L"smart_abc", L"unknown", L""})
    check(!display_only_shuangpin_profile(id), "a selectable or unknown profile adds no extra entry");
  // 五笔自造词位置：顺序、取值和文字与共享偏好的 WubiPhrasePlacement 相同；缺省和不认识的取值都按「同码词后」（bottom，等于现状），并且只出现在五笔且学习开启时。
  check(wubi_phrase_placements.size() == 2 && wubi_phrase_placements[0].id == L"bottom" &&
            wubi_phrase_placements[0].label == L"同码词后" &&
            wubi_phrase_placements[1].id == L"top" && wubi_phrase_placements[1].label == L"同码词前",
        "the two wubi phrase placements in the shared order and words");
  check(wubi_phrase_placement_id(L"bottom") == L"bottom" && wubi_phrase_placement_id(L"top") == L"top",
        "stored phrase placements keep their value");
  check(wubi_phrase_placement_id(L"") == L"bottom" && wubi_phrase_placement_id(L"middle") == L"bottom",
        "a missing or unknown phrase placement reads as bottom");
  check(wubi_phrase_placement_index(L"top") == 1 && wubi_phrase_placement_index(L"bottom") == 0 &&
            wubi_phrase_placement_index(L"unknown") == 0,
        "the phrase placement index follows the shared order and falls back to bottom");
  check(wubi_phrase_placement_offered(true, true), "the phrase placement is offered for Wubi with learning on");
  check(!wubi_phrase_placement_offered(false, true) && !wubi_phrase_placement_offered(true, false) &&
            !wubi_phrase_placement_offered(false, false),
        "the phrase placement is hidden outside Wubi or with learning off");
  check(valid_wubi_candidate_keys(L";", L"'"), "the default pair is valid");
  check(valid_wubi_candidate_keys(L"'", L";"), "a swapped pair is valid");
  check(valid_wubi_candidate_keys(L"[", L"~"), "brackets and tilde are punctuation");
  check(!valid_wubi_candidate_keys(L";", L";"), "the same key twice is invalid");
  check(!valid_wubi_candidate_keys(L"", L"'"), "an empty key is invalid");
  check(!valid_wubi_candidate_keys(L"a", L"'"), "a letter is invalid");
  check(!valid_wubi_candidate_keys(L"1", L"'"), "a digit is invalid");
  check(!valid_wubi_candidate_keys(L" ", L"'"), "a space is invalid");
  check(!valid_wubi_candidate_keys(L"；", L"'"), "a full-width punctuation mark is invalid");
  check(!valid_wubi_candidate_keys(L";;", L"'"), "two characters are invalid");
  check(wubi_candidate_keys_description(true) ==
            L"使用两个不同的英文标点；请选择未用于翻页或以词定字的键。",
        "the description of a valid pair");
  check(wubi_candidate_keys_description(false) == L"请输入两个不同的单个英文标点。",
        "the description of an invalid pair");

  // 中文输出的说明随选项、繁体变体和方案变。
  check(chinese_output_description(false, L"quanpin") == L"按简体中文提交", "simplified");
  check(chinese_output_description(true, L"quanpin") ==
            L"将提交的简体中文转换为繁体中文（OpenCC 标准繁体）",
        "traditional");
  check(chinese_output_description(true, L"quanpin", L"s2tw") ==
            L"将提交的简体中文转换为台湾正体字形（OpenCC s2tw）",
        "traditional s2tw");
  check(chinese_output_description(true, L"quanpin", L"s2twp") ==
            L"转换为台湾正体字形，并换用台湾惯用词（OpenCC s2twp）",
        "traditional s2twp");
  check(chinese_output_description(true, L"quanpin", L"unknown") ==
            L"将提交的简体中文转换为繁体中文（OpenCC 标准繁体）",
        "traditional unknown falls back to s2t");
  check(chinese_output_description(true, L"cantonese") ==
            L"将提交的简体中文转换为繁体中文（OpenCC 标准繁体）。粤拼词库原字为繁体",
        "Cantonese keeps dictionary traditional output");
  check(chinese_output_description(false, L"zhuyin") ==
            L"按简体中文提交。注音直接输出繁体，此选项不影响它",
        "Zhuyin is not converted");
  check(chinese_output_description(false, L"stroke") ==
            L"按简体中文提交。笔画按所选的字原样输出，此选项不影响它",
        "stroke is not converted");

  // 逐个模式：顺序、标题和默认值与共享页相同，ID 不重复。
  check(local_modes.front().id == L"quick_phrase" && local_modes.back().id == L"mention_places",
        "local modes start with K and end with places");
  std::set<std::wstring_view> ids;
  for (auto const &entry : local_modes)
    ids.insert(entry.id);
  check(ids.size() == local_modes.size(), "local mode ids are unique");
  check(mode(L"quick_phrase").title == L"快捷短语(K 模式)" && mode(L"quick_phrase").default_on,
        "K mode");
  check(!mode(L"chaizi").default_on && !mode(L"expression").default_on &&
            !mode(L"command").default_on && !mode(L"mention").default_on &&
            !mode(L"mention_places").default_on,
        "C, V, / and @ default to off on the desktop");
  check(mode(L"mention_places").title == L"@ 地名", "the places row");

  // 总开关关着时 Shift+字母进入的各行变灰，/ 和 @ 不受影响；地名跟着 @ 模式。
  check(local_mode_disabled(mode(L"emoji"), false, true, true), "E mode greys without Shift+letter");
  check(local_mode_disabled(mode(L"expression"), false, true, true), "V mode greys without Shift+letter");
  check(!local_mode_disabled(mode(L"emoji"), true, false, true), "E mode is available with Shift+letter");
  check(!local_mode_disabled(mode(L"command"), false, false, true), "/ mode ignores Shift+letter");
  check(!local_mode_disabled(mode(L"mention"), false, false, true), "@ mode ignores Shift+letter");
  check(local_mode_disabled(mode(L"mention_places"), true, false, true), "places grey without @");
  check(!local_mode_disabled(mode(L"mention_places"), false, true, true), "places follow @ only");
  // 「组字后按 / 转超级简拼」只跟着超级简拼，不受 Shift+字母总开关管。
  check(mode(L"super_jianpin_slash").default_on && !mode(L"super_jianpin_slash").shift_letter,
        "the slash row is on by default and not a Shift+letter entry");
  check(local_mode_disabled(mode(L"super_jianpin_slash"), true, false, false),
        "the slash row greys without super jianpin");
  check(!local_mode_disabled(mode(L"super_jianpin_slash"), false, false, true),
        "the slash row ignores Shift+letter");
  check(local_mode_has_dependents(mode(L"super_jianpin")) && local_mode_has_dependents(mode(L"mention")) &&
            !local_mode_has_dependents(mode(L"emoji")),
        "rows with dependents repaint");

  // 没有翻译服务时指令模式补一句。
  check(local_mode_description(mode(L"command"), true) == mode(L"command").description,
        "the command row with a translation service");
  check(local_mode_description(mode(L"command"), false) ==
            std::wstring(mode(L"command").description) + L"。" +
                std::wstring(command_translation_notice),
        "the command row without a translation service");
  check(local_mode_description(mode(L"emoji"), false) == mode(L"emoji").description,
        "other rows do not get the notice");

  // 模糊音：四组十一条，组按顺序连续排列。
  check(fuzzy_rules.front().group == L"平翘舌" && fuzzy_rules.back().group == L"其他韵母",
        "fuzzy groups run from 平翘舌 to 其他韵母");
  std::set<std::wstring_view> groups;
  std::wstring_view last;
  for (auto const &rule : fuzzy_rules) {
    if (rule.group != last) {
      check(groups.insert(rule.group).second, "a fuzzy group appears in one run");
      last = rule.group;
    }
  }
  check(groups.size() == 4, "four fuzzy groups");

  // 按键速查：Tab 和 PageUp / PageDown 总算开着，其余看偏好。
  check(paging_keys_on(paging_keys[3], false, false) && paging_keys_on(paging_keys[4], false, false),
        "Tab and PageUp / PageDown are always on");
  check(!paging_keys_on(paging_keys[3], true, true) && paging_keys_on(paging_keys[4], false, true),
        "Tab can move the highlight while Page Up and Page Down keep paging");
  check(!paging_keys_on(paging_keys[2], false, false) && paging_keys_on(paging_keys[2], true, false),
        "brackets follow the preference");

  // 「双拼预编辑」三档：顺序和文字与共享页相同，两个布尔的换算与 preedit-preferences.ts 相同（#10717）。
  check(shuangpin_preedit_options[0].value == L"raw" && shuangpin_preedit_options[0].label == L"原始按键" &&
            shuangpin_preedit_options[1].value == L"separated" &&
            shuangpin_preedit_options[1].label == L"双拼分隔" &&
            shuangpin_preedit_options[2].value == L"pinyin" &&
            shuangpin_preedit_options[2].label == L"拼音分词",
        "shuangpin preedit options");
  for (size_t index = 0; index < shuangpin_preedit_options.size(); ++index)
    check(static_cast<size_t>(shuangpin_preedit_options[index].style) == index,
          "shuangpin preedit option index is its style");
  check(shuangpin_preedit(true, false) == ShuangpinPreedit::raw &&
            shuangpin_preedit(true, true) == ShuangpinPreedit::separated &&
            shuangpin_preedit(false, true) == ShuangpinPreedit::pinyin &&
            shuangpin_preedit(false, false) == ShuangpinPreedit::pinyin,
        "shuangpin preedit reads separated only on raw keys");
  check(shuangpin_preedit_uses_raw(ShuangpinPreedit::separated) &&
            shuangpin_preedit_separated(ShuangpinPreedit::separated) &&
            shuangpin_preedit_uses_raw(ShuangpinPreedit::raw) &&
            !shuangpin_preedit_separated(ShuangpinPreedit::raw) &&
            !shuangpin_preedit_uses_raw(ShuangpinPreedit::pinyin) &&
            !shuangpin_preedit_separated(ShuangpinPreedit::pinyin),
        "shuangpin preedit writes both keys");

  if (failures)
    return 1;
  std::puts("input settings model: tabs, Wubi keys and placements, Chinese output, local modes, fuzzy groups, paging keys and shuangpin preedit");
  return 0;
}
