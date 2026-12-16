#include "ServerSession.h"
#include "../../../common/HostApiString.h"
#include "../../../common/ChineseTextConversion.h"
#include "CandidateCompletionPolicy.h"
#include "EditPolicy.h"
#include "InputSchemeTraits.h"
#include "../../common/CandidateSources.h"
#include "../../common/PhrasePreeditOptions.h"
#include "../../common/PanelCharacter.h"
#include "input/CandidateTextPolicy.h"
#include "KeyEvent.h"
#include "LifecyclePolicy.h"
#include "PredictionPolicy.h"
#include "PunctuationPolicy.h"
#include <algorithm>
#include <optional>
#include <stdexcept>

namespace msime::windows {
namespace {
nlohmann::json response(char *raw, bool checked_selection = false) {
  auto owned = msime::host_api::own_string(raw);
  if (!raw)
    throw std::runtime_error("Missing shared host response");
  auto document = nlohmann::json::parse(raw);
  // Do not propagate input/path-bearing raw library diagnostics to production
  // logs.
  if (!document.at("ok").get<bool>()) {
    if (checked_selection) {
      const auto error = document.value("error", std::string{});
      if (error == "candidate belongs to an expired view or another session" ||
          error == "candidate text does not match the current view" ||
          error == "candidate source does not match the current view" ||
          error == "candidate is a placeholder")
        return nullptr;
    }
    throw std::runtime_error("Shared host operation failed");
  }
  return document.at("value");
}

bool translation_preferences_changed(const nlohmann::json &before,
                                     const nlohmann::json &after) {
  for (const auto *key : {"candidate_translations", "candidate_english_gloss",
                          "translation_target_language",
                          "translation_secondary_language", "translation_account",
                          "custom_translation", "niutrans", "tencent_tmt"}) {
    if (before.value(key, nlohmann::json(nullptr)) !=
        after.value(key, nlohmann::json(nullptr)))
      return true;
  }
  return false;
}

// 视图里高亮的那一行；没有候选时为空。
uint32_t preference_variant(const nlohmann::json &preferences) {
  const auto value = preferences.value("traditional_chinese_variant", nlohmann::json("s2t"));
  return value.is_string() ? msime::host_api::traditional_variant_code(value.get<std::string>()) : 0;
}

std::optional<HighlightedSeat> highlighted_seat(const nlohmann::json &view) {
  for (const auto &candidate : view.at("candidates"))
    if (candidate.at("highlighted").get<bool>())
      return HighlightedSeat{candidate.at("id").at("index").get<size_t>(),
                             candidate_source_is_visible(candidate.value("source", 0u))};
  return std::nullopt;
}

// 一次选词期间去掉 HOST_HOLDS_PIECES、保留 COMMIT_OBSERVE_ONLY 的当前状态，离开作用域时恢复成平时的位。
class PiecesReachDocument final {
public:
  PiecesReachDocument(uint64_t session, bool commit_observe_only)
      : session_(session), commit_observe_only_(commit_observe_only) {
    (void)msime_client_set_lifecycle(session_, lifecycle_flags(commit_observe_only_, false));
  }
  ~PiecesReachDocument() {
    (void)msime_client_set_lifecycle(session_, lifecycle_flags(commit_observe_only_));
  }
  PiecesReachDocument(const PiecesReachDocument &) = delete;
  PiecesReachDocument &operator=(const PiecesReachDocument &) = delete;

private:
  uint64_t session_;
  bool commit_observe_only_;
};
} // namespace
ServerSession::ServerSession(uint64_t client_id, const std::string &options)
    : client_(client_id) {
  if (!client_ || options.size() > 1048576 || msime_client_abi_version() != 3)
    throw std::invalid_argument("Invalid Windows session configuration");
  const auto document = nlohmann::json::parse(options);
  preferences_ = document.value("preferences", nlohmann::json::object());
  const auto preferences = document.value("preferences", nlohmann::json::object());
  traditional_output_ = preferences.value("traditional_chinese_output", false);
  traditional_variant_ = preference_variant(preferences);
  const auto prepared = phrase_preedit_options(options);
  auto created = response(msime_client_create(
      reinterpret_cast<const uint8_t *>(prepared.data()), prepared.size()));
  session_ = created.at("session").get<uint64_t>();
  // 选择加入生命周期核心：按键音、上屏音、打字特效和背景音乐从此由核心驱动，旧的 key_sound、commit_sound、music_set_active 对这个会话变成空操作。宿主 DLL 和 Server 同版本发布（上面的 ABI 检查），所以 FEEDBACK 总会被接受。
  (void)msime_client_set_lifecycle(session_, lifecycle_flags());
}
ServerSession::~ServerSession() {
  // Silently destroying on another thread would leak the thread-local Rust
  // session. Ownership cannot be transferred to a pipe I/O worker.
  if (std::this_thread::get_id() != thread_)
    std::terminate();
  // 播放器比每个会话都活得久；这个会话是背景音乐的所有者时，核心在销毁时自己关掉音乐，不会在没有输入法的前台接着放。
  msime::host_api::discard_string(msime_client_destroy(session_));
}
void ServerSession::check_thread() const {
  if (std::this_thread::get_id() != thread_)
    throw std::logic_error("Wrong Server session thread");
}
void ServerSession::check_active(uint64_t epoch) const {
  check_thread();
  if (!active_ || !epoch || epoch != epoch_)
    throw std::logic_error("Expired Windows focus route");
}
nlohmann::json ServerSession::activate(uint64_t epoch) {
  check_thread();
  if (!epoch || epoch < epoch_ || (epoch == epoch_ && !active_))
    throw std::logic_error("Expired Windows activation");
  if (active_ && epoch != epoch_)
    response(msime_client_focus(session_, false));
  if (input_enabled_)
    confirm_field_traits_before_focus();
  auto result = response(msime_client_focus(session_, input_enabled_));
  epoch_ = epoch;
  active_ = true;
  refresh_typing_effect_settings();
  return result;
}
nlohmann::json ServerSession::deactivate(uint64_t epoch) {
  check_active(epoch);
  auto result = response(msime_client_focus(session_, false));
  active_ = false;
  return result;
}
void ServerSession::set_input_enabled(uint64_t epoch, bool enabled) {
  check_active(epoch);
  if (input_enabled_ != enabled) {
    if (enabled)
      confirm_field_traits_before_focus();
    response(msime_client_focus(session_, enabled));
    input_enabled_ = enabled;
  }
}
nlohmann::json ServerSession::cancel_again(nlohmann::json result,
                                           uint32_t command) {
  // 韩文汉字列表或注音列表打开时，MSIME_CANCEL 只关闭列表、组字保留（msime_client.h）；越南文词和藏文音节串上的第一次只把原文重新显示出来；全拼、双拼整句改字时的第一次只退出改字回到拼音；第二次才丢弃它。
  if (result.at("commit").is_null() &&
      !result.at("view").at("editing_text").get<std::string>().empty())
    return response(msime_client_command(session_, command));
  return result;
}
nlohmann::json ServerSession::leave_hidden_seat(nlohmann::json result,
                                               const nlohmann::json &before) {
  const auto previous = highlighted_seat(before);
  (void)msime::windows::leave_hidden_seat(
      previous ? std::optional<size_t>(previous->index) : std::nullopt,
      result.at("view").at("candidates").size(),
      [&] { return highlighted_seat(result.at("view")); },
      [&](bool forward) {
        result["view"] = response(msime_client_command(
            session_, forward ? MSIME_NEXT_CANDIDATE : MSIME_PREVIOUS_CANDIDATE)).at("view");
        return true;
      });
  return result;
}
void ServerSession::discard_composition(uint64_t epoch, uint32_t command) {
  check_active(epoch);
  auto result = response(msime_client_command(session_, command));
  result = cancel_again(std::move(result), command);
  if (!result.at("commit").is_null() ||
      !result.at("view").at("editing_text").get<std::string>().empty() ||
      !result.at("view").at("candidates").empty())
    throw std::logic_error("Shared host did not cancel composition");
}
void ServerSession::cancel_composition(uint64_t epoch) {
  discard_composition(epoch, MSIME_CANCEL);
}
void ServerSession::cancel_after_host_commit(uint64_t epoch) {
  discard_composition(epoch, MSIME_CANCEL_AFTER_HOST_COMMIT);
}
nlohmann::json ServerSession::finish_composition(uint64_t epoch) {
  check_active(epoch);
  return response(msime_client_command(session_, MSIME_FINISH_COMPOSITION));
}
nlohmann::json ServerSession::command(uint64_t epoch, uint32_t command) {
  check_active(epoch);
  if (!input_enabled_)
    throw std::logic_error("Session command while input disabled");
  return response(msime_client_command(session_, command));
}
void ServerSession::reset_cache() {
  check_thread();
  (void)response(msime_client_reset_cache(session_));
}
void ServerSession::set_chinese_punctuation(uint64_t epoch, bool enabled) {
  check_active(epoch);
  response(msime_client_set_chinese_punctuation(session_, enabled));
}
void ServerSession::set_character_width(uint64_t epoch, bool fullwidth) {
  check_active(epoch);
  response(msime_client_set_character_width(session_, fullwidth));
}
void ServerSession::balance_paired_punctuation(uint64_t epoch,
                                               uint8_t opening) {
  check_active(epoch);
  response(msime_client_balance_paired_punctuation_after_auto_close(session_,
                                                                   opening));
}
nlohmann::json ServerSession::toggle_traditional_output(uint64_t epoch) {
  check_active(epoch);
  auto current = response(msime_client_set_multilingual_output(session_, !traditional_output_));
  traditional_output_ = !traditional_output_;
  return current;
}
nlohmann::json ServerSession::dedicated_english(uint64_t epoch, bool exit) {
  check_active(epoch);
  auto current = view();
  if (!exit || !current.at("dedicated_english").get<bool>())
    return current;
  cancel_composition(epoch);
  return response(msime_client_set_english_mode(session_, false));
}
nlohmann::json ServerSession::toggle_dedicated_english(uint64_t epoch) {
  check_active(epoch);
  const bool enabled = view().at("dedicated_english").get<bool>();
  cancel_composition(epoch);
  return response(msime_client_set_english_mode(session_, !enabled));
}
nlohmann::json ServerSession::set_dedicated_english(uint64_t epoch,
                                                    bool enabled) {
  check_active(epoch);
  auto current = view();
  if (current.at("dedicated_english").get<bool>() == enabled)
    return current;
  cancel_composition(epoch);
  return response(msime_client_set_english_mode(session_, enabled));
}
KeyResult ServerSession::key(const FanyImeNamedpipeData &packet,
                             uint64_t epoch) {
  check_active(epoch);
  const auto action = translate_key(packet);
  if (packet.client_id != client_ ||
      packet.event_type != FanyImePipeEventType::KeyEvent ||
      packet.request_id == FANY_IME_NO_REQUEST_ID ||
      (!packet.request_id && action.kind != KeyKind::LocalReset &&
       action.kind != KeyKind::Ignore) ||
      packet.pinyin_length < 0 || packet.pinyin_length >= 128)
    throw std::invalid_argument("Invalid Windows key request");
  nlohmann::json result;
  if (!input_enabled_) {
    result = {{"handled", false},
              {"commit", nullptr},
              {"diagnostic", nullptr},
              {"view", view()}};
    return {client_, epoch_, packet.request_id,
            action.kind != KeyKind::LocalReset &&
                action.kind != KeyKind::Ignore,
            std::move(result)};
  }
  const auto modifiers = PipeMetadata::key_modifiers(packet.modifiers_down);
  const auto digit_key = normalize_digit_key(packet.keycode);
  nlohmann::json current = view();
  // Digits only. The branch selects a candidate by slot, and without this it
  // claimed every unmodified key: 'b' is VK 66, so digit_key - '1' is 17, and
  // an empty page sent it to the else below - reported handled, never given to
  // the Engine, so the character was silently dropped. A page of eighteen or
  // more candidates would have been worse, committing candidate 17 for a
  // letter press. Typing shuangpin through this path could not work at all,
  // and nothing noticed because these suites had never been run.
  // 韩文和注音只在列表打开时有候选，这时数字从中选择；越南文和藏文没有候选。其他情况下数字是文字，引擎作为字符收到时要么拼写它，要么让它结束组字。
  const bool selection_digit =
      digit_key >= '1' && digit_key <= '9' &&
      !(modifiers == 0 && numpad_digit_commits_raw(current, packet.keycode, packet.wch)) &&
      !(current.is_object() &&
        scheme::AlwaysInlinePreedit(static_cast<int>(current.value("scheme", 0u))) &&
        current.at("candidates").empty());
  if (selection_digit && !current.is_null() &&
      digit_selects_candidate(
          current.at("local_mode").get<std::string>(),
          current.value("spelling_symbols", std::string{}),
          static_cast<uint32_t>(packet.wch), modifiers)) {
    // TSF selects by VK digit. Unicode requires Shift, a digit the Engine spells (V) is input, and ordinary modes use unmodified digits; see digit_selects_candidate. Use current IDs.
    // 数字数的是候选窗上看得见的行。云的占位席位（`CandidateSource::CloudPending`）是引擎内部用来固定云候选位置的，宿主不显示它（候选窗同样跳过），所以它也不能吃掉一个编号——否则它后面每一行的编号都比看到的大一位，按 3 上屏的是第 4 行。移动端早就是这么做的（`CandidatePresentationPolicy.visibleIndices`），这里补上桌面端缺的那一半。
    const auto *picked = visible_page_candidate(current.at("candidates"),
                                                static_cast<size_t>(digit_key - '1'));
    if (picked) {
      const auto &id = picked->at("id");
      result = select(epoch, id.at("generation").get<uint64_t>(),
                      id.at("index").get<size_t>());
    } else {
      result = {
          {"handled", !current.at("editing_text").get<std::string>().empty()},
          {"commit", nullptr},
          {"diagnostic", nullptr},
          {"view", current}};
    }
  } else if (action.kind == KeyKind::Ignore) {
    result = {{"handled", false},
              {"commit", nullptr},
              {"diagnostic", nullptr},
              {"view", view()}};
  } else if (action.kind == KeyKind::Character) {
    const bool grouped = (packet.modifiers_down & PipeMetadata::GroupedPanelKey) != 0;
    if (grouped && modifiers != 0) throw std::invalid_argument("Modified grouped panel key");
    result = panel_character(session_, current, static_cast<uint8_t>(action.value), action.shift, grouped,
                             modifiers == 0 ? packet.keycode : 0);
  } else {
    if ((action.value == MSIME_BACKSPACE_SEGMENT || action.value == MSIME_MOVE_LEFT_SEGMENT ||
         action.value == MSIME_MOVE_RIGHT_SEGMENT) && current.at("editing_text").get<std::string>().empty() &&
        current.value("phrase_prefix", std::string{}).empty()) {
      result = {{"handled", false}, {"commit", nullptr}, {"diagnostic", nullptr}, {"view", current}};
      return {client_, epoch_, packet.request_id, false, std::move(result)};
    }
    // 不带修饰键的左右键在所有方案里都按字母移拼音光标（全拼、双拼也是，#11909），Shift/Ctrl+左右是分段命令、按音节移。与 TIP 自己的宿主会话发同样的命令（_HandleCompositionArrowKey）。
    // 横排候选的左右键和 End 在引擎里也会移动高亮（runtime 的 caret_edge_candidate_shortcut），和 navigate 一样不能停在隐藏的占位席位上。
    result = leave_hidden_seat(response(msime_client_command(session_, action.value)), current);
    // A reset discards the composition, as the TIP discards it from its own host session. Escape on a word whose first cancel only shows its raw keys again stops there, as the TIP does (scheme::CancelRestoresRaw); Escape in 整句改字 only leaves it and keeps the pinyin composing, as the TIP does too.
    if (action.kind == KeyKind::LocalReset &&
        !(packet.keycode == kVirtualKeyEscape &&
          (scheme::CancelRestoresRaw(static_cast<int>(result.at("view").value("scheme", 0u))) ||
           !current.value("conversion", std::string{}).empty())))
      result = cancel_again(std::move(result), MSIME_CANCEL);
    if (action.kind == KeyKind::CancelAndForward ||
        action.kind == KeyKind::LocalReset)
      result["handled"] = false;
  }
  return {client_, epoch_, packet.request_id,
          action.kind != KeyKind::LocalReset && action.kind != KeyKind::Ignore,
          std::move(result)};
}
KeyResult ServerSession::restore_raw(uint64_t epoch, uint64_t request,
                                     const std::string &raw) {
  check_active(epoch);
  if (!request || request == FANY_IME_NO_REQUEST_ID || raw.empty() ||
      raw.size() > 127 || raw.find('\0') != std::string::npos)
    throw std::invalid_argument("Invalid Windows segment restoration");
  nlohmann::json result;
  for (const unsigned char value : raw) {
    if (value < 0x21 || value > 0x7e)
      throw std::invalid_argument("Invalid Windows segment restoration text");
    result = response(msime_client_character(session_, value, false));
  }
  return {client_, epoch_, request, true, std::move(result)};
}
std::optional<NavigationResult>
ServerSession::navigate(const FanyImeNamedpipeData &packet, uint64_t epoch,
                        const NavigationBindings &bindings) {
  check_active(epoch);
  if (packet.client_id != client_ ||
      packet.event_type != FanyImePipeEventType::KeyEvent ||
      !packet.request_id || packet.request_id == FANY_IME_NO_REQUEST_ID ||
      packet.pinyin_length < 0 || packet.pinyin_length >= 128)
    throw std::invalid_argument("Invalid Windows navigation request");
  if (!input_enabled_)
    return std::nullopt;
  // Do not fetch a full snapshot for keys that cannot use these bindings.
  auto action = navigation_action(packet, bindings, false);
  if (!action)
    return std::nullopt;
  const auto current = view();
  if (current.at("editing_text").get<std::string>().empty())
    return std::nullopt;
  const int scheme = static_cast<int>(current.value("scheme", 0u));
  action = navigation_action(packet, bindings,
                             current.at("local_mode").get<std::string>() == "unicode",
                             scheme);
  if (!action)
    return std::nullopt;
  // 云的占位席位候选窗不画，高亮不能停在它上面（leave_hidden_seat）。
  auto result = action->command
                    ? leave_hidden_seat(response(msime_client_command(session_, *action->command)), current)
                    : nlohmann::json{{"handled", true},
                                     {"commit", nullptr},
                                     {"diagnostic", nullptr},
                                     {"view", current}};
  return NavigationResult{
      {client_, epoch_, packet.request_id, true, std::move(result)},
      action->reply};
}
nlohmann::json ServerSession::select(uint64_t epoch, uint64_t generation,
                                     size_t index) {
  check_active(epoch);
  if (!input_enabled_)
    throw std::logic_error("Candidate selection while input disabled");
  // Cloud suggestions are already complete results for their query. The
  // Windows server commits them as a whole and clears any shorter residual
  // pinyin instead of entering the ordinary partial-word creation path.
  bool completes_composition = false;
  const auto current = view();
  if (current.at("generation").get<uint64_t>() == generation) {
    for (const auto &candidate : current.at("candidates")) {
      const auto &id = candidate.at("id");
      if (id.at("generation").get<uint64_t>() == generation &&
          id.at("index").get<size_t>() == index) {
        completes_composition = candidate_finishes_composition(
            candidate.value("source", uint8_t{}));
        break;
      }
    }
  }
  return select_with(generation, index, completes_composition, nullptr);
}
nlohmann::json ServerSession::select_checked(uint64_t epoch, uint64_t generation,
                                              size_t index, const CandidateSelection &selection) {
  check_active(epoch);
  if (!input_enabled_)
    throw std::logic_error("Candidate selection while input disabled");
  return select_with(generation, index, candidate_finishes_composition(selection.source), &selection);
}
nlohmann::json ServerSession::all_candidates(uint64_t epoch) {
  check_active(epoch);
  return response(msime_client_all_candidates(session_));
}
nlohmann::json ServerSession::select_with(uint64_t generation, size_t index,
                                          bool completes_composition,
                                          const CandidateSelection *selection) {
  // 上屏后联想的行来源是 Generated（8），按来源会被当成「整段上屏、随后丢掉剩下的读音」；可联想没有读音，选中之后引擎已经接着出了下一代联想，再发 MSIME_CANCEL 会把它清掉，TIP 那边的宿主会话却还留着同一代，两边就对不上了。
  if (completes_composition && idle_prediction_view(view()))
    completes_composition = false;
  nlohmann::json result;
  {
    // 这几类候选整段送进文档，剩下的读音随后由下面的 MSIME_CANCEL 丢掉，选中的这一段不进 Server 的前缀。核心却只看到「上屏了、读音还剩」，按 HOST_HOLDS_PIECES 当作暂存的一段：不出上屏音，回复的 feedback 为 0，之后的 MSIME_CANCEL 又没有上屏，整段上屏就既不响也不画，还会用 0 把连击徽标清零。所以这次选词不带这一位，离开作用域时恢复，选词抛出也一样。
    std::optional<PiecesReachDocument> whole;
    if (completes_composition)
      whole.emplace(session_, commit_observe_only_);
    if (selection) {
      const auto select = selection->expanded ? msime_client_select_any_candidate_checked
                                              : msime_client_select_checked;
      result = response(select(session_, generation, index,
                        reinterpret_cast<const uint8_t *>(selection->text.data()),
                        selection->text.size(), selection->source), true);
    } else {
      result = response(msime_client_select(session_, generation, index));
    }
  }
  if (completes_composition && !result.is_null() && !result.at("commit").is_null()) {
    const auto cleared = response(msime_client_command(session_, MSIME_CANCEL));
    result["view"] = cleared.at("view");
  }
  return result;
}
nlohmann::json ServerSession::candidate_action(uint64_t epoch,
                                               uint64_t generation,
                                               size_t index,
                                               CandidateAction action,
                                               uint8_t position) {
  check_active(epoch);
  if (!input_enabled_)
    throw std::logic_error("Candidate action while input disabled");
  char *raw = nullptr;
  switch (action) {
  case CandidateAction::Pin:
    raw = msime_client_pin_candidate(session_, generation, index);
    break;
  case CandidateAction::Remove:
    raw = msime_client_remove_candidate(session_, generation, index);
    break;
  case CandidateAction::FixPosition:
    if (position < 1 || position > 5)
      throw std::invalid_argument("Candidate position outside 1-5");
    raw = msime_client_fix_candidate_position(session_, generation, index,
                                               position);
    break;
  case CandidateAction::ClearPosition:
    raw = msime_client_clear_candidate_position(session_, generation, index);
    break;
  case CandidateAction::Select:
    throw std::invalid_argument("Selection is not a candidate action");
  }
  auto result = response(raw);
  if (!result.at("commit").is_null())
    throw std::logic_error("Candidate action unexpectedly committed text");
  return result;
}
std::optional<std::string> ServerSession::online_query(uint64_t epoch) {
  check_active(epoch);
  try {
    const auto value = response(msime_client_online_query(session_));
    if (value.is_null() || !value.is_object())
      return std::nullopt;
    auto serialized = value.dump();
    if (serialized.empty() || serialized.size() > MSIME_ONLINE_QUERY_MAX_BYTES)
      return std::nullopt;
    return serialized;
  } catch (...) {
    // Cloud candidates are optional. A provider/query serialization failure
    // must not fail the input queue after Engine input has already advanced.
    return std::nullopt;
  }
}
std::optional<std::string> ServerSession::ai_request(uint64_t epoch,
                                                     const std::string &query) {
  check_active(epoch);
  if (query.empty() || query.size() > MSIME_ONLINE_QUERY_MAX_BYTES)
    return std::nullopt;
  try {
    const auto value = response(msime_client_ai_request_for_query(
        session_, reinterpret_cast<const uint8_t *>(query.data()),
        query.size()));
    if (value.is_null() || !value.is_object())
      return std::nullopt;
    const auto serialized = value.dump();
    if (serialized.empty() || serialized.size() > 131072)
      return std::nullopt;
    return serialized;
  } catch (...) {
    // AI is an optional provider. Invalid preferences or credentials must not
    // make an otherwise valid Engine reply fail.
    return std::nullopt;
  }
}
SettledRerankResult
ServerSession::rerank_settled(uint64_t epoch) {
  check_active(epoch);
  try {
    const bool polling = settled_token_ != 0;
    const auto value = response(polling
        ? msime_client_poll_settled_rerank(session_, settled_token_, settled_epoch_ == epoch)
        : msime_client_start_settled_rerank(session_));
    const auto status = value.at("status").get<std::string>();
    if (status == "pending") {
      settled_token_ = value.at("token").get<uint64_t>();
      if (!polling) settled_epoch_ = epoch;
      return {true, std::nullopt};
    }
    settled_token_ = 0;
    // 旧焦点或旧组字的评分只归还模型；下一轮再为当前组字启动，仍给新按键让路。
    const bool pending = status == "continue" || (polling && !value.value("current", false));
    if (value.contains("view") && value.at("view").is_object())
      return {pending, value.at("view")};
    return {pending, std::nullopt};
  } catch (...) {
    // 宿主 ABI 的错误不能中断输入；下次停顿仍可收回在途任务。
    return {};
  }
}
std::optional<nlohmann::json>
ServerSession::apply_cloud_response(uint64_t epoch, const std::string &query,
                                     const std::string &body) {
  check_active(epoch);
  if (query.empty() || query.size() > MSIME_ONLINE_QUERY_MAX_BYTES || body.empty() ||
      body.size() > 256 * 1024)
    return std::nullopt;
  try {
    const auto value = response(msime_client_apply_cloud_response(
        session_, reinterpret_cast<const uint8_t *>(query.data()),
        query.size(), reinterpret_cast<const uint8_t *>(body.data()),
        body.size()));
    if (!value.is_object() || !value.value("applied", false) ||
        !value.contains("view") || !value.at("view").is_object())
      return std::nullopt;
    return value.at("view");
  } catch (...) {
    // Malformed/stale provider data is a no-op, never a reason to stop input.
    return std::nullopt;
  }
}
std::optional<nlohmann::json>
ServerSession::apply_ai_candidates(uint64_t epoch, const std::string &query,
                                   const std::string &candidates) {
  check_active(epoch);
  if (query.empty() || query.size() > MSIME_ONLINE_QUERY_MAX_BYTES || candidates.empty() ||
      candidates.size() > 16384)
    return std::nullopt;
  try {
    // Source 1 is AI, so the candidates land in their own slot rather than
    // displacing the cloud ones.
    const auto value = response(msime_client_apply_online_candidates(
        session_, reinterpret_cast<const uint8_t *>(query.data()), query.size(),
        reinterpret_cast<const uint8_t *>(candidates.data()),
        candidates.size(), 1));
    if (!value.is_object() || !value.value("applied", false) ||
        !value.contains("view") || !value.at("view").is_object())
      return std::nullopt;
    return value.at("view");
  } catch (...) {
    // Optional provider data is a no-op, never a reason to stop input.
    return std::nullopt;
  }
}
std::optional<nlohmann::json>
ServerSession::resolve_ai_candidates(uint64_t epoch, const std::string &query) {
  check_active(epoch);
  if (query.empty() || query.size() > MSIME_ONLINE_QUERY_MAX_BYTES)
    return std::nullopt;
  try {
    const auto value = response(msime_client_resolve_online_candidates(
        session_, reinterpret_cast<const uint8_t *>(query.data()), query.size(),
        1));
    if (!value.is_object() || !value.value("applied", false) ||
        !value.contains("view") || !value.at("view").is_object())
      return std::nullopt;
    return value.at("view");
  } catch (...) {
    // 这一步只是告诉 Host API 没有回答，失败了也不因此停下输入。
    return std::nullopt;
  }
}
std::optional<std::string> ServerSession::translation_query(uint64_t epoch) {
  check_active(epoch);
  try {
    const auto value = response(msime_client_translation_query(session_));
    if (value.is_null() || !value.is_object())
      return std::nullopt;
    auto serialized = value.dump();
    if (serialized.empty() || serialized.size() > 65536)
      return std::nullopt;
    return serialized;
  } catch (...) {
    return std::nullopt;
  }
}
std::optional<nlohmann::json>
ServerSession::apply_translations(uint64_t epoch, uint64_t generation,
                                  const std::string &translations) {
  check_active(epoch);
  if (translations.empty() || translations.size() > 1024 * 1024)
    return std::nullopt;
  try {
    const auto value = response(msime_client_apply_translations(
        session_, generation, reinterpret_cast<const uint8_t *>(translations.data()),
        translations.size()));
    if (!value.is_object() || !value.value("applied", false) ||
        !value.contains("view") || !value.at("view").is_object())
      return std::nullopt;
    return value.at("view");
  } catch (...) {
    return std::nullopt;
  }
}
nlohmann::json ServerSession::update_preferences(uint64_t epoch,
                                                 const std::string &snapshot) {
  check_active(epoch);
  const auto document = nlohmann::json::parse(snapshot);
  const auto next_preferences = document.at("preferences");
  const bool cloud_changed = preferences_.value("cloud_candidates", true) !=
                             next_preferences.value("cloud_candidates", true);
  const auto previous_ai = preferences_.value("ai_assistant", nlohmann::json::object());
  const auto next_ai = next_preferences.value("ai_assistant", nlohmann::json::object());
  const bool ai_changed = previous_ai != next_ai;
  const bool translation_changed =
      translation_preferences_changed(preferences_, next_preferences);
  auto result = response(msime_client_update_preferences(
      session_, reinterpret_cast<const uint8_t *>(snapshot.data()),
      snapshot.size()));
  preferences_ = next_preferences;
  const auto clear_online = [&](uint8_t source) {
    auto cleared = response(msime_client_clear_online_candidates(session_, source));
    if (cleared.contains("view") && cleared.at("view").is_object())
      result["view"] = std::move(cleared.at("view"));
  };
  if (cloud_changed)
    clear_online(0);
  if (ai_changed)
    clear_online(1);
  traditional_output_ = next_preferences.value(
      "traditional_chinese_output", false);
  traditional_variant_ = preference_variant(next_preferences);
  if (translation_changed && result.contains("view") &&
      result.at("view").is_object() &&
      result.at("view").at("generation").is_number_unsigned()) {
    const auto empty = std::string("[]");
    auto cleared = response(msime_client_apply_translations(
        session_, result.at("view").at("generation").get<uint64_t>(),
        reinterpret_cast<const uint8_t *>(empty.data()), empty.size()));
    if (cleared.contains("view") && cleared.at("view").is_object())
      result["view"] = std::move(cleared.at("view"));
  }
  // 什么都没打开时共享库不启动播放器，也就没有记住先前的「激活」。这里再说一次，让焦点还在这个客户端时打开的音乐现在就开始放，而不是等到下一次焦点变化。
  if (lifecycle_active_)
    (void)msime_client_set_active(session_, true);
  refresh_typing_effect_settings();
  return result;
}
nlohmann::json ServerSession::page_candidate(uint64_t epoch, uint64_t session,
                                             uint64_t generation, bool previous,
                                             unsigned steps) {
  check_active(epoch);
  if (!input_enabled_ || session != session_ || !generation || steps == 0 ||
      steps > 9)
    throw std::invalid_argument("Invalid Windows candidate paging request");
  auto current = view();
  if (current.at("session").get<uint64_t>() != session ||
      current.at("generation").get<uint64_t>() != generation ||
      current.at("editing_text").get<std::string>().empty())
    throw std::invalid_argument("Stale Windows candidate paging request");
  const auto command = previous ? MSIME_PREVIOUS_PAGE : MSIME_NEXT_PAGE;
  nlohmann::json result = std::move(current);
  for (unsigned step = 0; step < steps; ++step) {
    result = response(msime_client_command(session_, command));
    if (!result.at("commit").is_null())
      throw std::logic_error("Candidate paging unexpectedly committed text");
  }
  return result;
}
nlohmann::json ServerSession::view() const {
  check_thread();
  return response(msime_client_view(session_));
}
uint32_t ServerSession::key(uint32_t key) {
  check_thread();
  return msime_client_key(session_, key);
}
void ServerSession::set_field_traits(uint32_t traits) {
  check_thread();
  if (traits == field_traits_)
    return;
  (void)msime_client_set_field_traits(session_, traits);
  field_traits_ = traits;
}
void ServerSession::set_caps_lock(bool enabled) {
  check_thread();
  if (enabled == caps_lock_)
    return;
  (void)response(msime_client_set_caps_lock(session_, enabled));
  caps_lock_ = enabled;
}
void ServerSession::confirm_field_traits_before_focus() {
  // 脚本运行时只在获得焦点之后字段属性经过确认时才把 focus_in 交给脚本：确认是获得焦点之前的一次 set_field_traits（值相同也算），或者获得焦点之后的第一个键。只靠后者的话，Windows 激活之后要等第一个键，focus_in 几乎永远到不了脚本；靠前者又不能去重，属性没变时就不会有这次调用。所以每次 msime_client_focus(true) 之前都原样再报一次。核心只在属性变了时发 traits_changed，多报一次不改变别的。
  (void)msime_client_set_field_traits(session_, field_traits_);
}
void ServerSession::set_commit_observe_only(bool observe_only) noexcept {
  // 错线程时 FFI 自己返回 0、什么都不改，这里不再抛出：清标志的一方在析构里调用。
  (void)msime_client_set_lifecycle(session_, lifecycle_flags(observe_only));
  commit_observe_only_ = observe_only;
}
uint32_t ServerSession::typing_effect(uint32_t event) {
  check_thread();
  return msime_client_typing_effect(session_, event);
}
void ServerSession::refresh_typing_effect_settings() {
  // A settings answer that cannot be read leaves the effect as the preferences alone describe it rather than failing the focus change or the preference update it follows.
  TypingEffectSettings settings;
  TypingEffectPalette palette;
  try {
    const auto value = response(msime_client_typing_effect_settings(session_));
    const auto intensity = value.value("intensity", 50.0);
    std::optional<uint32_t> duration;
    if (value.contains("duration_ms") && value.at("duration_ms").is_number())
      duration = static_cast<uint32_t>((std::max)(0.0, value.at("duration_ms").get<double>()));
    std::optional<uint32_t> color;
    if (value.contains("colors") && value.at("colors").is_array() && !value.at("colors").empty() &&
        value.at("colors").front().is_string())
      color = typing_effect_rgb(value.at("colors").front().get<std::string>());
    settings = resolve_typing_effect_settings(static_cast<uint32_t>((std::max)(0.0, intensity)), duration, color);
    // 火花轮流取的颜色：读得懂的 #RRGGBB 按顺序留下，读不懂的跳过，和 macOS 的 applySettings: 一样。
    uint32_t colors[typing_effect_max_colors] = {};
    size_t count = 0;
    if (value.contains("colors") && value.at("colors").is_array())
      for (const auto &entry : value.at("colors"))
        if (count < typing_effect_max_colors && entry.is_string())
          if (const auto rgb = typing_effect_rgb(entry.get<std::string>()))
            colors[count++] = *rgb;
    std::optional<uint32_t> particles;
    if (value.contains("particles") && value.at("particles").is_number())
      // 先夹到 0-64 再换成整数：超出 uint32_t 的浮点数直接转换是未定义行为。
      particles = static_cast<uint32_t>((std::min)(static_cast<double>(typing_effect_max_particles),
                                                   (std::max)(0.0, value.at("particles").get<double>())));
    palette = resolve_typing_effect_palette(colors, count, particles);
  } catch (...) {
    settings = TypingEffectSettings{};
    palette = TypingEffectPalette{};
  }
  typing_effect_settings_ = settings;
  typing_effect_palette_ = palette;
}
void ServerSession::set_active(bool active) {
  check_thread();
  (void)msime_client_set_active(session_, active);
  lifecycle_active_ = active;
}
KeyResult ServerSession::punctuation(const FanyImeNamedpipeData &packet,
                                     uint64_t epoch) {
  check_active(epoch);
  const auto action = translate_key(packet);
  if (packet.client_id != client_ ||
      packet.event_type != FanyImePipeEventType::KeyEvent ||
      !packet.request_id || packet.request_id == FANY_IME_NO_REQUEST_ID ||
      packet.pinyin_length < 0 || packet.pinyin_length >= 128 ||
      action.kind != KeyKind::Character)
    throw std::invalid_argument("Invalid Windows punctuation request");
  if (!input_enabled_)
    return key(packet, epoch);
  // 数字键盘的算术键、小数点和 '/' 结束当前组字（包括只有暂存词段），再追加原样 ASCII 标记；空闲时沿用普通标点。
  const char literal = literal_candidate_punctuation(packet);
  if (literal && (!view().at("editing_text").get<std::string>().empty() ||
                  !view().value("phrase_prefix", std::string{}).empty()))
    return {client_, epoch_, packet.request_id, true,
            response(msime_client_punctuation_ascii(
                session_, static_cast<uint8_t>(literal)))};
  auto result = response(
      msime_client_punctuation(session_, static_cast<uint8_t>(action.value)));
  return {client_, epoch_, packet.request_id, true, std::move(result)};
}
std::optional<WordCharacterResult>
ServerSession::word_character(const FanyImeNamedpipeData &packet,
                              uint64_t epoch, WordCharacterBinding binding) {
  check_active(epoch);
  const auto edge = word_character_edge(packet, binding);
  if (!edge)
    return std::nullopt;
  if (packet.client_id != client_ || !packet.request_id ||
      packet.request_id == FANY_IME_NO_REQUEST_ID || packet.pinyin_length < 0 ||
      packet.pinyin_length >= 128)
    throw std::invalid_argument("Invalid word-to-character request");
  if (!input_enabled_)
    return std::nullopt;
  const auto current = view();
  // 不论汉字列表是否打开，韩文的 '-'、'='、'[' 和 ']' 都是标点：引擎关闭列表，把韩文连同标点写出，和其他宿主一样，而不是取单个汉字的首尾字。注音、越南文和藏文同样在 TIP 自己的宿主会话里组字，所以也不取首尾字。
  // A key the Engine spells in its current state (V mode's '-') is input, as `edit_kind` routes it; taking it here first would commit the highlighted row instead.
  if (current.at("local_mode") == "unknown" ||
      current.at("editing_text").get<std::string>().empty() ||
      scheme::AlwaysInlinePreedit(static_cast<int>(current.value("scheme", 0u))) ||
      !current.value("conversion", std::string{}).empty() ||
      spelled_by_engine(current.value("spelling_symbols", std::string{}),
                        static_cast<uint32_t>(packet.wch)) ||
      !word_character_edge(packet, binding, current.value("scheme", 0u) == 3u))
    return std::nullopt;
  std::string fallback;
  for (const auto &candidate : current.at("candidates")) {
    if (!candidate.at("highlighted").get<bool>())
      continue;
    fallback = candidate.at("text").get<std::string>();
    const auto &id = candidate.at("id");
    auto selected = response(
        msime_client_select_edge(session_, id.at("generation").get<uint64_t>(),
                                 id.at("index").get<size_t>(), *edge));
    if (selected.at("handled").get<bool>())
      return WordCharacterResult{
          {client_, epoch_, packet.request_id, true, std::move(selected)},
          true};
    break;
  }
  if (const auto character = extract_han_character(
          fallback, *edge == MSIME_FIRST_HAN ? HanCharacterEdge::First
                                             : HanCharacterEdge::Last))
    fallback = *character;
  // Legacy Normal delegates smart punctuation to TSF. Do not finish remaining
  // segments or translate punctuation here; only the highlighted text is sent.
  // 这段文字由宿主合成、写进文档，引擎只丢弃组字：命令 19 对会话同 MSIME_CANCEL，生命周期里组字的结束原因记成 HostCommit。它不是核心的上屏事件，所以不出上屏音。
  auto cancelled = response(msime_client_command(session_, MSIME_CANCEL_AFTER_HOST_COMMIT));
  if (!cancelled.at("commit").is_null() ||
      !cancelled.at("view").at("editing_text").get<std::string>().empty())
    throw std::logic_error("Engine did not cancel word-to-character fallback");
  cancelled["handled"] = true;
  cancelled["commit"] = fallback;
  // 核心给这次丢弃组字的派发写的 feedback 是「没有上屏」的特效（0），挂在合成的上屏上会被当成一次上屏去画，把连击徽标清零。
  cancelled.erase("feedback");
  return WordCharacterResult{
      {client_, epoch_, packet.request_id, true, std::move(cancelled)}, false};
}
} // namespace msime::windows
