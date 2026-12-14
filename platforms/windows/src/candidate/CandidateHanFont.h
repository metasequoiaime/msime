#pragma once

#include "../input/CandidateTextPolicy.h"
#include <optional>
#include <string_view>
#include <vector>

namespace msime::windows {
namespace candidate_han_font_detail {
template <typename CodeUnit>
char32_t next_scalar(std::basic_string_view<CodeUnit> text, size_t &offset) {
  auto scalar = static_cast<char32_t>(text[offset++]);
  if (scalar >= 0xD800 && scalar <= 0xDBFF && offset < text.size()) {
    const auto trailing = static_cast<char32_t>(text[offset]);
    if (trailing >= 0xDC00 && trailing <= 0xDFFF) {
      scalar = 0x10000 + ((scalar - 0xD800) << 10) + (trailing - 0xDC00);
      ++offset;
    }
  }
  return scalar;
}
}

template <typename CodeUnit>
bool candidate_text_has_han(std::basic_string_view<CodeUnit> text) {
  for (size_t offset = 0; offset < text.size();)
    if (is_han_code_point(candidate_han_font_detail::next_scalar(text, offset))) return true;
  return false;
}

// DirectWrite 的字体范围以 UTF-16 码元计。扩展汉字和它的异体字选择符用同一字体。
template <typename CodeUnit, typename Apply>
void for_each_candidate_han_run(std::basic_string_view<CodeUnit> text, Apply apply) {
  const auto no_run = text.npos;
  size_t start = no_run;
  for (size_t offset = 0; offset < text.size();) {
    const auto position = offset;
    const auto scalar = candidate_han_font_detail::next_scalar(text, offset);
    const bool variation = (scalar >= 0xFE00 && scalar <= 0xFE0F) ||
                           (scalar >= 0xE0100 && scalar <= 0xE01EF);
    if (is_han_code_point(scalar)) {
      if (start == no_run) start = position;
    } else if (start != no_run && !variation) {
      apply(start, position - start);
      start = no_run;
    }
  }
  if (start != no_run) apply(start, text.size() - start);
}

// 按主字体→回退列表的顺序解析已安装的汉字字体；未设置主字体时保持空，沿用现有字体链。
template <typename String, typename IsInstalled>
String resolve_candidate_han_font(const std::optional<String> &han_family,
                                  const std::vector<String> &fallback,
                                  IsInstalled is_installed) {
  if (!han_family) return {};
  if (is_installed(*han_family)) return *han_family;
  for (const auto &name : fallback)
    if (is_installed(name)) return name;
  return {};
}
}
