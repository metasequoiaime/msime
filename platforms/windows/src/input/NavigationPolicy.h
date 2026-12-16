#pragma once
#include "ReplyCodec.h"
#include "PipeMetadata.h"
#include "msime_client.h"
#include <nlohmann/json.hpp>
#include <optional>

namespace msime::windows {
// Explicit snapshot supplied by the native dispatch owner. No implicit product
// defaults or preference persistence here. Only call after TSF context policy
// has excluded punctuation/word-to-character shortcuts.
struct NavigationBindings {
  bool minus_equal = false;
  bool comma_period = false;
  bool brackets = false;
  bool tab = false;
  bool page_up_down = false;
  bool arrows = false;
  bool mouse_wheel = false;
  // 组字时 ';' 和 '\'' 选第二、第三个候选（偏好 `second_third_candidate`）。和翻页键一样是候选列表上的键，所以随这份快照一起交给按键路由；规则见 SecondThirdCandidatePolicy.h。
  bool second_third_candidate = false;
  bool tab_moves_candidate = false;
};
struct NavigationAction {
  std::optional<uint32_t> command;
  NavigationReply reply;
};
// 共享偏好的 `second_third_candidate`：整个对象缺省（关闭时不写进文档）为关闭，缺字段时取 client-core 的默认值。键位名不认识时拒绝整份偏好，和以词定字一样，不会悄悄换成别的键。
inline bool preference_second_third_candidate(const nlohmann::json &preferences) {
  // 五笔专用规则必须保留少候选时的标点回退，不能再走通用二三候选的吞键路径。
  if (preferences.value("scheme", std::string{}) == "wubi" &&
      preferences.value("wubi_candidate_selection", nlohmann::json::object()).value("enabled", false))
    return false;
  if (!preferences.contains("second_third_candidate"))
    return false;
  const auto &value = preferences.at("second_third_candidate");
  if (value.value("keys", std::string("semicolon_quote")) != "semicolon_quote")
    throw std::invalid_argument("Invalid shared second and third candidate keys");
  return value.value("enabled", false);
}
// Decode once per publication; no file reads or JSON parsing on the key path.
inline NavigationBindings
preference_navigation(const nlohmann::json &preferences) {
  NavigationBindings bindings{true, true, false, true, true, true, false};
  if (preferences.contains("navigation")) {
    const auto &value = preferences.at("navigation");
    bindings = {value.at("minus_equal").get<bool>(),
                value.at("comma_period").get<bool>(),
                value.at("brackets").get<bool>(),
                value.at("tab").get<bool>(),
                value.at("page_up_down").get<bool>(),
                value.at("arrows").get<bool>(),
                value.value("mouse_wheel", false)};
    bindings.tab_moves_candidate = value.value("tab_moves_candidate", false);
  }
  // Windows 始终接收 Tab 和 PageUp/PageDown。Tab 的新选项只改变候选列表中的动作，不改变组字时是否接收按键。开发者预览使用显式快照（PreviewConfig.h）。
  bindings.tab = true;
  bindings.page_up_down = true;
  bindings.second_third_candidate = preference_second_third_candidate(preferences);
  return bindings;
}
inline bool tab_moves_candidate(const FanyImeNamedpipeData &packet,
                                const NavigationBindings &bindings) {
  return bindings.tab_moves_candidate &&
         packet.event_type == FanyImePipeEventType::KeyEvent &&
         packet.keycode == 0x09 &&
         (packet.modifiers_down & PipeMetadata::CandidateActive) != 0 &&
         (PipeMetadata::key_modifiers(packet.modifiers_down) & ~1u) == 0;
}
inline std::optional<NavigationAction>
navigation_action(const FanyImeNamedpipeData &packet,
                  const NavigationBindings &bindings, bool unicode,
                  int input_scheme = scheme::Quanpin) {
  const auto modifiers = PipeMetadata::key_modifiers(packet.modifiers_down);
  if (packet.event_type != FanyImePipeEventType::KeyEvent || (modifiers & ~1u))
    return std::nullopt;
  const auto key = packet.keycode;
  if ((key == 0xBD || key == 0xBB) &&
      (scheme::AlwaysInlinePreedit(input_scheme) ||
       (input_scheme == scheme::Japanese &&
        !(modifiers == 0 && scheme::JapaneseEqualKey(key, packet.wch)))))
    return std::nullopt;
  // Unicode '+' extends the code sequence, even with equal-key paging enabled.
  if (unicode && packet.wch == '+')
    return std::nullopt;
  bool previous;
  if ((bindings.minus_equal && (key == 0xBD || key == 0xBB)) ||
      (bindings.comma_period && (key == 0xBC || key == 0xBE)) ||
      (bindings.brackets && (key == 0xDB || key == 0xDD)) ||
      (bindings.page_up_down && (key == 0x21 || key == 0x22)))
    previous = key == 0xBD || key == 0xBC || key == 0xDB || key == 0x21;
  else if (tab_moves_candidate(packet, bindings) ||
           (bindings.arrows && (key == 0x26 || key == 0x28))) {
    previous = key == 0x09 ? (modifiers & 1u) != 0 : key == 0x26;
    return NavigationAction{previous ? MSIME_PREVIOUS_CANDIDATE
                                     : MSIME_NEXT_CANDIDATE,
                            previous ? NavigationReply::PreviousCandidate
                                     : NavigationReply::NextCandidate};
  } else if (bindings.tab && key == 0x09)
    previous = (modifiers & 1u) != 0;
  else {
    switch (key) {
    case 0xBD:
    case 0xBB:
    case 0xBC:
    case 0xBE:
    case 0xDB:
    case 0xDD:
    case 0x09:
    case 0x21:
    case 0x22:
    case 0x26:
    case 0x28:
      // TSF already consumed this navigation request. Disabled is a reply,
      // not permission to reinterpret the key as text or another command.
      return NavigationAction{std::nullopt, NavigationReply::Ignored};
    default:
      return std::nullopt;
    }
  }
  return NavigationAction{previous ? MSIME_PREVIOUS_PAGE : MSIME_NEXT_PAGE,
                          previous ? NavigationReply::PreviousPage
                                   : NavigationReply::NextPage};
}
} // namespace msime::windows
