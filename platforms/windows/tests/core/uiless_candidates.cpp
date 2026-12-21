#include "UiLessCandidateSync.h"
#include "../../tsf/UiLessCandidateSelection.h"
#include "uiless_page.h"
#include "PipeMetadata.h"
#include <stdexcept>
using namespace msime::windows;
void require(bool value) {
  if (!value)
    throw std::runtime_error("UI-less 候选同步失败");
}
std::u16string payload(const EncodedReply &reply) {
  require(static_cast<bool>(reply));
  std::u16string result;
  for (auto unit : reply.packet.candidate_string) {
    if (!unit)
      break;
    result += static_cast<char16_t>(unit);
  }
  return result;
}
std::wstring frame_text(const std::vector<uint8_t> &frame) {
  std::wstring text;
  for (size_t n = 4; n + 1 < frame.size(); n += 2) {
    const auto unit = static_cast<wchar_t>(frame[n] | (frame[n + 1] << 8));
    if (!unit)
      break;
    text += unit;
  }
  return text;
}
int main() {
  const auto tagged = uiless_reply(27, "ni hao", {"你好", "拟好"}, 1, 42);
  require(payload(tagged) == u"ni hao\t你好,拟好\t1\t42");
  const auto parsed = FanyImeUiLessPage::Parse(L"ni hao\t你好,拟好\t1\t42");
  require(parsed.hasPage && parsed.preedit == L"ni hao" &&
          parsed.page == L"你好,拟好" && parsed.selection == 1 &&
          parsed.generation == 42);
  const auto legacy = FanyImeUiLessPage::Parse(L"ni\t你,拟\t1");
  require(legacy.hasPage && legacy.selection == 1 && legacy.generation == 0);
  const auto preeditOnly = FanyImeUiLessPage::Parse(L"ni");
  require(!preeditOnly.hasPage && preeditOnly.preedit == L"ni");
  require(FanyImeUiLessPage::Parse(L"ni\t你,拟").hasPage);
  for (const auto malformed :
       {L"ni\t你\t-1\t42", L"ni\t你\t0\t-1", L"ni\t你\t0\t18446744073709551616",
        L"ni\t你\t0\t42junk", L"ni\t你\t2147483648\t1"})
    require(!FanyImeUiLessPage::Parse(malformed).hasPage);
  require(!FanyImeUiLessPage::IsCurrent(41, 42));
  require(FanyImeUiLessPage::IsCurrent(42, 42) &&
          FanyImeUiLessPage::IsCurrent(43, 42));
  require(FanyImeUiLessPage::IsCurrent(0, 42));
  const auto capabilities = FanyImeProtocol::Capabilities | FanyImeProtocol::UiLessCandidates;
  const auto hello = FanyImeProtocol::Hello(42, 1, capabilities);
  require(!(FanyImeProtocol::Negotiate(hello).capabilities & FanyImeProtocol::UiLessCandidates));
  require(FanyImeProtocol::Negotiate(hello, capabilities).capabilities & FanyImeProtocol::UiLessCandidates);
  require(PipeMetadata::key_modifiers(FanyImePipeFlags::UiLess |
              FanyImePipeFlags::ServerUiLessCandidates | PipeMetadata::CandidateActive | 3u) == 3u);

  {
    // 同一份已确认回复之后，云候选/AI/重排只能更新它所属的 UI-less 页。
    UiLessCandidateSync sync;
    FocusLease lease{PipeTicket{42, {1, 2, 3}}, 7, 9};
    lease.transport.capabilities |= FanyImeProtocol::UiLessCandidates;
    nlohmann::json view = {{"session", 12},
                           {"generation", 20},
                           {"focused", true},
                           {"editing_text", "ni"},
                           {"preedit", "ni"},
                           {"candidates",
                            {{{"text", "你"}, {"highlighted", true}},
                             {{"text", "拟"}, {"highlighted", false}}}}};
    PendingReply reply;
    reply.source.transition = {{"view", view}};
    reply.next_prefix = "好";
    FanyImeNamedpipeData packet{};
    require(!sync.updated(lease, view));
    sync.delivered(lease, reply, packet);
    view["generation"] = 21;
    require(!sync.updated(lease, view));
    packet.modifiers_down = FanyImePipeFlags::UiLess;
    sync.delivered(lease, reply, packet);
    require(!sync.updated(lease, view));
    packet.modifiers_down |= FanyImePipeFlags::ServerUiLessCandidates;
    auto oldLease = lease;
    oldLease.transport.capabilities &= ~FanyImeProtocol::UiLessCandidates;
    sync.delivered(oldLease, reply, packet);
    require(!sync.updated(oldLease, view));
    sync.delivered(lease, reply, packet);
    auto stale = lease;
    ++stale.token;
    require(!sync.updated(stale, view));
    stale = lease;
    ++stale.transport.generations[0];
    require(!sync.updated(stale, view));
    auto other = view;
    other["session"] = 13;
    require(!sync.updated(lease, other));
    other = view;
    other["generation"] = 19;
    require(!sync.updated(lease, other));
    other = view;
    other["editing_text"] = "";
    require(!sync.updated(lease, other));
    auto frame = sync.updated(lease, view);
    require(frame &&
            frame->size() == sizeof(FanyImeNamedpipeDataToTsfWorkerThread));
    require((*frame)[0] == FanyImeWorkerReplyType::UiLessCandidatesChanged);
    std::wstring text;
    for (size_t n = 4; n + 1 < frame->size(); n += 2) {
      const auto unit =
          static_cast<wchar_t>((*frame)[n] | ((*frame)[n + 1] << 8));
      if (!unit)
        break;
      text += unit;
    }
    const auto changed = FanyImeUiLessPage::Parse(text);
    require(changed.hasPage && changed.preedit == L"好ni" &&
            changed.page == L"你,拟" && changed.generation == 21);
    require(!sync.updated(lease, view));
    view["generation"] = 22;
    view["candidates"][0]["text"] = std::string(199, 'a');
    const auto oversized = sync.updated(lease, view);
    require(oversized && oversized->empty());
    reply.source.transition["view"]["editing_text"] = "";
    sync.delivered(lease, reply, packet);
    view["candidates"][0]["text"] = "你";
    require(!sync.updated(lease, view));
  }
  {
    // 云的占位席位不出现在 UI-less 页面上：宿主自己画的列表里不再有「☁」方框，编号也和数字键数的一样。
    UiLessCandidateSync sync;
    FocusLease lease{PipeTicket{43, {4, 5, 6}}, 7, 9};
    lease.transport.capabilities |= FanyImeProtocol::UiLessCandidates;
    nlohmann::json view = {{"session", 30},
                           {"generation", 40},
                           {"focused", true},
                           {"editing_text", "ni"},
                           {"preedit", "ni"},
                           {"candidates", {{{"text", "你"}, {"highlighted", true}, {"source", 0}}}}};
    PendingReply reply;
    reply.source.transition = {{"view", view}};
    FanyImeNamedpipeData packet{};
    packet.modifiers_down = FanyImePipeFlags::UiLess | FanyImePipeFlags::ServerUiLessCandidates;
    sync.delivered(lease, reply, packet);
    view["generation"] = 41;
    view["candidates"] = {{{"text", "你"}, {"highlighted", true}, {"source", 0}},
                          {{"text", "☁"}, {"highlighted", false}, {"source", 15}},
                          {{"text", "好"}, {"highlighted", false}, {"source", 0}}};
    auto frame = sync.updated(lease, view);
    require(frame && frame->size() == sizeof(FanyImeNamedpipeDataToTsfWorkerThread));
    const auto first = FanyImeUiLessPage::Parse(frame_text(*frame));
    require(first.hasPage && first.preedit == L"ni" && first.page == L"你,好" &&
            first.selection == 0 && first.generation == 41);
    // 高亮停在占位席位上时不发这一帧：宿主没有这一行可以画，最旧一页保持不变。
    view["generation"] = 42;
    view["candidates"][0]["highlighted"] = false;
    view["candidates"][1]["highlighted"] = true;
    require(!sync.updated(lease, view));
    // 高亮移到占位席位后面的可见行时，选中编号按看得见的行算，是 1 而不是引擎下标 2。
    view["generation"] = 43;
    view["candidates"][1]["highlighted"] = false;
    view["candidates"][2]["highlighted"] = true;
    frame = sync.updated(lease, view);
    require(frame && frame->size() == sizeof(FanyImeNamedpipeDataToTsfWorkerThread));
    const auto second = FanyImeUiLessPage::Parse(frame_text(*frame));
    require(second.hasPage && second.page == L"你,好" && second.selection == 1 &&
            second.generation == 43);
    // 整页只剩占位席位时发空页，宿主清掉旧列表，不留下一行选不中的占位。
    view["generation"] = 44;
    view["candidates"] = {{{"text", "☁"}, {"highlighted", false}, {"source", 15}}};
    frame = sync.updated(lease, view);
    require(frame && frame->size() == sizeof(FanyImeNamedpipeDataToTsfWorkerThread));
    const auto empty = FanyImeUiLessPage::Parse(frame_text(*frame));
    require(empty.hasPage && empty.page.empty() && empty.generation == 44);
  }
  {
    using FanyImeUiLessSelection::Request;
    static_assert(sizeof(FanyImeNamedpipeData) == 304);
    static_assert(sizeof(FanyImeNamedpipeDataToTsf) == 416);
    static_assert(sizeof(FanyImeNamedpipeDataToTsfWorkerThread) == 404);
    constexpr auto old_capabilities = FanyImeProtocol::Capabilities | FanyImeProtocol::UiLessCandidates;
    constexpr auto checked_capabilities = old_capabilities | FanyImeProtocol::CheckedUiLessSelection;
    const auto checked_hello = FanyImeProtocol::Hello(42, 10, checked_capabilities);
    const auto old_peer = FanyImeProtocol::Negotiate(checked_hello, old_capabilities);
    const auto new_peer = FanyImeProtocol::Negotiate(checked_hello, checked_capabilities);
    require(old_peer.accepted && old_peer.capabilities == old_capabilities);
    require(new_peer.accepted && new_peer.capabilities == checked_capabilities);
    const auto hello_reply = FanyImeProtocol::Reply(checked_hello, new_peer);
    require(FanyImeProtocol::AcceptReply(hello_reply, 10) &&
            FanyImeProtocol::ReplyCapabilities(hello_reply) == checked_capabilities);
    const auto decoded = FanyImeUiLessSelection::Decode(FanyImeUiLessSelection::Encode(
        Request{90000, 2, 0x1122000044550088ull}));
    require(decoded && decoded->page == 90000 && decoded->row == 2 &&
            decoded->focus == 0x1122000044550088ull);
    auto malformed = FanyImeUiLessSelection::Encode(*decoded);
    malformed.pinyin_length = 3;
    require(!FanyImeUiLessSelection::Decode(malformed));

    UiLessCandidateSync sync;
    FocusLease lease{PipeTicket{42, {1, 2, 3}}, 7, 9};
    lease.transport.capabilities |= FanyImeProtocol::UiLessCandidates;
    const auto candidate = [](uint64_t generation, size_t index, unsigned source,
                              bool highlighted) {
      return nlohmann::json{{"text", "同词"}, {"highlighted", highlighted},
                            {"source", source},
                            {"id", {{"session", 12}, {"generation", generation}, {"index", index}}}};
    };
    nlohmann::json view = {{"session", 12}, {"generation", 20}, {"focused", true},
                           {"editing_text", "ni"}, {"preedit", "ni"},
                           {"candidates", {candidate(20, 4, 0, true), candidate(20, 5, 2, false)}}};
    FanyImeNamedpipeData packet{};
    packet.modifiers_down = FanyImePipeFlags::UiLess | FanyImePipeFlags::ServerUiLessCandidates;
    const auto reply_for = [&](uint64_t request) {
      PendingReply reply;
      reply.source.transition = {{"view", view}};
      reply.encoded = uiless_reply(request, "ni", {"同词", "同词"}, 0,
                                   view.at("generation").get<uint64_t>());
      return reply;
    };
    const auto number = [](const PendingReply &reply) {
      const auto text = payload(*reply.encoded);
      const auto parsed = FanyImeUiLessPage::Parse(std::wstring(text.begin(), text.end()));
      require(parsed.hasPage);
      return parsed.generation;
    };
    auto reply = reply_for(30);
    sync.prepare(lease, reply, packet);
    sync.delivered(lease, reply, packet);
    require(number(reply) == 20 && !sync.selection(lease, {20, 0, lease.token}));

    lease.transport.capabilities |= FanyImeProtocol::CheckedUiLessSelection;
    reply = reply_for(31);
    sync.prepare(lease, reply, packet);
    const auto first = number(reply);
    require(first && first != 20 && !sync.selection(lease, {first, 0, lease.token}));
    sync.delivered(lease, reply, packet);
    const auto from_number = [&](uint64_t page, unsigned digit) {
      const auto queued = msime::tsf::CaptureUiLessDigit(true, true, digit, lease.token, 1,
          [&](std::size_t slot) -> std::optional<msime::tsf::UiLessCandidateSelection> {
            return Request{page, static_cast<uint32_t>(slot), lease.token};
          });
      require(queued && queued->current(lease.token, 1));
      const auto request = FanyImeUiLessSelection::Decode(FanyImeUiLessSelection::Encode(
          std::get<Request>(*queued->candidate)));
      require(request.has_value());
      return *request;
    };
    const auto old_number = from_number(first, '2');
    const auto a = sync.selection(lease, {first, 0, lease.token});
    const auto b = sync.selection(lease, old_number);
    require(a && b && a->session == 12 && a->generation == 20 &&
            a->row.index == 4 && b->row.index == 5 &&
            a->row.candidate.text == b->row.candidate.text &&
            a->row.candidate.source == 0 && b->row.candidate.source == 2);
    require(!sync.selection(lease, {first, 2, lease.token}));
    auto stale = lease;
    ++stale.epoch;
    require(!sync.selection(stale, {first, 0, lease.token}));
    stale = lease;
    ++stale.token;
    require(!sync.selection(stale, {first, 1, stale.token}));
    stale = lease;
    ++stale.transport.generations[0];
    require(!sync.selection(stale, {first, 1, stale.token}));
    stale = lease;
    stale.transport.capabilities = old_capabilities;
    require(!sync.selection(stale, {first, 1, stale.token}));
    require(!sync.selection(lease, {first, 1, lease.token + 1}));

    view["generation"] = 21;
    view["candidates"] = {candidate(21, 7, 0, true), candidate(21, 8, 15, false),
                          candidate(21, 9, 2, false)};
    const auto frame = sync.updated(lease, view);
    require(frame && frame->size() == sizeof(FanyImeNamedpipeDataToTsfWorkerThread));
    const auto second = FanyImeUiLessPage::Parse(frame_text(*frame));
    require(second.hasPage && second.page == L"同词,同词" && second.generation > first);
    require(!sync.selection(lease, old_number));
    const auto late = sync.selection(lease, from_number(second.generation, '2'));
    require(late && late->generation == 21 && late->row.index == 9 && late->row.candidate.source == 2);

    // 同一代引擎视图也可能重新发布：新同步页覆盖原异步页，旧行号不能用在新页上。
    view["candidates"] = {candidate(21, 9, 2, true), candidate(21, 7, 0, false)};
    reply = reply_for(32);
    sync.prepare(lease, reply, packet);
    const auto third = number(reply);
    require(third > second.generation);
    sync.delivered(lease, reply, packet);
    require(!sync.selection(lease, {second.generation, 0, lease.token}));
    const auto current = sync.selection(lease, {third, 0, lease.token});
    require(current && current->row.index == 9 && current->row.candidate.source == 2);
    // 异步页在同步确认前先送达时，同步回执不得恢复旧行或降低引擎代次。
    view["generation"] = 22;
    view["candidates"] = {candidate(22, 1, 0, true), candidate(22, 2, 2, false)};
    auto pending = reply_for(33);
    sync.prepare(lease, pending, packet);
    const auto pending_number = number(pending);
    view["generation"] = 23;
    view["candidates"] = {candidate(23, 2, 2, true), candidate(23, 1, 0, false)};
    const auto overtaking = sync.updated(lease, view);
    require(overtaking.has_value());
    const auto latest = FanyImeUiLessPage::Parse(frame_text(*overtaking));
    require(latest.hasPage && latest.generation > pending_number);
    sync.delivered(lease, pending, packet);
    require(!sync.selection(lease, {third, 0, lease.token}) &&
            !sync.selection(lease, {pending_number, 0, lease.token}));
    const auto selected = sync.selection(lease, {latest.generation, 0, lease.token});
    require(selected && selected->generation == 23 && selected->row.index == 2);
    require(!sync.updated(lease, view));
    sync.clear_selection();
    require(!sync.selection(lease, {latest.generation, 0, lease.token}));
  }
  return 0;
}
