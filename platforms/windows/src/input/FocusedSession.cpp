#include "FocusedSession.h"
#include "ipc_negotiation.h"
#include "../../../common/HostApiString.h"
#include "FloatingToolbarVisibilityPolicy.h"
#include "InputSchemeTraits.h"
#include "KeySoundPolicy.h"
#include "LifecyclePolicy.h"
#include "PredictionPolicy.h"
#include "TypingEffectPolicy.h"
#include "TypingEffectSignal.h"
#include "SkinTypingStatistics.h"
#include "../voice/VoiceTypingStatistics.h"
#include <ctime>
#include <memory>
#include <stdexcept>
#include <thread>
#include <utility>
#include "FullscreenForeground.h"

namespace msime::windows {
std::string
FocusedSession::typing_statistics_directory(const std::string &options) {
  try {
    return nlohmann::json::parse(options).value("preferences_directory",
                                                std::string{});
  } catch (...) {
    // Statistics are optional. A configuration this session already accepted
    // must not be re-litigated here.
    return {};
  }
}
namespace {
// Off the calling thread: the shared store takes a file lock, and neither a commit nor a pipe listener may wait on statistics. Detached like the other hosts do; the request is a self-contained copy, so nothing here outlives it.
void submit_typing_statistics_request(std::string request) {
  try {
    std::thread([payload = std::move(request)] {
      try {
        if (auto *raw = msime_client_typing_statistics(
                reinterpret_cast<const uint8_t *>(payload.data()),
                payload.size()))
          msime::host_api::discard_string(raw);
      } catch (...) {
        // Best effort; text commitment has already happened.
      }
    }).detach();
  } catch (...) {
    // Thread exhaustion drops the record rather than the keystroke.
  }
}
} // namespace
void record_typing_statistics_async(const std::string &directory,
                                    const std::string &text,
                                    TypingSource source, bool quiet) {
  if (directory.empty())
    return;
  const auto local = local_time_parts(std::time(nullptr));
  if (!local)
    return;
  auto request = typing_statistics_record_request(
      directory, text, source, local->day, local->hour, quiet);
  if (request.empty())
    return;
  submit_typing_statistics_request(std::move(request));
}
void record_typing_keys_async(const std::string &directory,
                              const std::string &day,
                              const std::map<std::string, uint64_t> &keys,
                              std::string_view source) {
  auto request = typing_statistics_record_keys_request(directory, day, keys, source);
  if (request.empty())
    return;
  submit_typing_statistics_request(std::move(request));
}
void record_voice_duration_async(const std::string &directory, uint64_t milliseconds) {
  const auto local = local_time_parts(std::time(nullptr));
  if (!local)
    return;
  auto request = typing_statistics_record_voice_request(directory, local->day, milliseconds);
  if (!request.empty())
    submit_typing_statistics_request(std::move(request));
}
void record_skin_statistics_async(const std::string &directory, const std::string &id) {
  auto request = typing_statistics_record_skin_request(directory, id);
  if (!request.empty())
    submit_typing_statistics_request(std::move(request));
}
std::optional<FocusedSession::Commit> FocusedSession::pending_commit() const {
  if (!composer_ || !composer_->has_pending())
    return std::nullopt;
  const auto &reply = composer_->pending();
  if (!reply.committed_text || reply.committed_text->empty())
    return std::nullopt;
  return Commit{*reply.committed_text,
                resolve_typing_source_from_transition(reply.source.transition),
                transition_counts_as_typing(reply.source.transition)};
}
void FocusedSession::record_commit(const std::optional<Commit> &delivered) {
  if (!delivered || !delivered->typing)
    return;
  if (statistics_) {
    statistics_(delivered->text, delivered->source);
    return;
  }
  // 里程碑的成就音和上屏音守同一条规则：全屏应用在前台、或在密码框里时不响。用的是这次上屏之前报给核心的字段属性。
  const bool quiet = (session_.field_traits() & (MSIME_TRAIT_FULLSCREEN | MSIME_TRAIT_SECURE)) != 0;
  record_typing_statistics_async(statistics_directory_, delivered->text,
                                 delivered->source, quiet);
}
void FocusedSession::check_thread() const {
  if (std::this_thread::get_id() != thread_)
    throw std::logic_error("Wrong focused session thread");
}
bool FocusedSession::prepared(const FocusLease &lease) const {
  return lease_ && composer_ && lease_->epoch == lease.epoch &&
         lease_->token == lease.token &&
         same_ticket(lease_->transport, lease.transport);
}
void FocusedSession::attach_online_query(
    const FocusLease &lease, std::optional<PendingReply> &reply) {
  if (reply) {
    reply->online_query = session_.online_query(lease.epoch);
    reply->translation_query = session_.translation_query(lease.epoch);
  }
}

std::optional<std::string> FocusedSession::ai_request(
    const FocusLease &lease, const std::string &query) {
  check_thread();
  if (!prepared(lease) || query.empty())
    return std::nullopt;
  std::optional<std::string> result;
  gate_.with_active(lease, [&] {
    try {
      result = session_.ai_request(lease.epoch, query);
    } catch (...) {
      result.reset();
    }
  });
  return result;
}
std::optional<nlohmann::json>
FocusedSession::dedicated_english(const FocusLease &lease, bool exit) {
  check_thread();
  if (!prepared(lease) || composer_->has_pending())
    return std::nullopt;
  std::optional<nlohmann::json> result;
  gate_.with_active(lease, [&] {
    result = session_.dedicated_english(lease.epoch, exit);
    if (exit) composer_->cancel();
  });
  return result;
}
std::optional<nlohmann::json>
FocusedSession::set_dedicated_english(const FocusLease &lease, bool enabled) {
  check_thread();
  if (!prepared(lease) || composer_->has_pending())
    return std::nullopt;
  std::optional<nlohmann::json> result;
  gate_.with_active(lease, [&] {
    const auto current = session_.view();
    // 托盘点击不经过 TIP：组字时切换会让 Engine 丢掉组字，而 TIP 手里的组字还留在编辑器里，两边从此对不上。所以只在没有组字、没有候选时切换，组字中的点击什么也不做。
    if (!current.at("editing_text").get<std::string>().empty() ||
        (!current.at("candidates").empty() && !idle_prediction_view(current)))
      return;
    const bool changed = current.at("dedicated_english").get<bool>() != enabled;
    result = session_.set_dedicated_english(lease.epoch, enabled);
    // 切换后回复合成器记下的前缀和译文页属于旧模式，一并作废。
    if (changed) composer_->cancel();
  });
  return result;
}
bool FocusedSession::prepare(const FocusLease &lease) {
  check_thread();
  if (lease.transport.client != client_)
    return false;
  try {
    return gate_.with_pending(lease, [&] {
      if (prepared(lease))
        return;
      if (composer_)
        composer_->cancel();
      preferences_retry_.reset();
      continuation_hide_.clear();
      late_hide_eligible_ = false;
      // 先算好此刻的字段属性再获得焦点：activate 在 msime_client_focus(true) 之前把它原样再报一次，脚本运行时据此确认属性、把 focus_in 交给脚本。激活的会话随后成为背景音乐的所有者，放不放也看这时的属性，密码框和全屏前台都不放。
      refresh_field_traits();
      session_.activate(lease.epoch);
      composer_.emplace(client_, lease.epoch, true,
                        (lease.transport.capabilities & FanyImeProtocol::QuickPhraseCursor) != 0);
      lease_ = lease;
      session_.set_active(true);
    });
  } catch (...) {
    gate_.deactivate(lease);
    composer_.reset();
    lease_.reset();
    throw;
  }
}
std::optional<PendingReply>
FocusedSession::key(const FocusLease &lease, const FanyImeNamedpipeData &packet,
                    ReplyPath path, bool uiless,
                    std::optional<std::string> local_text) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<PendingReply> result;
  gate_.with_active(lease, [&] {
    result = composer_->dispatch(session_, packet, lease.epoch, path, uiless,
                                 std::move(local_text));
    late_hide_eligible_ = result && result->host_navigation.has_value();
    publish_commit_feedback(result);
    attach_online_query(lease, result);
  });
  return result;
}
std::optional<PendingReply> FocusedSession::edit(const FocusLease &lease,
    const FanyImeNamedpipeData &packet, TsfPreeditStyle style) {
  check_thread();
  if (!prepared(lease)) return std::nullopt;
  std::optional<PendingReply> result;
  gate_.with_active(lease, [&] {
    result = composer_->edit(session_, packet, lease.epoch, style);
    publish_commit_feedback(result);
    attach_online_query(lease, result);
  });
  return result;
}
std::optional<PendingReply> FocusedSession::basic_key(
    const FocusLease &lease, const FanyImeNamedpipeData &packet,
    TsfPreeditStyle style, std::optional<std::string> local_text) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<PendingReply> result;
  gate_.with_active(lease, [&] {
    result = composer_->basic_key(session_, packet, lease.epoch, style,
                                  std::move(local_text));
    publish_commit_feedback(result);
    attach_online_query(lease, result);
  });
  return result;
}
std::optional<PendingReply> FocusedSession::toggle_character_set(
    const FocusLease &lease, const FanyImeNamedpipeData &packet, bool enabled,
    const std::function<bool(bool)> &persist) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<PendingReply> result;
  gate_.with_active(lease, [&] {
    result = composer_->toggle_character_set(session_, packet, lease.epoch,
                                              enabled, persist);
    attach_online_query(lease, result);
  });
  return result;
}
std::optional<PendingReply> FocusedSession::toggle_japanese(
    const FocusLease &lease, const FanyImeNamedpipeData &packet, bool enabled,
    const std::function<bool()> &persist, bool follows_input_mode) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<PendingReply> result;
  gate_.with_active(lease, [&] {
    result = composer_->toggle_japanese(session_, packet, lease.epoch, enabled,
                                        persist, follows_input_mode);
    attach_online_query(lease, result);
  });
  return result;
}
std::optional<PendingReply>
FocusedSession::navigate(const FocusLease &lease,
                         const FanyImeNamedpipeData &packet,
                         const NavigationBindings &bindings) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<PendingReply> result;
  gate_.with_active(lease, [&] {
    result = composer_->navigate(session_, packet, lease.epoch, bindings);
    late_hide_eligible_ = result && result->host_navigation.has_value();
    publish_commit_feedback(result);
    attach_online_query(lease, result);
  });
  return result;
}
bool FocusedSession::confirm(const FocusLease &lease, uint64_t request) {
  check_thread();
  if (!prepared(lease))
    return false;
  // Read before the acknowledgement, which clears the pending reply, and
  // recorded only if it went through: a throw leaves the commit unconfirmed,
  // and an unconfirmed commit is not in the document.
  const auto delivered = pending_commit();
  const bool auto_commit = composer_->pending().worker.has_value();
  const bool confirmed = gate_.with_active(lease, [&] {
    composer_->confirm_delivery(client_, lease.epoch, request);
    if (preferences_retry_) {
      session_.update_preferences(lease.epoch, preferences_retry_->dump());
      preferences_retry_.reset();
    }
  });
  if (confirmed) {
    if (auto_commit)
      continuation_hide_.arm(ContinuationHide::Clock::now());
    record_commit(delivered);
  }
  return confirmed;
}
std::optional<PendingReply>
FocusedSession::select_candidate(const FocusLease &lease, uint64_t session,
                                 uint64_t generation, size_t index,
                                 uint64_t translation_page,
                                 const CandidateSelection &selection,
                                 bool server_uiless) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<PendingReply> result;
  gate_.with_active(lease, [&] {
    // 指针点选开启新的一轮：先报 MSIME_KEY_POINTER，不出声、不画。
    (void)session_.key(MSIME_KEY_POINTER);
    result = composer_->select_candidate(session_, session, generation, index,
                                         translation_page, selection,
        (lease.transport.capabilities & FanyImeProtocol::CandidateContinuation) != 0,
        server_uiless);
    publish_commit_feedback(result);
    attach_online_query(lease, result);
  });
  return result;
}
std::optional<CandidateExpansionFetch>
FocusedSession::expanded_candidates(const FocusLease &lease) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<CandidateExpansionFetch> result;
  gate_.with_active(lease, [&] {
    // 回复还没确认送达时不动引擎的代次：送达确认和随后的选词都按那一代核对。释义页上的是义项，不是 Engine 的列表。
    if (composer_->has_pending() || composer_->translation_page() != 0 ||
        !session_.input_enabled())
      return;
    const auto current = session_.view();
    if (!current.at("focused").get<bool>() ||
        current.at("editing_text").get<std::string>().empty() ||
        current.at("candidates").empty() ||
        scheme::KeyboardOnlyCandidateList(static_cast<int>(current.value("scheme", 0u))))
      return;
    CandidateExpansionFetch fetch;
    fetch.snapshot = session_.all_candidates(lease.epoch);
    if (fetch.snapshot.at("generation") != current.at("generation"))
      fetch.view = session_.view();
    result = std::move(fetch);
  });
  return result;
}
std::optional<nlohmann::json>
FocusedSession::candidate_action(const FocusLease &lease, uint64_t session,
                                 uint64_t generation, size_t index,
                                 CandidateAction action, uint8_t position) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<nlohmann::json> result;
  gate_.with_active(lease, [&] {
    // 释义页打开时 Engine 的列表还在底下、同 session 同 generation：这时的动作不管点的是哪一行，都会落到 Engine 同一序号的候选上，而用户看到的是释义。
    if (composer_->has_pending() || composer_->translation_page() != 0)
      return;
    const auto current = session_.view();
    if (current.at("session").get<uint64_t>() != session ||
        current.at("generation").get<uint64_t>() != generation ||
        !current.at("focused").get<bool>())
      return;
    bool found = false;
    for (const auto &candidate : current.at("candidates")) {
      const auto &id = candidate.at("id");
      if (id.at("session").get<uint64_t>() == session &&
          id.at("generation").get<uint64_t>() == generation &&
          id.at("index").get<size_t>() == index) {
        found = true;
        break;
      }
    }
    if (found)
      result = session_.candidate_action(lease.epoch, generation, index,
                                         action, position);
  });
  return result;
}
std::optional<nlohmann::json>
FocusedSession::page_candidate(const FocusLease &lease, uint64_t session,
                               uint64_t generation, bool previous,
                               unsigned steps) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<nlohmann::json> result;
  gate_.with_active(lease, [&] {
    // 释义页打开时翻页不起作用，和方向键、翻页键在释义页上一样（ReplyComposer::translation_page_key）：翻的会是底下的 Engine 列表，候选窗换成它的下一页，释义页却还开着，数字键上屏的仍是看不见的义项。
    if (composer_->has_pending() || composer_->translation_page() != 0)
      return;
    const auto current = session_.view();
    if (!current.at("focused").get<bool>() ||
        current.at("session").get<uint64_t>() != session ||
        current.at("generation").get<uint64_t>() != generation)
      return;
    // A page turned here would leave the list the TIP drives from its own host session on another page.
    if (scheme::KeyboardOnlyCandidateList(static_cast<int>(current.value("scheme", 0u))))
      return;
    // 指针翻页同样开启新的一轮。
    (void)session_.key(MSIME_KEY_POINTER);
    result = session_.page_candidate(lease.epoch, session, generation,
                                     previous, steps);
  });
  return result;
}
bool FocusedSession::confirm_ui(const FocusLease &lease, uint64_t generation) {
  check_thread();
  if (!prepared(lease))
    return false;
  const auto delivered = pending_commit();
  const bool confirmed = gate_.with_active(lease, [&] {
    composer_->confirm_ui_delivery(client_, lease.epoch, generation);
    if (preferences_retry_) {
      session_.update_preferences(lease.epoch, preferences_retry_->dump());
      preferences_retry_.reset();
    }
  });
  if (confirmed)
    record_commit(delivered);
  return confirmed;
}
std::optional<PendingReply> FocusedSession::pending(const FocusLease &lease) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<PendingReply> result;
  gate_.with_active(lease, [&] {
    if (composer_->has_pending())
      result = composer_->pending();
  });
  return result;
}
bool FocusedSession::set_input_enabled(const FocusLease &lease, bool enabled) {
  check_thread();
  if (!prepared(lease))
    return false;
  return gate_.with_active(lease, [&] {
    if (composer_->has_pending())
      throw std::logic_error("Input mode changed before reply delivery");
    session_.set_input_enabled(lease.epoch, enabled);
    if (!enabled)
      composer_->cancel();
  });
}
bool FocusedSession::set_chinese_punctuation(const FocusLease &lease, bool enabled) {
  check_thread();
  if (!prepared(lease))
    return false;
  return gate_.with_active(lease, [&] {
    if (composer_->has_pending())
      throw std::logic_error("Punctuation mode changed before reply delivery");
    session_.set_chinese_punctuation(lease.epoch, enabled);
  });
}
bool FocusedSession::set_character_width(const FocusLease &lease, bool fullwidth) {
  check_thread();
  if (!prepared(lease))
    return false;
  return gate_.with_active(lease, [&] {
    if (composer_->has_pending())
      throw std::logic_error("Character width changed before reply delivery");
    session_.set_character_width(lease.epoch, fullwidth);
  });
}
bool FocusedSession::balance_paired_punctuation(const FocusLease &lease,
                                                uint8_t opening) {
  check_thread();
  if (!prepared(lease))
    return false;
  return gate_.with_active(lease, [&] {
    session_.balance_paired_punctuation(lease.epoch, opening);
  });
}
bool FocusedSession::cancel_composition(const FocusLease &lease) {
  check_thread();
  if (!prepared(lease))
    return false;
  return gate_.with_active(lease, [&] {
    if (composer_->has_pending())
      throw std::logic_error("Composition cancelled before reply delivery");
    session_.cancel_composition(lease.epoch);
    composer_->cancel();
    continuation_hide_.clear();
    late_hide_eligible_ = false;
  });
}
HideCandidateDisposition
FocusedSession::hide_candidate(const FocusLease &lease, bool late) {
  check_thread();
  if (!prepared(lease))
    return HideCandidateDisposition::Rejected;
  HideCandidateDisposition disposition = HideCandidateDisposition::Rejected;
  gate_.with_active(lease, [&] {
    if (composer_->has_pending())
      throw std::logic_error("Composition hidden before reply delivery");
    const auto current = session_.view();
    // 方向键等候选导航会先确认 Engine 的新视图，TIP 随后才补发旧的隐藏通知。
    // 这类通知已经由 SessionPump 标记为延迟，不能把刚确认的组字一起取消。
    if (late && late_hide_eligible_ &&
        !current.at("editing_text").get<std::string>().empty()) {
      late_hide_eligible_ = false;
      disposition = HideCandidateDisposition::Late;
      return;
    }
    late_hide_eligible_ = false;
    if (continuation_hide_.consume(ContinuationHide::Clock::now()) &&
        !current.at("editing_text").get<std::string>().empty()) {
      disposition = HideCandidateDisposition::Suppressed;
      return;
    }
    // 上屏后联想没有组字。上屏那一下 TIP 结束组字时总会发一个隐藏，它比 TIP 在光标处显示联想的 Show 先到；这时取消会把刚出来的联想清掉。TIP 为这一代发过 Show 之后的隐藏才是关闭联想。
    if (idle_prediction_view(current) &&
        current.at("generation").get<uint64_t>() != shown_prediction_generation_) {
      disposition = HideCandidateDisposition::PredictionKept;
      return;
    }
    shown_prediction_generation_ = 0;
    session_.cancel_composition(lease.epoch);
    composer_->cancel();
    disposition = HideCandidateDisposition::Cancelled;
  });
  return disposition;
}
void FocusedSession::show_candidate(const FocusLease &lease) {
  check_thread();
  if (!prepared(lease))
    return;
  gate_.with_active(lease, [&] {
    const auto current = session_.view();
    if (idle_prediction_view(current))
      shown_prediction_generation_ = current.at("generation").get<uint64_t>();
  });
}
bool FocusedSession::reset_cache() {
  check_thread();
  try {
    session_.reset_cache();
    return true;
  } catch (...) {
    return false;
  }
}
bool FocusedSession::cancel(const FocusLease &lease) {
  check_thread();
  if (!prepared(lease))
    return false;
  // This can be cleanup for a previous owner; don't invalidate a new lease.
  gate_.deactivate(lease);
  composer_->cancel();
  preferences_retry_.reset();
  continuation_hide_.clear();
  late_hide_eligible_ = false;
  session_.set_active(false);
  session_.deactivate(lease.epoch);
  composer_.reset();
  lease_.reset();
  return true;
}
bool FocusedSession::cancel_focus_token(uint64_t token) {
  check_thread();
  if (!token)
    return false;
  // Not focused, or focused under a later token: the session the DLL named is
  // already gone, so there is nothing left to tear down.
  if (!lease_ || lease_->token != token)
    return true;
  return cancel(*lease_);
}
SettledRerankResult
FocusedSession::rerank_settled(const FocusLease &lease) {
  check_thread();
  if (!prepared(lease))
    return {};
  SettledRerankResult result;
  gate_.with_active(lease, [&] {
    if (composer_->has_pending()) result.pending = true;
    // 释义页沿用底层列表的代次；页面关闭前既不启动评分，也不接收在途评分。
    else if (composer_->translation_page() == 0)
      result = session_.rerank_settled(lease.epoch);
  });
  return result;
}
std::optional<nlohmann::json>
FocusedSession::apply_cloud_response(const FocusLease &lease,
                                     const std::string &query,
                                     const std::string &body) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<nlohmann::json> result;
  gate_.with_active(lease, [&] {
    result = session_.apply_cloud_response(lease.epoch, query, body);
  });
  return result;
}
std::optional<nlohmann::json>
FocusedSession::apply_ai_candidates(const FocusLease &lease,
                                    const std::string &query,
                                    const std::string &candidates) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<nlohmann::json> result;
  gate_.with_active(lease, [&] {
    result = session_.apply_ai_candidates(lease.epoch, query, candidates);
  });
  return result;
}
std::optional<nlohmann::json>
FocusedSession::resolve_ai_candidates(const FocusLease &lease,
                                      const std::string &query) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<nlohmann::json> result;
  gate_.with_active(lease, [&] {
    result = session_.resolve_ai_candidates(lease.epoch, query);
  });
  return result;
}
std::optional<std::string>
FocusedSession::translation_query(const FocusLease &lease) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<std::string> result;
  gate_.with_active(lease, [&] { result = session_.translation_query(lease.epoch); });
  return result;
}
std::optional<nlohmann::json>
FocusedSession::apply_translations(const FocusLease &lease, uint64_t generation,
                                   const std::string &translations) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<nlohmann::json> result;
  gate_.with_active(lease, [&] {
    result = session_.apply_translations(lease.epoch, generation, translations);
  });
  return result;
}
std::optional<nlohmann::json>
FocusedSession::update_preferences(const FocusLease &lease,
                                   const std::string &snapshot) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<nlohmann::json> result;
  gate_.with_active(lease, [&] {
    if (!composer_->has_pending())
      result = session_.update_preferences(lease.epoch, snapshot);
  });
  return result;
}
bool FocusedSession::queue_current_preferences(const std::string &snapshot) {
  check_thread();
  return lease_ && queue_preferences(*lease_, snapshot);
}
bool FocusedSession::queue_preferences(const FocusLease &lease,
                                       const std::string &snapshot) {
  check_thread();
  if (!prepared(lease))
    return false;
  return gate_.with_active(lease, [&] {
    if (snapshot.empty() || snapshot.size() > 1048576)
      throw std::invalid_argument("Invalid preferences snapshot size");
    auto document = nlohmann::json::parse(snapshot);
    if (!document.is_object() || !document.contains("revision") ||
        !document.at("revision").is_number_unsigned() ||
        document.value("format_version", 0) != 1 ||
        !document.contains("preferences") ||
        !document.at("preferences").is_object())
      throw std::invalid_argument("Invalid preferences snapshot envelope");
    if (preferences_retry_) {
      const auto revision = document.at("revision").get<uint64_t>();
      const auto previous = preferences_retry_->at("revision").get<uint64_t>();
      if (revision < previous ||
          (revision == previous && document != *preferences_retry_))
        throw std::invalid_argument("Stale or conflicting queued preferences");
    }
    if (composer_->has_pending())
      preferences_retry_ = std::move(document);
    else {
      session_.update_preferences(lease.epoch, snapshot);
      preferences_retry_.reset();
    }
  });
}
std::optional<PendingReply> FocusedSession::configured_key(
    const FocusLease &lease, const FanyImeNamedpipeData &packet,
    TsfPreeditStyle style, const NavigationBindings &bindings,
    std::optional<std::string> local_text, WordCharacterBinding word_binding) {
  check_thread();
  if (!prepared(lease))
    return std::nullopt;
  std::optional<PendingReply> result;
  gate_.with_active(lease, [&] {
    // 不论输入法收不收这个键（英文模式也算），都是用户在打字：空闲隐藏的工具栏据此回来。
    ServerKeyActivity::instance().note();
    // 生命周期的一轮从这个键开始，排在引擎处理之前：先比较一次字段属性，变了先报；再报按键，核心出按键音、算按键特效，候选窗在界面线程上画，这里只发布打包好的值。英文模式下 Server 只回答按键、不接手，不报；快捷键组合和单独的修饰键没有按键类别，也不报。
    refresh_field_traits();
    if (session_.input_enabled())
      if (const auto key_class = key_sound_class(packet))
        publish_typing_effect(session_.key(
            lifecycle_key(*key_class, (packet.modifiers_down & PipeMetadata::AutoRepeat) != 0)));
    {
      // TIP 已经从自己的宿主会话把这次的上屏写进文档（韩文、注音、越南文、藏文，整句改字）：这次派发的上屏只能观察。本地回车（ReplyPath::LocalCommit）要等路由选定才知道，由 ReplyComposer::dispatch 自己打开。上屏音只来自 Server 这一个会话的核心，TIP 的会话不选择加入，所以同一次上屏不会响两遍。
      const CommitObserveOnly observe(session_, session_.input_enabled() && tip_writes_commits(session_.view()));
      result = composer_->configured_key(session_, packet, lease.epoch, style,
                                         bindings, std::move(local_text),
                                         word_binding);
      late_hide_eligible_ = result && result->host_navigation.has_value();
    }
    // 上屏音在派发时已经由核心出过，这里只画上屏特效；之后才构建在线查询，不给它们添延迟。
    publish_commit_feedback(result);
    attach_online_query(lease, result);
  });
  return result;
}
void FocusedSession::refresh_field_traits() {
  // 真正全屏时向核心报告 FULLSCREEN，静音同时保留打字特效和连击。
  const bool mute_audio = fullscreen_check_ ? fullscreen_check_() : foreground_mutes_typing_audio(GetForegroundWindow());
  session_.set_field_traits(server_field_traits(tip_field_traits_, mute_audio));
}
void FocusedSession::set_field_traits(uint32_t traits) {
  check_thread();
  tip_field_traits_ = traits & FanyImeFieldTraits::Reported;
  refresh_field_traits();
}
void FocusedSession::set_caps_lock(bool enabled) {
  check_thread();
  session_.set_caps_lock(enabled);
}
void FocusedSession::publish_typing_effect(uint32_t packed) {
  publish_typing_effect_settings();
  TypingEffectSignal::instance().publish(packed);
}
void FocusedSession::publish_commit_feedback(const std::optional<PendingReply> &reply) {
  if (!reply)
    return;
  // 部分选词那一段还留在前缀里、没进文档（committed_text 为空），核心在 HOST_HOLDS_PIECES 下也不为它出声，这里同样不画，否则那次回复里为 0 的特效会把连击徽标清零；整段送出的那次再画。
  if (!reply->committed_text)
    return;
  // 上屏不计连击，只报告当前状态；打上上屏标记，界面线程画加倍的火花和更长的闪光。
  if (const auto effect = commit_feedback(reply->source.transition))
    publish_typing_effect(typing_effect_mark_commit(*effect));
}
void FocusedSession::publish_typing_effect_settings() {
  TypingEffectSignal::instance().publish_settings(pack_typing_effect_settings(session_.typing_effect_settings()));
  TypingEffectSignal::instance().publish_palette(session_.typing_effect_palette());
}
bool FocusedSession::passthrough_key(uint64_t token, uint32_t key_class) {
  check_thread();
  // 只认此刻持有焦点的那次激活：令牌对不上的是已经离开的会话，或者别的线程。
  if (!token || !lease_ || lease_->token != token || !prepared(*lease_))
    return false;
  bool sounded = false;
  gate_.with_active(*lease_, [&] {
    ServerKeyActivity::instance().note();
    // 英文模式不出声，和 Server 处理的键一样。交给应用的键没有自动重复：TIP 已经把它们滤掉了。
    if (!session_.input_enabled())
      return;
    refresh_field_traits();
    publish_typing_effect(session_.key(lifecycle_passthrough_key(key_class)));
    sounded = true;
  });
  return sounded;
}
} // namespace msime::windows
