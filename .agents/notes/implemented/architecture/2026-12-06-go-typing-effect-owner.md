# Agent Note: Go 打字特效连击 owner

Status: implemented

## Problem

打字特效的连击计数只依赖事件编号、空闲时间和插件设置，却仍由 Rust runtime 保存。Go 输入反馈路径需要复用同一计数和等级答案位，不能让不同宿主各自实现。

## Decision

新增 `core/input/typingeffect`，按正式 ABI 事件常量实现 `Advance`。它保留三秒空闲重置、退格重置、提交和自动重复不计数、10/25/50/100 等级、16 位饱和、样式位、等级提升位和静音抑制音效位。状态由调用方持有，包本身不访问文件、词库或输入候选。

## Alternatives considered

继续让 Go 经 C ABI 调 Rust 计算可以复用当前实现，但每次输入反馈都会保留 Rust owner，Go 宿主也无法独立测试连击状态，因此不采用。

把音效播放和宿主绘制一起迁移会混入平台 UI 行为，超出这个纯状态切片，因此不采用。

## Consequences

Go 具备与 Rust ABI 对齐的连击答案计算，测试覆盖重置、里程碑、静音和饱和。`core/input.NewPunctuationSession` 已在输入会话的 `TypingEffect` 入口接入该 owner，设置从会话偏好的 `plugins` 段或顶层 `typing_effect` 文档读取，G5 表更新也会覆盖设置，Rust 仍保留给其它未迁移的反馈路径。
