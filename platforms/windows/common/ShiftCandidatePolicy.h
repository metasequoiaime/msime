#pragma once

#include <cstddef>
#include <cstdint>
#include <optional>
#include "../../../shared/contracts/ipc_negotiation.h"

namespace msime::windows {

enum class ShiftTapAction { Ignore, ToggleLanguage, SelectCandidate };

// 没有足够候选时留在原组字。只有候选页为空，才沿用单按 Shift 的语言切换。
constexpr ShiftTapAction shift_tap_action(bool selection_enabled, bool language_toggle_enabled,
                                          std::size_t candidate_count, std::size_t slot) {
  if (selection_enabled && candidate_count != 0)
    return slot < candidate_count ? ShiftTapAction::SelectCandidate : ShiftTapAction::Ignore;
  return language_toggle_enabled ? ShiftTapAction::ToggleLanguage : ShiftTapAction::Ignore;
}

// 通用 VK_SHIFT 由物理扫描码区分左右，无法区分时只保留原语言切换。
constexpr std::optional<std::size_t> shift_candidate_slot(std::uint32_t key, std::uint32_t scan) {
  if (key == 0xa0 || (key == 0x10 && scan == 0x2a))
    return 1;
  if (key == 0xa1 || (key == 0x10 && scan == 0x36))
    return 2;
  return std::nullopt;
}

constexpr std::optional<std::size_t> shift_candidate_request_slot(std::uint32_t key) {
  if (key == FanyImeProtocol::ShiftSelectSecondCandidate)
    return 1;
  if (key == FanyImeProtocol::ShiftSelectThirdCandidate)
    return 2;
  return std::nullopt;
}

} // namespace msime::windows
