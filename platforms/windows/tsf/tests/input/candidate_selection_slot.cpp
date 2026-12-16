#include "../../../common/SecondThirdCandidatePolicy.h"
#include "../../CandidateNumberDispatch.h"
#include "../../UiLessCandidateSelection.h"
#include <cstddef>
#include <optional>
#include <stdexcept>
#include <utility>

using msime::windows::candidate_selection_slot;
using msime::windows::tip_candidate_selection_index;

namespace {
void require(bool condition, const char *message) {
  if (!condition)
    throw std::runtime_error(message);
}
} // namespace

int main() {
  using msime::windows::ShiftTapAction;
  using msime::windows::shift_candidate_slot;
  using msime::windows::shift_tap_action;
  require(shift_candidate_slot(0x10, 0x2a) == 1 && shift_candidate_slot(0xa0, 0) == 1 &&
              shift_candidate_slot(0x10, 0x36) == 2 && shift_candidate_slot(0xa1, 0) == 2,
          "A left or right Shift tap selected the wrong position");
  require(!shift_candidate_slot(0x10, 0) && !shift_candidate_slot(0x11, 0x36),
          "An unknown or non-Shift key got a candidate position");
  require(shift_tap_action(false, true, 3, 1) == ShiftTapAction::ToggleLanguage &&
              shift_tap_action(true, false, 3, 2) == ShiftTapAction::SelectCandidate &&
              shift_tap_action(true, true, 1, 1) == ShiftTapAction::Ignore &&
              shift_tap_action(true, true, 2, 2) == ShiftTapAction::Ignore &&
              shift_tap_action(true, true, 0, 2) == ShiftTapAction::ToggleLanguage &&
              shift_tap_action(true, false, 0, 2) == ShiftTapAction::Ignore,
          "A Shift tap did not follow the candidate page and language toggle state");
  require(candidate_selection_slot(FanyImeProtocol::ShiftSelectSecondCandidate, 0) == 1 &&
              candidate_selection_slot(FanyImeProtocol::ShiftSelectThirdCandidate, 0) == 2,
          "The TIP candidate receiver did not decode the reserved selection requests");
  // 取键时保留应用正在画的页。Server 晚到一张新页后，原键不得重新解释。
  using msime::tsf::CaptureUiLessDigit;
  using msime::tsf::UiLessCandidateSelection;
  std::uint64_t published_page = 52;
  unsigned capture_count = 0;
  const auto server_capture = [&](std::size_t slot) -> std::optional<UiLessCandidateSelection> {
    ++capture_count;
    if (slot >= 3) return std::nullopt;
    return FanyImeUiLessSelection::Request{published_page, static_cast<std::uint32_t>(slot), 14};
  };
  const auto queued = CaptureUiLessDigit(true, true, '3', 14, 8, server_capture);
  published_page = 53;
  require(queued && queued->current(14, 8) && capture_count == 1,
          "自绘候选数字键没有在排队前捕获身份");
  const auto &request = std::get<FanyImeUiLessSelection::Request>(*queued->candidate);
  const auto packet = FanyImeUiLessSelection::Encode(request);
  const auto decoded = FanyImeUiLessSelection::Decode(packet);
  require(decoded && decoded->page == 52 && decoded->row == 2 && decoded->focus == 14,
          "自绘候选按 3 没有向 Server 递交原始发布页的第三项");
  require(!queued->current(15, 8) && !queued->current(14, 9),
          "原始数字键能跨焦点或组字提交");
  require(!CaptureUiLessDigit(false, true, '3', 14, 8, server_capture) &&
              !CaptureUiLessDigit(true, false, '3', 14, 8, server_capture) &&
              !CaptureUiLessDigit(true, true, 0xBA, 14, 8, server_capture) && capture_count == 1,
          "普通候选、旧协议或二三候选快捷键改变了原有选词路径");
  const auto missing = CaptureUiLessDigit(true, true, '9', 14, 8, server_capture);
  require(missing && !missing->current(14, 8),
          "超出自绘候选页时应保留已消费决定，避免用裸按键选新页");
  const auto local = CaptureUiLessDigit(true, true, 0x62, 14, 8,
      [](std::size_t slot) -> std::optional<UiLessCandidateSelection> {
        msime::tsf::EngineCandidateIdentity candidate;
        candidate.session = 4;
        candidate.generation = 7;
        candidate.index = static_cast<std::uint32_t>(9 + slot);
        candidate.text = "第二项";
        candidate.source = 2;
        return candidate;
      });
  require(local && local->current(14, 8), "小键盘数字没有保留自绘本地候选");
  const auto &local_candidate = std::get<msime::tsf::EngineCandidateIdentity>(*local->candidate);
  require(local_candidate.session == 4 && local_candidate.generation == 7 &&
              local_candidate.index == 10 && local_candidate.text == "第二项" && local_candidate.source == 2,
          "自绘本地候选没有保留引擎给出的原文、来源和跨页下标");
  // 第九个槽位不存在时仍读取回复，并将明确的无动作回执算作成功。
  unsigned reads = 0, edits = 0;
  const auto dispatch = [&](int slot, bool engine_page, bool reply_expected, bool selectable, unsigned reply) {
    return msime::tsf::DispatchCandidateNumber(slot, engine_page, reply_expected, 1,
        [&](int) { return selectable; }, [&] { ++edits; return 0; }, [&] {
          ++reads;
          return msime::tsf::CompleteServerCandidateSelection(reply, 0, [&] { ++edits; return 1; });
        });
  };
  require(dispatch(-1, true, true, false, FanyImeReplyType::NavigationIgnored) == 0 && reads == 1 && edits == 0,
          "An out-of-page key left a reply unread or retried an acknowledged no-op");
  require(dispatch(8, true, true, false, FanyImeReplyType::OutofRange) == 0 && reads == 2 && edits == 0,
          "A short local page retried an out-of-range acknowledgement");
  require(dispatch(-1, false, true, false, FanyImeReplyType::NavigationIgnored) == 1 && reads == 2,
          "A legacy presenter tried to follow a host-session reply");
  require(dispatch(-1, true, false, false, FanyImeReplyType::NavigationIgnored) == 1 && reads == 2,
          "A local action read a reply without a request");
  require(dispatch(0, true, true, true, FanyImeReplyType::Normal) == 0 && reads == 2 && edits == 1,
          "A valid local slot bypassed its conversion handler");
  for (unsigned reply : {FanyImeReplyType::Normal, FanyImeReplyType::NeedToCreateWord,
                        FanyImeReplyType::TransportUnavailable}) {
    bool called = false;
    require(msime::tsf::CompleteServerCandidateSelection(reply, 0, [&] { called = true; return 1; }) == 1 && called,
            "A text or unavailable reply was mistaken for an acknowledged no-op");
  }
  // 无宿主会话路径（_HandleCandidateFinalize）收到 NavigationIgnored 时必须保留组字，
  // 既不能落入兜底上屏原文，也不能把非空格的选词键误记为日语空格转换。
  using msime::tsf::CandidateFinalizeNoOp;
  using msime::tsf::ClassifyCandidateFinalizeNoOp;
  require(ClassifyCandidateFinalizeNoOp(FanyImeReplyType::NavigationIgnored, false, false) ==
              CandidateFinalizeNoOp::KeepComposition &&
          ClassifyCandidateFinalizeNoOp(FanyImeReplyType::NavigationIgnored, false, true) ==
              CandidateFinalizeNoOp::KeepComposition &&
          ClassifyCandidateFinalizeNoOp(FanyImeReplyType::NavigationIgnored, true, false) ==
              CandidateFinalizeNoOp::KeepComposition &&
          ClassifyCandidateFinalizeNoOp(FanyImeReplyType::NavigationIgnored, true, true) ==
              CandidateFinalizeNoOp::StartJapaneseConversion &&
          ClassifyCandidateFinalizeNoOp(FanyImeReplyType::MoveSelectionNext, true, true) ==
              CandidateFinalizeNoOp::StartJapaneseConversion &&
          ClassifyCandidateFinalizeNoOp(FanyImeReplyType::MoveSelectionNext, false, true) ==
              CandidateFinalizeNoOp::None &&
          ClassifyCandidateFinalizeNoOp(FanyImeReplyType::OutofRange, false, false) ==
              CandidateFinalizeNoOp::KeepComposition &&
          ClassifyCandidateFinalizeNoOp(FanyImeReplyType::OutofRange, true, true) ==
              CandidateFinalizeNoOp::KeepComposition &&
          ClassifyCandidateFinalizeNoOp(FanyImeReplyType::Normal, false, false) ==
              CandidateFinalizeNoOp::None &&
          ClassifyCandidateFinalizeNoOp(FanyImeReplyType::NeedToCreateWord, true, false) ==
              CandidateFinalizeNoOp::None &&
          ClassifyCandidateFinalizeNoOp(FanyImeReplyType::CommitExactText, false, false) ==
              CandidateFinalizeNoOp::None,
          "Finalize no-op classification failed to preserve composition or misclassified Japanese space conversion");
  require(candidate_selection_slot(0xBA, ';') == std::optional<std::size_t>(1) &&
              candidate_selection_slot(0xDE, '\'') == std::optional<std::size_t>(2) &&
              candidate_selection_slot('1', '1') == std::optional<std::size_t>(0) &&
              candidate_selection_slot('2', '2') == std::optional<std::size_t>(1) &&
              candidate_selection_slot('3', '3') == std::optional<std::size_t>(2) &&
              candidate_selection_slot('8', '8') == std::optional<std::size_t>(7) &&
              candidate_selection_slot('9', '9') == std::optional<std::size_t>(8) &&
              candidate_selection_slot(0x61, '1') == std::optional<std::size_t>(0) &&
              candidate_selection_slot(0x62, '2') == std::optional<std::size_t>(1) &&
              candidate_selection_slot(0x63, '3') == std::optional<std::size_t>(2) &&
              candidate_selection_slot(0x68, '8') == std::optional<std::size_t>(7) &&
              candidate_selection_slot(0x69, '9') == std::optional<std::size_t>(8) &&
              !candidate_selection_slot(0xBA, ':') && !candidate_selection_slot(0xDE, '"') &&
              !candidate_selection_slot(0xBA, 0x00FC) && !candidate_selection_slot(0xC0, '\'') &&
              !candidate_selection_slot('0', '0') && !candidate_selection_slot(0x60, '0'),
          "TIP candidate key mapped to the wrong page slot");

  // presenter 持有宿主会话的真实一页：按键的位置选，超出一页（8 个槽位）的不选。
  constexpr std::size_t page = 8;
  require(tip_candidate_selection_index(0xBA, ';', true, page) == std::optional<std::size_t>(1),
          "';' did not pick the second row of the host session page");
  require(tip_candidate_selection_index(0xDE, '\'', true, page) == std::optional<std::size_t>(2),
          "'\'' did not pick the third row of the host session page");
  require(tip_candidate_selection_index('3', '3', true, page) == std::optional<std::size_t>(2),
          "Digit 3 did not pick the third row of the host session page");
  require(!tip_candidate_selection_index('9', '9', true, page), "Digit 9 picked a row past the page");
  require(!tip_candidate_selection_index(0xBA, ':', true, page), "Shift+';' picked a row");

  // 最小镜像（没有宿主会话时只有键入的原文这一项，UI-less 时是 Server 那一页的文字）：一律选第一项，上屏的候选来自 Server 的选词回复。按真实位置选会让一项的镜像越界，TIP 就不再读 Server 已经选好的回复。
  const std::pair<unsigned, unsigned> keys[] = {{0xBA, ';'}, {0xDE, '\''}, {'2', '2'}, {'3', '3'}, {'9', '9'}, {0x63, '3'}};
  for (const auto &[code, text] : keys)
    require(tip_candidate_selection_index(code, text, false, page) == std::optional<std::size_t>(0),
            "A selection key on the minimal mirror did not pick its only row");
}
