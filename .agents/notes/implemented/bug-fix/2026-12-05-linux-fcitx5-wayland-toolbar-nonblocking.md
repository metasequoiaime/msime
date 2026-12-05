# Agent Note: #12047 Fcitx5 Wayland 悬浮工具栏不阻塞主循环

Status: implemented

## Problem

Fcitx5 的悬浮工具栏把自己的 Wayland 连接注册到 Fcitx5 主循环后，在可读回调中直接调用 `wl_display_dispatch`。这个调用在没有可立即分发的事件时会继续等待。#12047 的 CachyOS、KDE Plasma Wayland 现场显示，Fcitx5 主线程停在 `wl_display_dispatch_queue_timeout`，随后按键、D-Bus 和自动保存都停止。

## Decision

悬浮工具栏的 fd 回调使用非阻塞事件泵。先分发已经排队的事件，再调用 `wl_display_prepare_read`、刷新待发请求，并用 `poll` 零超时确认 fd 是否仍有输入。fd 就绪时调用 `wl_display_read_events`，否则取消读取，最后只分发已经读入的事件。Wayland 连接出错时返回失败并断开工具栏，正常情况下回调始终返回 Fcitx5 主循环。

这个策略只接入 Fcitx5 使用的 `FloatingToolbarWaylandSurface`，不改变 IBus、Wave overlay 或 X11 的事件路径。`wl_display_roundtrip` 仍只用于连接建立阶段的全局枚举，与报告中的运行时挂起路径分开。

## Alternatives considered

- 继续在主循环回调中调用 `wl_display_dispatch`：代码最少，但该 API 允许等待服务器事件，正是报告现场导致 Fcitx5 主循环挂死的调用。
- 把 Wayland 连接移到独立线程：能隔离阻塞，但会把绘制、指针回调和析构跨线程化，增加对象生命周期和宿主回调同步边界，本 issue 的非阻塞读取不需要这层改动。
- 只改成 `wl_display_dispatch_pending`：不会阻塞，但没有处理已写请求、读取内核 fd 和 `prepare_read` 的配套状态，可能漏掉服务器事件或留下未完成的 Wayland 读取。

## Consequences

Fcitx5 的主循环不再因为悬浮工具栏等待 Wayland 服务器事件而停住，连接错误也会走既有断开和后续重连路径。事件泵采用零超时轮询，事件到达前不会额外等待；大量输入事件仍由下一次主循环回调继续处理。Linux 原生门禁覆盖了 Fcitx5 插件、Wayland 协议代码和现有悬浮面板回归，但没有 CachyOS/KDE Plasma 真机复验，报告者仍需在原环境确认主循环和输入恢复。

验证结果：`bash platforms/linux/build-container.sh` 完成，CTest 143 项中 141 项通过、2 项按环境条件跳过，无失败；完整构建包含 `msime-fcitx5` 和 `msime-wubi-fcitx5`。
