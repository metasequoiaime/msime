#pragma once
#include "FocusGate.h"
#include "ReplyCodec.h"
#include "ReplyComposer.h"
#include "ipc_negotiation.h"
#include "uiless_page.h"
#include "uiless_selection.h"
#include "../../common/CandidateSelection.h"
#include "../../common/CandidateSources.h"
#include <algorithm>
#include <utility>

namespace msime::windows {
// 只在输入队列上使用。记住已确认送达的 UI-less
// 会话，后台结果不能投给别的焦点或下一轮组字。
class UiLessCandidateSync {
public:
  struct Row {
    size_t index;
    CandidateSelection candidate;
  };
  struct Selection {
    uint64_t session;
    uint64_t generation;
    uint64_t translation_page;
    Row row;
  };

  // 同步回包与异步推送使用同一发布序列，组字代次仍单独保存给 checked ABI。
  void prepare(const FocusLease &lease, PendingReply &reply,
               const FanyImeNamedpipeData &packet) {
    prepared_.reset();
    if (!checked(lease, packet) || !reply.encoded || !*reply.encoded ||
        reply.encoded->packet.msg_type != FanyImeReplyType::UiLessComposition)
      return;
    const auto &view = reply.source.transition.at("view");
    auto page = snapshot(lease, view);
    for (const auto &item : view.at("candidates"))
      page.rows.push_back(row(item, page));
    auto &wire = reply.encoded->packet.candidate_string;
    const auto last = std::find(std::begin(wire), std::end(wire), FanyImeWireChar{});
    const std::wstring text(std::begin(wire), last);
    const auto delimiter = text.rfind(L'\t');
    if (delimiter == std::wstring::npos)
      return;
    const auto parsed = FanyImeUiLessPage::Parse(text);
    if (!parsed.hasPage || parsed.generation != page.generation || !page.generation)
      return;
    auto number = std::to_wstring(page.number);
    if (delimiter + 1 + number.size() < std::size(wire))
      prepared_ = std::move(page);
    else
      number = L"0";
    const auto start = std::begin(wire) + delimiter + 1;
    std::fill(start, std::end(wire), FanyImeWireChar{});
    std::copy(number.begin(), number.end(), start);
  }

  std::optional<Selection> selection(const FocusLease &lease,
      const FanyImeUiLessSelection::Request &request) const {
    if (!published_ || published_->number != request.page ||
        !(lease.transport.capabilities & FanyImeProtocol::CheckedUiLessSelection) ||
        !same_lease(published_->lease, lease) || lease.token != request.focus ||
        request.row >= published_->rows.size() || !published_->rows[request.row])
      return std::nullopt;
    return Selection{published_->session, published_->generation,
                     published_->translation_page, *published_->rows[request.row]};
  }
  void clear_selection() { published_.reset(); }
  void selected(const PendingReply &reply) {
    clear_selection();
    prefix_ = reply.next_prefix;
    if (reply.source.transition.at("view").at("editing_text").get<std::string>().empty())
      lease_.reset();
  }
  void delivered(const FocusLease &lease, const PendingReply &reply,
                 const FanyImeNamedpipeData &packet) {
    const auto flags = FanyImePipeFlags::UiLess | FanyImePipeFlags::ServerUiLessCandidates;
    auto prepared = std::exchange(prepared_, std::nullopt);
    if ((packet.modifiers_down & flags) != flags ||
        !(lease.transport.capabilities & FanyImeProtocol::UiLessCandidates)) {
      lease_.reset();
      published_.reset();
      return;
    }
    const auto &view = reply.source.transition.at("view");
    if (view.at("editing_text").get<std::string>().empty()) {
      lease_.reset();
      published_.reset();
      return;
    }
    const auto session = view.at("session").get<uint64_t>();
    const auto generation = view.at("generation").get<uint64_t>();
    // 两条回包管道的到达顺序可以不同，较新的页面已发布时保留其行和代次。
    if (lease_ && same_lease(*lease_, lease) && session_ == session &&
        generation_ > generation)
      return;
    published_.reset();
    if (prepared && checked(lease, packet) && same_lease(prepared->lease, lease))
      published_ = std::move(prepared);
    lease_ = lease;
    session_ = session;
    generation_ = generation;
    prefix_ = reply.next_prefix;
  }
  std::optional<std::vector<uint8_t>> updated(const FocusLease &lease,
                                              const nlohmann::json &view) {
    if (!lease_ || !same_lease(*lease_, lease) ||
        view.at("session").get<uint64_t>() != session_ ||
        view.at("generation").get<uint64_t>() <= generation_ ||
        !view.at("focused").get<bool>() ||
        view.at("editing_text").get<std::string>().empty())
      return std::nullopt;
    std::vector<std::string> page;
    auto proof = snapshot(lease, view);
    const bool selection_supported =
        (lease.transport.capabilities & FanyImeProtocol::CheckedUiLessSelection) != 0;
    size_t highlighted = 0;
    bool found = false;
    for (const auto &item : view.at("candidates")) {
      // UI-less 宿主自己画候选页，页里只有文字，没有来源，所以这里必须先按候选窗同一条规则剔除云的占位席位（「☁」）：它在游戏宿主里被画成缺字方框，还占掉一个编号，而数字键经 Server 只数看得见的行——按 2 上屏的是宿主画出来的第 3 行。高亮停在占位席位上时不发这一帧，宿主的最旧一页保持不变，离开后自然恢复。
      if (!candidate_source_is_visible(item.value("source", 0u)))
        continue;
      if (item.at("highlighted").get<bool>()) {
        if (found)
          return std::nullopt;
        highlighted = page.size();
        found = true;
      }
      page.push_back(item.at("text").get<std::string>());
      if (selection_supported)
        proof.rows.push_back(row(item, proof));
    }
    if (!page.empty() && !found)
      return std::nullopt;
    const auto generation = view.at("generation").get<uint64_t>();
    auto bytes =
        uiless_candidates_bytes(prefix_ + view.at("preedit").get<std::string>(),
                                page, highlighted,
                                selection_supported ? proof.number : generation);
    // 有效的新代次却无法在线上表示时，用空帧让调用者断开；继续沿用旧页会导致选词错位。
    if (!bytes) {
      published_.reset();
      return std::vector<uint8_t>{};
    }
    if (selection_supported)
      published_ = std::move(proof);
    generation_ = generation;
    return bytes;
  }

private:
  struct Snapshot {
    FocusLease lease;
    uint64_t number;
    uint64_t session;
    uint64_t generation;
    uint64_t translation_page;
    std::vector<std::optional<Row>> rows;
  };
  static bool same_lease(const FocusLease &left, const FocusLease &right) {
    return left.epoch == right.epoch && left.token == right.token &&
           same_ticket(left.transport, right.transport);
  }
  static bool checked(const FocusLease &lease, const FanyImeNamedpipeData &packet) {
    const auto flags = FanyImePipeFlags::UiLess | FanyImePipeFlags::ServerUiLessCandidates;
    return (lease.transport.capabilities & FanyImeProtocol::CheckedUiLessSelection) &&
           (packet.modifiers_down & flags) == flags;
  }
  Snapshot snapshot(const FocusLease &lease, const nlohmann::json &view) {
    return {lease, ++last_number_, view.value("session", uint64_t{}),
            view.value("generation", uint64_t{}),
            view.value("translation_page", uint64_t{}), {}};
  }
  static std::optional<Row> row(const nlohmann::json &item, const Snapshot &snapshot) {
    if (!item.contains("id") || !item.contains("source"))
      return std::nullopt;
    const auto &id = item.at("id");
    const auto source = candidate_selection(item);
    if (!snapshot.session || !snapshot.generation ||
        id.value("session", uint64_t{}) != snapshot.session ||
        id.value("generation", uint64_t{}) != snapshot.generation ||
        !id.contains("index") || !candidate_source_is_visible(source.source))
      return std::nullopt;
    return Row{id.at("index").get<size_t>(), source};
  }
  uint64_t last_number_ = 0;
  std::optional<Snapshot> prepared_;
  std::optional<Snapshot> published_;
  std::optional<FocusLease> lease_;
  uint64_t session_ = 0;
  uint64_t generation_ = 0;
  std::string prefix_;
};
} // namespace msime::windows
