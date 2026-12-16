#pragma once

#include <glib.h>

#include <algorithm>
#include <limits>
#include <optional>
#include <string>
#include <string_view>
#include <utility>

namespace msime::linux_host {

struct StalePreeditSurrounding {
  std::string text;
  guint caret;

  bool matches(std::string_view incoming, guint cursor, guint anchor) const {
    return cursor == caret && anchor == caret && incoming == text;
  }
};

// Firefox 上屏后可能先报告仍含旧预编辑的文字，但光标已经走到实际上屏结果的末尾。
// 从上屏前的选区、实际显示过的预编辑和上屏结果推导这条回声。
inline std::optional<StalePreeditSurrounding> stale_preedit_surrounding(
    const std::string &surrounding, guint cursor, guint anchor,
    std::string_view preedit, std::string_view committed) {
  if (preedit.empty() || preedit == committed ||
      !g_utf8_validate(surrounding.c_str(), -1, nullptr))
    return std::nullopt;

  const auto start = std::min(cursor, anchor);
  const auto end = std::max(cursor, anchor);
  if (end > g_utf8_strlen(surrounding.c_str(), -1))
    return std::nullopt;

  const auto caret = static_cast<unsigned long long>(start) +
                     g_utf8_strlen(committed.data(), committed.size());
  if (caret > std::numeric_limits<guint>::max())
    return std::nullopt;

  const auto *const begin = surrounding.c_str();
  const auto *const first = g_utf8_offset_to_pointer(begin, start);
  const auto *const last = g_utf8_offset_to_pointer(first, end - start);
  auto projected = surrounding;
  projected.replace(first - begin, last - first, preedit);
  return StalePreeditSurrounding{std::move(projected), static_cast<guint>(caret)};
}

}  // namespace msime::linux_host
