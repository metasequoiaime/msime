#pragma once
#include "InputQueue.h"
#include "MainTransport.h"
#include "uiless_selection.h"

namespace msime::windows {
enum class PumpResult {
  Disconnected,
  QueueUnavailable,
  DispatchFailed,
  WriteFailed,
  // 一个按键请求没有通过边界校验（RequestRejected）：Engine 没动，没有回复帧；关闭这一个客户端的连接，让 TIP 按现有的重连路径从空会话重新开始，输入队列和其他客户端照常运行。
  RequestRejected
};
class SessionPump final {
public:
  // Both handlers execute on the input queue, never the pump's I/O worker.
  // Key must use the real TSF dispatch context to choose a ReplyPath and call
  // state.key once. Events publishes UI/mode work tagged with its lease; false
  // aborts routing. Active event callbacks hold the focus lock: no gate
  // reentry, I/O, or Engine calls. Cleanup-only events cannot affect another
  // owner's UI.
  using KeyHandler = std::function<std::optional<PendingReply>(
      InputState &, const FocusLease &, const FanyImeNamedpipeData &)>;
  using EventHandler =
      std::function<bool(const FocusRoute &, const FanyImeNamedpipeData &)>;
  struct Presentation {
    // Input queue, under active focus, after delivery and confirmation.
    // Copy bounded data only; no UI calls, I/O, Engine calls or gate reentry.
    std::function<void(const FocusLease &, const PendingReply &,
                       const FanyImeNamedpipeData &)> delivered;
    // Input queue after cleanup. Match the ticket before hiding an owner's UI.
    // Not guaranteed on queue failure: consumers must also clear on server stop
    // and revalidate the lease when rendering.
    std::function<void(const PipeTicket &)> disconnected;
    // Input queue after the original reply is confirmed. The callback may
    // submit bounded work to an external provider, but must not perform I/O.
    std::function<void(const FocusLease &, const PendingReply &)> online;
    std::function<void(const FocusLease &, const PendingReply &)> translation;
    // Bounded pre-dispatch hook for keyboard paths that consume the visible
    // candidate page (digits/space). It must not perform Engine I/O.
    std::function<void(const FocusLease &, const FanyImeNamedpipeData &)> before_key;
    // 管道线程，按键任务回来之后、断开这个客户端之前。参数是一行诊断（请求种类、客户端、请求号、校验名和计数），不含输入内容。只用来写日志：不能重入输入队列，也不能碰焦点或管道。
    std::function<void(const std::string &)> rejected;
    // 管道线程，当前焦点的模式事件（IMESwitch、PuncSwitch、DoubleSingleByteSwitch、StatusSnapshot、FocusRestored）在输入队列上落地、焦点锁已经放开之后。用来叫醒界面线程去读新模式：单按 Shift 切中英文就是一条 StatusSnapshot，界面线程靠读模式才知道要出提示。只能做不阻塞的通知（投一条线程消息），不能重入输入队列、焦点或管道。
    std::function<void(const FocusLease &)> mode_event;
    // 管道线程，当前焦点的客户端发来 OpenCloudClipboard（TIP 认出了「打开云剪贴板」快捷键，#11677）、并且这条连接协商过 CloudClipboardShortcut 时。和 mode_event 一样只能做不阻塞的通知（记下请求、叫醒界面线程），面板由界面线程照托盘那一行打开。没设时这个事件被忽略。
    std::function<void(const FocusLease &)> open_cloud_clipboard;
    // Main 管道线程持有事务锁，控制器在输入队列上核对焦点与已发布页。
    std::function<void(const FocusLease &, const FanyImeUiLessSelection::Request &)> select_uiless;
  };
  SessionPump(MainTransport &transport, InputQueue &input, FocusGate &focus,
              KeyHandler key, EventHandler event, Presentation presentation = {},
              std::shared_ptr<std::mutex> transactions = std::make_shared<std::mutex>());
  // One external I/O worker per current Main ticket; never call on input queue.
  // Owner bounds workers and cancels transport reads before joining them.
  // Dependencies/handlers outlive run(). No TSF registration or listener
  // startup.
  PumpResult run(const PipeTicket &ticket);

private:
  // 默认是后台任务；按键和按键直接引发的界面/焦点变化传 Foreground。
  bool enqueue(InputQueue::Task task,
               InputTaskPriority priority = InputTaskPriority::Background);
  void cleanup(const PipeTicket &ticket) noexcept;
  MainTransport &transport_;
  InputQueue &input_;
  FocusGate &focus_;
  KeyHandler key_;
  EventHandler event_;
  Presentation presentation_;
  std::shared_ptr<std::mutex> transactions_;
};
} // namespace msime::windows
