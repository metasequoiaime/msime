# Agent Note: Go 输入会话接线打字特效

Status: implemented

## Problem

Go 已有打字特效连击状态机，但 `engine-go.InputSession.TypingEffect` 仍每次进入 Rust ABI，导致纯状态反馈没有真正脱离 Rust owner。会话创建和 G5 表更新还必须保留 Rust 的严格 JSON 校验和字段覆盖语义。

## Decision

`engine-go` 在原生会话成功创建后读取已通过 Rust 构造校验的 `host_json` 顶层 `typing_effect`，并在 worker owner 上使用 Go 连击状态计算。`SetTables` 先调用 Rust 完成正式校验和替换，成功后才更新 Go 的特效设置并清零 Go 连击状态。缺少字段保持现值，显式空对象恢复默认值。Go 解析失败时保留原生 ABI 回退，未知字段和 null 不会被 Go 放行。

会话的 lifecycle feedback 标志和字段 traits 由成功的 `SetMode(InputModeLifecycle)`、`Focus(FocusTraits)` 调用同步到 Go。物理 `PRESS` 键和结果中明确带提交的调用在 Go owner 上按 Rust 的指针、安全字段、类别、重复键、全屏静音、失焦来源和宿主暂存标志计算特效位和可判定的 `sound_cue`，并写回 `InputResult`。提交反馈沿用 Rust 的来源判定，`InputCountsAsTyping` 只描述统计归属，不阻止生成文本的反馈。提交、选词和失焦等无法从 ABI 结果安全判定的情况继续走 Rust。

Rust 仍负责完整 host 文档和表的校验、输入派发反馈里的特效字段以及旧库兼容。这个切片只替换显式 `TypingEffect` 调用，生产接线仍由使用 `engine-go` 的 Go 宿主负责。

## Alternatives considered

继续调用 Rust 可以完全复用现有状态，但不会减少 native owner，因此不采用。

在 Go 重新实现整个 host_json 或 G5 解码器会复制 Rust 的未知字段、重复键和对象形状契约，因此不采用。

## Consequences

有效的新输入会话在显式打字特效调用、物理 `PRESS` 反馈和明确可判定的提交反馈上不再进入 Rust。Rust 校验失败或 Go 无法安全解析时仍保持原 ABI 路径。选词和失焦等需要更多派发事实的反馈仍由 Rust 计算，后续需要迁移这些事实并完成 golden 对照。
