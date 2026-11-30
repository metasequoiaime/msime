# Agent Note: Windows 接上中英日循环切换

Status: implemented

## Problem

共享层的中英日循环（`keybindings.trilingual_cycle`，状态机在 `crates/client-core/src/language_cycle.rs`）只有 macOS 消费，`HostCapabilities::trilingual_cycle` 在 Windows 为假，设置页没有开关（#12012）。旧版 Windows 正式版有这个功能，从旧版迁过来的 `preferences.json` 里还留着这个字段，维护者同意补回。

[中英日循环切换](2026-10-21-trilingual-cycle.md) 当时把 Windows 留作后续：Windows 的中英开关在 TIP（键盘开关 compartment），方案在 Server 写的偏好里，两个进程之间要一条新协议。

## Decision

一步循环在 Windows 上拆成两半：TIP 自己换中英开关、原样上屏；要换方案时向 Server 发请求，Server 从存储算出目标写回。顺序仍只问共享状态机。

### TIP

- 「切换中英文」的四个入口（Shift、单击 Ctrl、Ctrl+Alt+Space、单按 Caps Lock）都汇到 `CCompositionProcessorEngine::OnPreservedKey` 的 ToggleImeMode 分支，循环就接在这里。`TrilingualCycleTarget` 在开关打开、本版本同时提供中文方案和日语（`scheme::offers_japanese_toggle`）、Server 协商到 `FanyImeProtocol::TrilingualCycle` 且可用时，经 `platforms/windows/common/TrilingualCycle.h` 调 `msime_client_language_cycle` 拿目标模式；任一条件不满足时返回 -1，照旧二态切换。
- 按下那一刻的模式：开关关着是英文；开着时日语方案是日文，其他方案（韩文、越南文、藏文也算）是中文，和 macOS 的 `ModeCode` 一致。
- 中文去日文：中英开关和标点都不动；日文去英文、英文回中文照旧换开关。三步都照旧发 Shift 让 Server 清掉它那边的组字、本地 `FUNCTION_TOGGLE_IME_MODE` 原样上屏，所以 `commit_raw` 的语义由已有路径兑现。
- 要换方案的两步（中文去日文；英文回中文且跑的不是中文方案）由 `_DispatchPreservedKey` 在 OnPreservedKey 之后、本地上屏之前调用 `_SendTrilingualCycleRequest`；协商到 `OrderedPreferences` 时开偏好屏障，后续按键等新方案应用后再处理。投递失败不重发，标记会话重连。
- 排队时的投影 `_ApplyDeferredPreservedKeyProjection` 用同一个 `TrilingualCycleTarget`，免得排在后面的键按错的中英状态分类。

### 协议

`shared/contracts/ipc_negotiation.h` 新增可选能力位 `TrilingualCycle = 1u << 14`，不进 `Capabilities` / `RequiredCapabilities`。请求是一个 KeyEvent：keycode 为 Windows 保留、不对应实体键的 `0x0A`（去日文）或 `0x0B`（回中文），修饰键固定 Ctrl+Shift（`IsTrilingualCycleRequest`）。`IsSchemeSwitchRequest` 把它和 Ctrl+Shift+J 归成一类，`SessionPump` 对两者都回报有序偏好修订。

### Server

- `production_key_handler` 认出请求后走 `InputState::toggle_japanese(..., follows_input_mode = false)`：只看 `trilingual_cycle` 开关，不看会话的中英状态和 Engine 的英文模式。TIP 打开中文的通知经消息队列异步到达，请求可能先到，按会话状态判断会把英文回中文那一步吞掉。
- 写入复用 Ctrl+Shift+J 的单次工作线程（`JapaneseToggleRequest` 带 `SchemeSwitch` 种类），按 `scheme::trilingual_cycle_write` 从存储算：去日文时跑的不是日语就写日语，跑的是中文方案时把它记进 `last_chinese_scheme`，韩文等非中文方案保留存储里的值；回中文时跑的不是中文方案才写，目标和回退链同 `japanese_toggle_target`。已在目标那一头时什么都不写。

### 日语资源

Windows 判断方案能否运行时日语不依赖资源包，缺日语模型时照常可切（假名输入可用）。macOS 的 `MSIMEInputSchemeAvailable(@"japanese")` 也只看版本，所以两端一致，都只按版本是否提供日语决定是否循环。

### 设置

`HostCapabilities::trilingual_cycle` 对 Windows 为真。Windows 的设置是原生页：WinUI 设置（`platforms/windows/settings/main.cpp`）和 Win7 设置（`settings/win7/SettingsWindow.cpp`）都在「切换中英文」下面加「中英日循环切换」，只在 full 这类同时提供两头的版本显示，文案与共享页相同。`packages/ui` 只改了一行注释。

## Alternatives considered

- **直接复用 Ctrl+Shift+J 的请求，TIP 只在方向对得上时发**：不用新能力位和新 keycode。但 Ctrl+Shift+J 的方向由 Server 按存储里的方案决定：韩文、越南文、藏文在循环里是中文那一态、下一步该去日文，Ctrl+Shift+J 却会把它们送回中文；它还要求会话处于中文状态，英文回中文时 Server 往往还没收到打开中文的通知。方向必须由 TIP 带过去。
- **让 Server 自己调 `msime_client_language_cycle` 算下一步**：TIP 只报「按了循环键」。但中英开关在 TIP，Server 的中英状态是异步镜像，两边会按不同的状态算出不同的下一步；TIP 还要据此决定开关，等 Server 回答会让切换键变成同步往返。
- **为请求新开一种 `FanyImePipeEventType`**：语义更干净，但要改 `MainFrame` 校验、焦点路由和投递确认，而 KeyEvent 现成带请求号、焦点租约和 NoReply 路径，Ctrl+Shift+J 已经验证过这条路。
- **TIP 自己写偏好**：TIP 跑在各应用进程里，沙箱应用写不了偏好文件，所以 Ctrl+Shift+J 和托盘都交给 Server 写，这里沿用。

## Consequences

- 收益：Windows 的「切换中英文」可以按 中 → 日 → 英 → 中 循环，顺序与 macOS 共用同一份状态机；关着时行为一字不变；新 TIP 配旧 Server、Server 不可用、非 full 版本都退回二态切换。
- 代价：多了一个可选能力位和两个合成 keycode；Ctrl+Shift+J 的工作线程一次只接一个请求，循环键和 Ctrl+Shift+J 连按时后一个会被丢掉（不重试）；英文回中文时可能先后出现「中」和方案名两个提示。
- 只在 Windows 上切到日语时，系统输入指示器仍显示中文，与 Ctrl+Shift+J 相同（[Ctrl+Shift+J 中日切换](2026-10-12-desktop-japanese-toggle-shortcut.md)）。
- 验证：`windows-trilingual-cycle`（真实 `msime_client_language_cycle` 上的翻译与完整两圈）、`windows-input-scheme-traits` 的 `trilingual_cycle_write` 用例、`windows-session-smoke` 里 `session_pump` 的请求路由用例、`msime-tsf-trilingual-cycle` 的接线检查、Win7 设置的控件断言，以及 `host_surface` 能力位单测。本地只在 macOS 上编译运行了不依赖 Windows 的部分（traits 用例、两个 TSF 源码检查、翻译层的语法检查）和 Rust 单测，Windows 原生测试交给 CI；没有在 Windows 真机上按过。
