# Agent Note: Go 接管临时日文入口门禁

Status: implemented

## Problem

临时日文 `R` 模式的候选读取已经接入 Go，但首个 `Shift+R` 入口和连续大写屏障仍由 Rust 每次判断。入口开关可以由会话宿主文档和当前视图独立判断。

## Decision

`japaneseSession` 读取 `local_modes.temporary_japanese` 与 `shift_letter_entry`，在空闲中文会话的首个 `Shift+R` 前执行 Go 门禁。连续大写中的后续大写字母交还宿主，已有组字、本地模式、改字、专用英文或日文方案状态继续交给底层会话。临时日文的模型查询、候选排序、状态切换、选择和提交仍由 Engine 维护。

## Alternatives considered

复制日文模型加载和罗马字状态机会重复资源生命周期与输入规则，因此不在这一片处理。

只迁移候选读取会让入口开关仍依赖 Rust，不能覆盖 Go 已经能判断的入口边界。

## Consequences

Go 会话现在能在正式输入前处理临时日文入口开关和连续大写屏障，底层继续拥有日文模式的实际状态和候选语义。未运行 Rust/native 完整构建、真实动态库、编辑器或设备验收。
