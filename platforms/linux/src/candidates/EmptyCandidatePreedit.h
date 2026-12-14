#pragma once

#include "CandidatePalette.h"
#include "../core/InputSchemeTraits.h"
#include "../core/JsonInteger.h"

namespace msime::linux_host {

// 全拼尚未匹配到词时只画拼写。保留空候选表，不造可点击的占位项，也不显示页码。
inline std::string empty_candidate_preedit(const nlohmann::json &view,
                                           const nlohmann::json &preferences) {
  if (strict_json_value(view, "scheme", -1) != scheme::Quanpin ||
      view.value("dedicated_english", false) ||
      view.value("local_mode", std::string("none")) != "none" ||
      preferences.value("candidate_preedit_style", std::string("pinyin")) != "pinyin")
    return {};
  const auto editing = view.value("editing_text", std::string{});
  if (editing.empty()) return {};
  const auto preedit = view.value("preedit", std::string{});
  const auto position = view.find("preedit_caret");
  return candidate_preedit_with_caret(
      preedit.empty() ? editing : preedit, editing,
      strict_json_value(view, "caret_position", editing.size()),
      position == view.end() ? std::nullopt : strict_json_integer_optional<std::size_t>(*position));
}

}
