#include "ReplyCodec.h"
#include "quick_phrase_cursor_pipe.h"
#include "preference_transition.h"
#include <cstring>
#include "candidate_continuation_pipe.h"
#include "PreservedEnglishPunctuation.h"
#include <algorithm>
#include <charconv>

namespace msime::windows {
namespace {
EncodedReply failed(ReplyError error) { return {error, {}}; }
EncodedReply text_reply(uint64_t request, uint32_t type,
                        std::string_view text) {
  if (!request || request == FANY_IME_NO_REQUEST_ID)
    return failed(ReplyError::InvalidRequest);
  EncodedReply result;
  result.packet.request_id = request;
  result.packet.msg_type = type;
  size_t output = 0;
  for (size_t input = 0; input < text.size();) {
    const auto first = static_cast<uint8_t>(text[input++]);
    uint32_t scalar;
    uint32_t minimum;
    unsigned count;
    if (first < 0x80) {
      scalar = first;
      minimum = 0;
      count = 0;
    } else if (first >= 0xC2 && first <= 0xDF) {
      scalar = first & 0x1F;
      minimum = 0x80;
      count = 1;
    } else if (first >= 0xE0 && first <= 0xEF) {
      scalar = first & 0x0F;
      minimum = 0x800;
      count = 2;
    } else if (first >= 0xF0 && first <= 0xF4) {
      scalar = first & 0x07;
      minimum = 0x10000;
      count = 3;
    } else
      return failed(ReplyError::InvalidUtf8);
    if (text.size() - input < count)
      return failed(ReplyError::InvalidUtf8);
    for (unsigned index = 0; index < count; ++index) {
      auto next = static_cast<uint8_t>(text[input++]);
      if ((next & 0xC0) != 0x80)
        return failed(ReplyError::InvalidUtf8);
      scalar = (scalar << 6) | (next & 0x3F);
    }
    if (scalar < minimum || scalar > 0x10FFFF ||
        (scalar >= 0xD800 && scalar <= 0xDFFF))
      return failed(ReplyError::InvalidUtf8);
    if (scalar == 0)
      return failed(ReplyError::EmbeddedNul);
    const size_t units = scalar > 0xFFFF ? 2 : 1;
    if (output + units > FanyImePipeLimits::CandidateTextMaxLength)
      return failed(ReplyError::TooLong);
    if (units == 2) {
      scalar -= 0x10000;
      result.packet.candidate_string[output++] =
          static_cast<FanyImeWireChar>(0xD800 + (scalar >> 10));
      result.packet.candidate_string[output++] =
          static_cast<FanyImeWireChar>(0xDC00 + (scalar & 0x3FF));
    } else
      result.packet.candidate_string[output++] =
          static_cast<FanyImeWireChar>(scalar);
  }
  // Whole packet was zero-initialized: both terminator and unused tail stay
  // zero.
  return result;
}
bool contains_delimiter(std::string_view text) {
  return text.find('\t') != std::string_view::npos;
}
} // namespace
namespace {
EncodedReply cursor_reply(EncodedReply reply, std::optional<std::string_view> suffix) {
  if (!reply || !suffix) return reply;
  const auto encoded = text_reply(1, FanyImeReplyType::Normal, *suffix);
  if (!encoded) return reply;
  std::size_t units = 0, length = 0;
  while (encoded.packet.candidate_string[units] != 0) ++units;
  while (reply.packet.candidate_string[length] != 0) ++length;
  if (units > length || !std::equal(encoded.packet.candidate_string,
      encoded.packet.candidate_string + units, reply.packet.candidate_string + length - units)) return reply;
  const auto type = FanyImeQuickPhraseCursorPipe::Encode(reply.packet.msg_type, units, false);
  if (type) reply.packet.msg_type = *type;
  return reply;
}
} // namespace
EncodedReply candidate_commit(uint64_t request, std::string_view text, std::optional<std::string_view> cursor_suffix) {
  return cursor_reply(text_reply(request, FanyImeReplyType::Normal, text), cursor_suffix);
}
EncodedReply exact_commit(uint64_t request, std::string_view text, std::optional<std::string_view> cursor_suffix) {
  return cursor_reply(text_reply(request, FanyImeReplyType::CommitExactText, text), cursor_suffix);
}
EncodedReply preedit_reply(uint64_t request, std::string_view text) {
  return text_reply(request, FanyImeReplyType::Preedit, text);
}
EncodedReply ignored_reply(uint64_t request) {
  return text_reply(request, FanyImeReplyType::NavigationIgnored, {});
}
EncodedReply navigation_reply(uint64_t request, NavigationReply navigation) {
  uint32_t type;
  switch (navigation) {
  case NavigationReply::Ignored:
    type = FanyImeReplyType::NavigationIgnored;
    break;
  case NavigationReply::PreviousCandidate:
    type = FanyImeReplyType::MoveSelectionPrevious;
    break;
  case NavigationReply::NextCandidate:
    type = FanyImeReplyType::MoveSelectionNext;
    break;
  case NavigationReply::PreviousPage:
    type = FanyImeReplyType::MovePagePrevious;
    break;
  case NavigationReply::NextPage:
    type = FanyImeReplyType::MovePageNext;
    break;
  default:
    return failed(ReplyError::InvalidFields);
  }
  return text_reply(request, type, {});
}
namespace {
ReplyBytes packet_bytes(const FanyImeNamedpipeDataToTsf &packet) {
  ReplyBytes bytes{};
  const auto put = [&](size_t offset, uint64_t value, size_t width) {
    for (size_t index = 0; index < width; ++index)
      bytes[offset + index] = static_cast<uint8_t>(value >> (8 * index));
  };
  put(offsetof(FanyImeNamedpipeDataToTsf, msg_type), packet.msg_type, 4);
  put(offsetof(FanyImeNamedpipeDataToTsf, request_id), packet.request_id, 8);
  for (size_t index = 0; index < FanyImePipeLimits::CandidateTextCapacity;
       ++index)
    put(offsetof(FanyImeNamedpipeDataToTsf, candidate_string) + 2 * index,
        static_cast<uint16_t>(packet.candidate_string[index]), 2);
  return bytes;
}
} // namespace
std::optional<ReplyBytes> wire_bytes(const EncodedReply &reply) {
  if (!reply || !reply.packet.request_id ||
      reply.packet.request_id == FANY_IME_NO_REQUEST_ID)
    return std::nullopt;
  return packet_bytes(reply.packet);
}
std::optional<ReplyBytes>
protocol_reply_bytes(const FanyImeNamedpipeDataToTsf &packet) {
  if ((packet.msg_type != FanyImeReplyType::ProtocolReady &&
       packet.msg_type != FanyImeReplyType::ProtocolMismatch) ||
      !packet.request_id || packet.request_id == FANY_IME_NO_REQUEST_ID)
    return std::nullopt;
  return packet_bytes(packet);
}
std::optional<std::vector<uint8_t>> pipe_ready_bytes(uint32_t role) {
  if (role == FanyImePipeRole::ToTsf) {
    FanyImeNamedpipeDataToTsf packet{};
    packet.msg_type = FanyImeReplyType::PipeReady;
    const auto bytes = packet_bytes(packet);
    return std::vector<uint8_t>(bytes.begin(), bytes.end());
  }
  if (role != FanyImePipeRole::ToTsfWorkerThread)
    return std::nullopt;
  std::vector<uint8_t> bytes(sizeof(FanyImeNamedpipeDataToTsfWorkerThread), 0);
  for (size_t i = 0; i < sizeof(uint32_t); ++i)
    bytes[i] =
        static_cast<uint8_t>(FanyImeWorkerReplyType::PipeReady >> (8 * i));
  return bytes;
}
std::optional<std::vector<uint8_t>> focus_ready_bytes(uint64_t client_id,
                                                       uint64_t activation_epoch,
                                                       uint64_t token) {
  if (!client_id || !activation_epoch || !token)
    return std::nullopt;
  std::array<char, 20> decimal{};
  const auto converted =
      std::to_chars(decimal.data(), decimal.data() + decimal.size(), token);
  if (converted.ec != std::errc{})
    return std::nullopt;
  std::vector<uint8_t> bytes(sizeof(FanyImeNamedpipeDataToTsfWorkerThread), 0);
  for (size_t i = 0; i < sizeof(uint32_t); ++i)
    bytes[i] = static_cast<uint8_t>(FanyImeWorkerReplyType::FocusSessionReady >>
                                    (8 * i));
  const auto count = static_cast<size_t>(converted.ptr - decimal.data());
  for (size_t i = 0; i < count; ++i)
    bytes[offsetof(FanyImeNamedpipeDataToTsfWorkerThread, data) + 2 * i] =
        static_cast<uint8_t>(decimal[i]);
  return bytes;
}
std::optional<std::vector<uint8_t>> worker_mode_bytes(WorkerMode mode) {
  uint32_t type;
  switch (mode) {
  case WorkerMode::English:
    type = FanyImeWorkerReplyType::SwitchToEnglish;
    break;
  case WorkerMode::Chinese:
    type = FanyImeWorkerReplyType::SwitchToChinese;
    break;
  case WorkerMode::AsciiPunctuation:
    type = FanyImeWorkerReplyType::SwitchToPuncEn;
    break;
  case WorkerMode::ChinesePunctuation:
    type = FanyImeWorkerReplyType::SwitchToPuncCn;
    break;
  case WorkerMode::Fullwidth:
    type = FanyImeWorkerReplyType::SwitchToFullwidth;
    break;
  case WorkerMode::Halfwidth:
    type = FanyImeWorkerReplyType::SwitchToHalfwidth;
    break;
  default:
    return std::nullopt;
  }
  std::vector<uint8_t> bytes(sizeof(FanyImeNamedpipeDataToTsfWorkerThread), 0);
  for (size_t i = 0; i < sizeof(type); ++i)
    bytes[i] = static_cast<uint8_t>(type >> (8 * i));
  return bytes;
}
namespace {
// A worker frame whose payload is a short wide string, NUL terminated inside
// the fixed-size data array.
std::vector<uint8_t> worker_text_frame(uint32_t type, std::wstring_view text) {
  std::vector<uint8_t> bytes(sizeof(FanyImeNamedpipeDataToTsfWorkerThread), 0);
  for (size_t i = 0; i < sizeof(type); ++i)
    bytes[i] = static_cast<uint8_t>(type >> (8 * i));
  const size_t offset = offsetof(FanyImeNamedpipeDataToTsfWorkerThread, data);
  const size_t capacity = FanyImePipeLimits::CandidateTextCapacity;
  // Leave room for the terminator; the TIP reads the payload as a C string.
  const size_t count = (std::min)(text.size(), capacity - 1);
  for (size_t i = 0; i < count; ++i) {
    const auto unit = static_cast<uint16_t>(text[i]);
    bytes[offset + i * 2] = static_cast<uint8_t>(unit & 0xFF);
    bytes[offset + i * 2 + 1] = static_cast<uint8_t>(unit >> 8);
  }
  return bytes;
}
std::vector<uint8_t> worker_flag_frame(uint32_t type, bool value) {
  return worker_text_frame(type, value ? L"1" : L"0");
}
} // namespace

std::vector<uint8_t> caps_lock_frame(bool enabled) {
  return worker_flag_frame(FanyImeWorkerReplyType::CapsLockChanged, enabled);
}

void apply_local_mode_switches(TsfLocalConfig &config, int scheme, bool expression, bool command, bool mention) {
  config.expression_mode = scheme::OpensLocalModes(scheme) && expression;
  config.command_mode = scheme::OpensTableModes(scheme) && command;
  config.mention_mode = scheme::OpensTableModes(scheme) && mention;
}

void apply_punctuation_marks(TsfLocalConfig &config, std::string_view quote_style, std::string_view bracket_style,
                             bool traditional_output) {
  config.corner_quotes =
      quote_style == "corner" || (quote_style == "corner_when_traditional" && traditional_output);
  config.hollow_brackets = bracket_style == "hollow";
}

std::vector<std::vector<uint8_t>> tsf_config_frames(const TsfLocalConfig &config, bool ordered_preferences) {
  std::vector<std::vector<uint8_t>> frames;
  frames.reserve(15);
  // The paging frame carries the preedit style after a '|', which is how the
  // TIP receives it - there is no separate message type for it.
  std::wstring paging = config.paging_comma_period ? L"1" : L"0";
  const auto &style = config.preedit_style;
  if (style == "pinyin" || style == "empty" || style == "raw") {
    paging.push_back(L'|');
    for (char ch : style)
      paging.push_back(static_cast<wchar_t>(ch));
  }
  frames.push_back(worker_text_frame(
      FanyImeWorkerReplyType::PagingCommaPeriodChanged, paging));
  frames.push_back(worker_flag_frame(
      FanyImeWorkerReplyType::SmartPunctuationChanged, config.smart_punctuation));
  frames.push_back(worker_flag_frame(
      FanyImeWorkerReplyType::SmartPunctuationRepeatToChineseChanged,
      config.smart_punctuation_repeat_to_chinese));
  frames.push_back(worker_flag_frame(
      FanyImeWorkerReplyType::PairedPunctuationChanged, config.paired_punctuation));
  frames.push_back(worker_flag_frame(
      FanyImeWorkerReplyType::MicrosoftShuangpinChanged, config.microsoft_shuangpin));
  // "0" 全拼，"1" 日文，"2" 韩文，"3" 粤拼，"4" 注音，"5" 越南文，"6" 藏文，"7" 笔画，"8" 双拼，"9" 五笔。
  if (ordered_preferences) {
    const auto frame = FanyImePreferencePipe::encode({config.preference_revision, 0, 0, 0});
    std::vector<uint8_t> bytes(sizeof(*frame));
    std::memcpy(bytes.data(), &*frame, sizeof(*frame));
    frames.push_back(std::move(bytes));
  } else {
    frames.push_back(worker_text_frame(
        FanyImeWorkerReplyType::InputModeChanged,
        std::wstring(1, scheme::input_mode_code(config.input_mode))));
  }
  frames.push_back(worker_flag_frame(
      FanyImeWorkerReplyType::TsfDiagnosticLogChanged, config.tsf_diagnostic_log));
  // "<lock>|s<0|1>d<0|1>l<0|1>": the lock code followed by the space-convert, direct-digit and direct-letter policy.
  std::wstring lock = {static_cast<wchar_t>(L'0' + (config.punctuation_lock % 3)),
                       L'|', L's',
                       static_cast<wchar_t>(config.smart_punctuation_space_convert ? L'1' : L'0'),
                       L'd',
                       static_cast<wchar_t>(config.smart_punctuation_direct_digit ? L'1' : L'0'),
                       L'l',
                       static_cast<wchar_t>(config.smart_punctuation_direct_letter ? L'1' : L'0')};
  frames.push_back(
      worker_text_frame(FanyImeWorkerReplyType::PunctuationLockChanged, lock));
  // Last, so the frames before it keep their positions. The Engine's own English mode opens none of the three (its spelling_symbols is empty), so all of them go off while it holds: a "/" the TIP composed there would never reach the Engine.
  const bool engine_modes = !config.dedicated_english;
  const std::wstring triggers = {config.expression_mode && engine_modes ? L'1' : L'0',
                                 config.command_mode && engine_modes ? L'1' : L'0',
                                 config.mention_mode && engine_modes ? L'1' : L'0'};
  frames.push_back(worker_text_frame(
      FanyImeWorkerReplyType::LocalModeTriggersChanged, triggers));
  // After the trigger frame, so an older TIP that drops the unknown type still finds every frame before it where it was. The Engine's own English mode composes every letter, which the TIP has to know before it hands an idle Stroke letter to the application.
  frames.push_back(worker_flag_frame(
      FanyImeWorkerReplyType::DedicatedEnglishChanged, config.dedicated_english));
  // 放在最后，前面每一帧的位置不变；不认识这个类型的旧 TIP 丢掉它，两个键照常是标点。
  frames.push_back(worker_flag_frame(
      FanyImeWorkerReplyType::SecondThirdCandidateChanged, config.second_third_candidate));
  // 同样追加在最后。载荷 "q<0|1>b<0|1>"；旧 TIP 丢掉这个帧，照旧出弯引号和实心括号。
  frames.push_back(worker_text_frame(
      FanyImeWorkerReplyType::PunctuationMarksChanged,
      std::wstring{L'q', config.corner_quotes ? L'1' : L'0', L'b', config.hollow_brackets ? L'1' : L'0'}));
  frames.push_back(worker_text_frame(
      FanyImeWorkerReplyType::WubiCandidateSelectionChanged,
      std::wstring{config.wubi_candidate_selection ? L'1' : L'0', config.wubi_second_key, config.wubi_third_key}));
  // 追加在最后；旧 TIP 丢掉这个帧，这些键照旧出中文标点。
  frames.push_back(worker_text_frame(FanyImeWorkerReplyType::PreserveEnglishPunctuationChanged,
                                     preserved_english_payload(config.preserve_english)));
  // 追加在最后；旧 TIP 丢掉这个帧，保持关闭。
  frames.push_back(worker_flag_frame(FanyImeWorkerReplyType::CapsLockAsciiPunctuationChanged,
                                     config.caps_lock_ascii_punctuation));
  return frames;
}

std::optional<std::vector<std::vector<uint8_t>>>
voice_composition_bytes(uint32_t message, std::wstring_view text,
                         wchar_t generation) {
  if (message != FanyImeWorkerReplyType::UpdateVoiceComposition &&
      message != FanyImeWorkerReplyType::CommitVoiceComposition &&
      message != FanyImeWorkerReplyType::CancelVoiceComposition)
    return std::nullopt;
  if (!generation || text.find(L'\0') != std::wstring_view::npos)
    return std::nullopt;
  const auto frames = FanyImeVoiceCompositionPipe::EncodeSnapshot(
      std::wstring(text), generation);
  std::vector<std::vector<uint8_t>> encoded;
  encoded.reserve(frames.size());
  for (const auto &frame : frames) {
    if (frame.size() >= FanyImeVoiceCompositionPipe::kPacketChars)
      return std::nullopt;
    std::vector<uint8_t> bytes(
        sizeof(FanyImeNamedpipeDataToTsfWorkerThread), 0);
    for (size_t i = 0; i < sizeof(uint32_t); ++i)
      bytes[i] = static_cast<uint8_t>(message >> (8 * i));
    for (size_t i = 0; i < frame.size(); ++i) {
      const auto unit = static_cast<uint16_t>(frame[i]);
      bytes[offsetof(FanyImeNamedpipeDataToTsfWorkerThread, data) + 2 * i] =
          static_cast<uint8_t>(unit);
      bytes[offsetof(FanyImeNamedpipeDataToTsfWorkerThread, data) + 2 * i + 1] =
          static_cast<uint8_t>(unit >> 8);
    }
    encoded.push_back(std::move(bytes));
  }
  return encoded;
}
namespace {
EncodedReply encode_partial_selection(uint64_t request, std::string_view raw,
                                      std::string_view prefix,
                                      std::string_view display) {
  if (raw.empty() || contains_delimiter(raw) ||
      contains_delimiter(prefix) || contains_delimiter(display) ||
      std::any_of(raw.begin(), raw.end(),
                  [](unsigned char c) { return c < 0x20 || c > 0x7E; }))
    return failed(ReplyError::InvalidFields);
  // Bound each field before allocating a composite string; a representable
  // UTF-8 scalar needs at most three bytes per UTF-16 code unit.
  constexpr size_t max_bytes = FanyImePipeLimits::CandidateTextMaxLength * 3;
  if (raw.size() > max_bytes || prefix.size() > max_bytes ||
      display.size() > max_bytes)
    return failed(ReplyError::TooLong);
  return text_reply(request, FanyImeReplyType::NeedToCreateWord,
                    std::string(raw) + '\t' + std::string(prefix) + '\t' +
                        std::string(display));
}
} // namespace
EncodedReply partial_selection(uint64_t request, std::string_view raw,
                               std::string_view prefix, std::string_view display) {
  if (prefix.empty())
    return failed(ReplyError::InvalidFields);
  return encode_partial_selection(request, raw, prefix, display);
}
namespace {
std::vector<uint8_t> worker_from_text(uint32_t type, const EncodedReply &text) {
  if (const auto units = FanyImeQuickPhraseCursorPipe::SuffixUnits(text.packet.msg_type, false)) {
    const auto wrapped = FanyImeQuickPhraseCursorPipe::Encode(type, *units, true);
    if (wrapped) type = *wrapped;
  }
  std::vector<uint8_t> bytes(sizeof(FanyImeNamedpipeDataToTsfWorkerThread), 0);
  for (size_t i = 0; i < 4; ++i)
    bytes[i] = static_cast<uint8_t>(type >> (8 * i));
  for (size_t i = 0; i < FanyImePipeLimits::CandidateTextCapacity; ++i) {
    const auto unit = static_cast<uint16_t>(text.packet.candidate_string[i]);
    bytes[4 + 2 * i] = static_cast<uint8_t>(unit);
    bytes[5 + 2 * i] = static_cast<uint8_t>(unit >> 8);
  }
  return bytes;
}
std::vector<uint8_t> candidate_worker(const EncodedReply &text) {
  return worker_from_text(FanyImeWorkerReplyType::CommitCurCandidate, text);
}
UiSelectionFrames triggered_selection(EncodedReply reply) {
  reply.packet.request_id = 0; // Dedicated UI encoding, never wire_bytes().
  return {packet_bytes(reply.packet),
          candidate_worker(candidate_commit(1, {}))};
}
} // namespace
std::optional<std::vector<uint8_t>>
commit_candidate_and_continue_bytes(size_t consumed, std::string_view text, std::optional<std::string_view> cursor_suffix) {
  constexpr size_t maximum_consumed = 1u << 20;
  if (consumed > maximum_consumed)
    return std::nullopt;
  std::array<char, 20> decimal{};
  const auto converted =
      std::to_chars(decimal.data(), decimal.data() + decimal.size(), consumed);
  if (converted.ec != std::errc{})
    return std::nullopt;
  std::string payload(decimal.data(), converted.ptr);
  payload.push_back('\t');
  payload.append(text);
  // 计数前缀不是正文；即使定位尾段恰好匹配前缀，也不能据此编码定位。
  if (cursor_suffix && (cursor_suffix->size() > text.size() ||
      text.compare(text.size() - cursor_suffix->size(), cursor_suffix->size(), *cursor_suffix) != 0))
    cursor_suffix.reset();
  const auto encoded = candidate_commit(1, payload, cursor_suffix);
  if (!encoded)
    return std::nullopt;
  return worker_from_text(FanyImeWorkerReplyType::CommitCandidateAndContinue,
                          encoded);
}
std::optional<UiSelectionFrames> ui_complete_selection(std::string_view text, std::optional<std::string_view> cursor_suffix) {
  // 空 worker 正文原本表示消费 id 0；只有有效的显式定位帧才能表示空提交。
  const auto encoded = candidate_commit(1, text, cursor_suffix);
  if (!encoded || (text.empty() && !FanyImeQuickPhraseCursorPipe::HasCursor(encoded.packet.msg_type)))
    return std::nullopt;
  return UiSelectionFrames{std::nullopt, candidate_worker(encoded)};
}
std::optional<UiSelectionFrames>
ui_partial_selection(std::string_view raw, std::string_view prefix,
                     std::string_view display) {
  const auto encoded = encode_partial_selection(1, raw, prefix, display);
  if (!encoded)
    return std::nullopt;
  return triggered_selection(encoded);
}
UiSelectionFrames ui_rejected_selection() {
  auto reply = candidate_commit(1, {});
  reply.packet.msg_type = FanyImeReplyType::OutofRange;
  return triggered_selection(reply);
}
std::optional<UiSelectionFrames> ui_continued_selection(std::string_view payload, uint16_t transaction) {
  const auto frames = FanyImeCandidateContinuationPipe::Encode(payload, transaction);
  if (!frames) return std::nullopt;
  UiSelectionFrames result;
  for (const auto &frame : *frames) {
    std::vector<uint8_t> bytes(sizeof(frame), 0);
    for (size_t n = 0; n < 4; ++n) bytes[n] = static_cast<uint8_t>(frame.msg_type >> (8 * n));
    for (size_t n = 0; n < FanyImePipeLimits::CandidateTextCapacity; ++n) {
      const auto unit = static_cast<uint16_t>(frame.data[n]);
      bytes[4 + 2 * n] = static_cast<uint8_t>(unit);
      bytes[5 + 2 * n] = static_cast<uint8_t>(unit >> 8);
    }
    result.worker_prefix.push_back(std::move(bytes));
  }
  result.worker = std::move(result.worker_prefix.back());
  result.worker_prefix.pop_back();
  return result;
}
EncodedReply uiless_reply(uint64_t request, std::string_view display,
                          const std::vector<std::string> &page,
                          size_t highlighted, uint64_t generation) {
  if (contains_delimiter(display) || page.size() > 9 ||
      (page.empty() ? highlighted != 0 : highlighted >= page.size()))
    return failed(ReplyError::InvalidFields);
  constexpr size_t max_bytes = FanyImePipeLimits::CandidateTextMaxLength * 3;
  if (display.size() > max_bytes)
    return failed(ReplyError::TooLong);
  std::string payload(display);
  payload += '\t';
  for (size_t index = 0; index < page.size(); ++index) {
    const auto &candidate = page[index];
    // The existing delimiter protocol has no escaping. Refuse ambiguous
    // candidates rather than silently split, omit or change their text.
    if (candidate.empty() || contains_delimiter(candidate) ||
        candidate.find(',') != std::string::npos)
      return failed(ReplyError::InvalidFields);
    if (candidate.size() > max_bytes ||
        payload.size() + candidate.size() + 1 > max_bytes)
      return failed(ReplyError::TooLong);
    if (index)
      payload += ',';
    payload += candidate;
  }
  payload += '\t';
  payload += std::to_string(highlighted);
  if (generation) {
    payload += '\t';
    payload += std::to_string(generation);
  }
  return text_reply(request, FanyImeReplyType::UiLessComposition, payload);
}
std::optional<std::vector<uint8_t>>
uiless_candidates_bytes(std::string_view display,
                        const std::vector<std::string> &page,
                        size_t highlighted, uint64_t generation) {
  const auto encoded = uiless_reply(1, display, page, highlighted, generation);
  if (!encoded)
    return std::nullopt;
  return worker_from_text(FanyImeWorkerReplyType::UiLessCandidatesChanged,
                          encoded);
}
} // namespace msime::windows
