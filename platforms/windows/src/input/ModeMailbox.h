#pragma once
#include "CandidateClickWorker.h"
#include "FocusGate.h"
#include "MainTransport.h"
#include "ReplyCodec.h"

namespace msime::windows {
struct ModePresentation {
  FocusLease lease;
  // Activation does not carry these values. Unknown is not an assumed default.
  std::optional<bool> chinese, chinese_punctuation, fullwidth;
};
// One mode command from a UI surface. Lives beside the mailbox it answers
// rather than with any one surface: the floating toolbar is the only sender
// now that the development mode panel is gone, but the command is the
// mailbox's contract, not the toolbar's.
struct ModeClick {
  FocusLease lease;
  WorkerMode mode;
};
using ModeClickWorker = SingleClickWorker<ModeClick>;
// Single active-owner projection, independent of candidate/composition state.
class ModeMailbox final {
public:
  // Input queue only, under the active focus gate after mode synchronization.
  void event(const FocusLease &lease, const FanyImeNamedpipeData &packet) {
    std::lock_guard lock(mutex_);
    if (stopped_ || packet.client_id != lease.transport.client)
      return;
    if (!latest_ || !matches(latest_->lease, lease))
      latest_ = ModePresentation{lease, {}, {}, {}};
    switch (packet.event_type) {
    case FanyImePipeEventType::StatusSnapshot:
    case FanyImePipeEventType::FocusRestored:
      latest_->chinese = packet.keycode != 0;
      latest_->chinese_punctuation = packet.pinyin_length != 0;
      latest_->fullwidth = packet.modifiers_down != 0;
      break;
    case FanyImePipeEventType::IMESwitch:
      latest_->chinese = packet.keycode != 0;
      break;
    case FanyImePipeEventType::PuncSwitch:
      latest_->chinese_punctuation = packet.keycode != 0;
      break;
    case FanyImePipeEventType::DoubleSingleByteSwitch:
      latest_->fullwidth = packet.keycode != 0;
      break;
    }
  }
  std::optional<ModePresentation> snapshot(FocusGate &gate,
                                          MainTransport &transport) {
    std::optional<FocusLease> lease;
    {
      std::unique_lock lock(mutex_, std::try_to_lock);
      if (!lock || !latest_)
        return std::nullopt;
      lease = latest_->lease;
    }
    std::optional<ModePresentation> result;
    gate.try_with_active(*lease, [&] {
      std::unique_lock lock(mutex_, std::try_to_lock);
      if (!lock || !latest_ || !matches(latest_->lease, *lease))
        return;
      result = latest_;
      lock.unlock();
      if (!transport.try_current(lease->transport))
        result.reset();
    });
    return result;
  }
  // 当前焦点的租约，任何线程都可以问。snapshot() 锁忙时也返回空，不能据此判断焦点还在不在；这里只短暂持有 mutex_，焦点是否仍有效用 still_current() 无锁核对，不会等正在写管道的焦点事务。
  std::optional<FocusLease> focused_lease(const FocusGate &gate) {
    std::lock_guard lock(mutex_);
    if (!latest_ || !gate.still_current(latest_->lease))
      return std::nullopt;
    return latest_->lease;
  }
  // Whether a focused client's mode is on file at all, which snapshot() cannot
  // say: it try-locks this mutex and the focus gate, so it reports contention
  // with the input queue as "nothing" and a UI cannot tell that apart from a
  // client that is gone. This one takes the lock, which is safe to wait on -
  // every holder only copies a few fields, never touching a pipe or the Engine.
  bool active() {
    std::lock_guard lock(mutex_);
    return !stopped_ && latest_.has_value();
  }
  // 主通道已区分临时失焦与真正停用。旧会话迟到的停用不能收走新会话的工具栏。
  void deactivated(const FocusLease &lease) {
    std::lock_guard lock(mutex_);
    if (latest_ && matches(latest_->lease, lease))
      latest_.reset();
  }
  // 主通道写失败时，Aux 只带客户端和焦点令牌。仅在输入队列确认停用后调用。
  void deactivated_aux(uint64_t client, uint64_t token) {
    std::lock_guard lock(mutex_);
    if (latest_ && latest_->lease.transport.client == client &&
        latest_->lease.token == token)
      latest_.reset();
  }
  void disconnected(const PipeTicket &ticket) {
    std::lock_guard lock(mutex_);
    if (latest_ && same_ticket(latest_->lease.transport, ticket))
      latest_.reset();
  }
  void stop() {
    std::lock_guard lock(mutex_);
    stopped_ = true;
    latest_.reset();
  }
private:
  static bool matches(const FocusLease &a, const FocusLease &b) {
    return a.epoch == b.epoch && a.token == b.token &&
           same_ticket(a.transport, b.transport);
  }
  std::mutex mutex_;
  bool stopped_ = false;
  std::optional<ModePresentation> latest_;
};
} // namespace msime::windows
