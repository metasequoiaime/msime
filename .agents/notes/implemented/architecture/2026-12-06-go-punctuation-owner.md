# Agent Note: Go 标点策略 owner

Status: implemented

## Problem

输入引擎的中文标点策略只包含固定映射、交替引号、书名号嵌套和宿主自动补全后的计数调整。它目前和完整 Rust 输入会话放在一起，Go 输入路径无法复用这段纯状态逻辑。

## Decision

新增 `core/input/punctuation`，按共享 `shared/contracts/punctuation/policy.json` 提供 `Policy`。Go 实现保留标点样式、顿号开关、引号撤销窗口、书名号嵌套和 `BalanceAfterAutoClose` 的状态语义。`core/input.NewPunctuationSession` 在已有会话外接管空闲、中文标点模式下的契约标点，组字中、专用英文、非中文方案和显式 ASCII 标点继续交给底层会话。

## Alternatives considered

继续从 Go 调 Rust 的标点入口实现成本最低，但 Go 输入路径仍会为一次纯状态操作跨语言调用，因此不采用。

一次性翻译整个 Rust `InputSession` 可以同时接管标点，但会把数据库、候选排序和脚本状态带入未完成的 Go 实现，无法用当前切片验证，因此不采用。

## Consequences

Go 现在有一份可独立测试的标点状态机，并由输入会话 wrapper 接管空闲中文方案的契约标点。wrapper 通过底层 View 判断组字状态和方案，组字中的 `InputKeyPunctASCII` 仍交给 Rust 处理，专用英文的空闲全角标点由 Go 直接转换，英文字母和专用英文数字仍交给 Rust 的候选/吞键逻辑，空闲英文标点、未映射标点、显式 ASCII 标点、数字、空格、回车、退格、删除、光标移动、翻页、成对标点平衡和所有只对组字/候选有意义的命令则由 Go 返回可回退结果。Caps Lock 模式值由 Go 规范化，实际每键状态仍从 `KeyEvent.CapsLock` 读取。偏好重载成功后只替换标点配置，不重置引号交替和书名号嵌套状态。当前验证覆盖 Go 单测和 owner 接线，未运行真实宿主 golden、Linux 编辑器或其他平台设备验收。
