#pragma once
#include "EngineCandidateIdentity.h"
#include "../common/SecondThirdCandidatePolicy.h"
#include "../../../shared/contracts/uiless_selection.h"
#include <optional>
#include <variant>

namespace msime::tsf {
using UiLessCandidateSelection = std::variant<EngineCandidateIdentity, FanyImeUiLessSelection::Request>;

struct UiLessCandidateSnapshot {
  std::optional<UiLessCandidateSelection> candidate;
  std::uint64_t focusToken = 0;
  std::uint64_t compositionEpoch = 0;

  bool current(std::uint64_t current_focus, std::uint64_t current_epoch) const {
    return candidate && focusToken == current_focus && compositionEpoch == current_epoch;
  }
};

// 走校验路径但座位不可选时，返回带空身份的快照，不能退回裸按键。
template <class Capture>
std::optional<UiLessCandidateSnapshot> CaptureUiLessDigit(
    bool application_draws_candidates, bool checked_selection_available,
    std::uint32_t keycode, std::uint64_t focus, std::uint64_t epoch, Capture capture) {
  if (!application_draws_candidates || !checked_selection_available)
    return std::nullopt;
  const auto slot = msime::windows::candidate_digit_slot(keycode);
  if (!slot)
    return std::nullopt;
  return UiLessCandidateSnapshot{capture(*slot), focus, epoch};
}
}
