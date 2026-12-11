# Agent Note: Linux 宿主的 NSGo 输入会话影子接线

Status: implemented

## Problem

Linux IBus 宿主的逐键路径仍直接调用 `msime_client_*`，而 `msime-core` 已经能通过 Unix IPC 提供 Go 输入会话。直接替换整条 `process_key` 会同时重写候选、标点、语音和编辑器提交协议，无法在当前验证资源下证明行为等价。

## Decision

`MSIME_LINUX_NSGO_INPUT_SHADOW=1` 时，IBus 会话创建期间额外连接 `MSIME_CORE_SOCKET`，调用 `input_session_open` 和 `input_session_set_mode` 建立 Go owner 会话。每个非重复按下同时发送 `input_session_key`，影子会话在宿主会话关闭时显式调用 `input_session_close`，Rust 主路径继续负责当前上屏和候选渲染。

`MSIME_LINUX_NSGO_INPUT=1` 在影子连接成功后接管普通 ASCII 字母键、ASCII 标点、空格/回车按键、退格、删除、取消、左右/Home/End、翻页命令、候选空格/回车和数字选择。Go 返回的结果与 View JSON 直接更新 IBus 预编辑和候选区，候选身份在宿主侧只把 session id 映射为现有路由租约，generation 和 index 仍由 Go 返回。接管失败或 Go 返回未处理时交回编辑器，不再误走 Rust ABI。

Fcitx5 的 `FcitxState` 使用同一开关和同一 shadow client，接管相同的基础按键集合。Fcitx5 仍保留自己的主题、语音、复杂导航和在线候选流程。

Go-only 会话建立后，IBus 和 Fcitx5 都把宿主本次聚焦得到的中文标点、配对标点、标点锁定、专用英文、全半角、候选页数、私密会话和生命周期反馈偏好逐项写入 Go 会话，再重读 View。Fcitx5 的专用英文值取 Go 初始 View 的 `dedicated_english`，不从预编辑样式字段推断。模式写入失败时销毁 Go 会话并继续原 Rust 建会话路径。

IBus Go-only 主路径的非重复按键生命周期反馈也调用 Go `input_session_typing_effect`，Go 产生提交时追加 commit 事件，候选辅助行继续读取 Go 返回的连击答案。影子路径仍由原 Rust 生命周期负责反馈，避免两条路径重复计数。

显式 NSGo 主路径下，两个 Linux 宿主不再调用 `msime_client_create`，宿主状态中的 Rust session id 保持为零，焦点进出改由 `input_session_focus` 处理。未开启开关或 Go 会话建立失败时继续创建 Rust session。

`MSIME_CORE_SOCKET` 仍是唯一 socket 位置来源。开发或实验环境额外设置绝对路径的 `MSIME_CORE_PROGRAM` 时，客户端首次连接失败会用 `posix_spawn` 启动该程序，传入 `--socket`，并透传 `MSIME_CLIENT_HOST_OPTIONS` 和 `MSIME_ENGINE_LIB`，随后以短轮询等待握手。默认不自动拉起，避免改变发行版现有服务管理方式。多个宿主上下文共享同一自动拉起的 Core，最后一个 Go session 关闭时才回收该子进程。

影子接线使用已有 `shared/core-ipc/UnixCoreClient`，不在 Linux 宿主复制 Unix socket 的权限、握手、帧和并发规则。两个宿主通过 `NsgoInputSessionShadow` 读取进程环境，只有值为 `1` 才开启对应路径。未设置的变量由 `getenv` 返回空指针，直接拿它和 `std::string` 比较会在默认建会话路径崩溃。

## Alternatives considered

直接把 `process_key` 改成 Go 结果驱动候选窗口和提交路径，迁移范围会覆盖宿主内大量 Rust 结果字段和平台策略，当前没有真实 Linux 编辑器验收，不能证明兼容性，因此暂不采用。

## Consequences

Linux 宿主现在具备一个可在真实 IBus 进程中开启的 Go 输入会话接缝，可先观察会话建立和逐键 wire 结果，也可以用主路径开关让普通拼音字母和候选基础选择由 Go 返回结果驱动。影子路径额外产生一次 IPC 调用，主路径开关失败时回退到 Rust。当前迁移范围仍限于这些输入动作，Rust 引擎尚未删除。

验证覆盖 Go wire 和 C++ 客户端的静态接线。Debian 容器的 IBus 和 Fcitx5 原生目标均可编译。Fcitx5 主题优先级测试以未设置 NSGo 开关的环境创建两个真实会话，覆盖默认建会话路径。真实 IBus 编辑器和 Go 主路径仍需验收。
