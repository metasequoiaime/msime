# Agent Note: 手写识别 engine 移到 Go

Status: implemented

## Problem

Go 的 `HandwritingEngine` 已经负责桌面手写请求的校验、分格和宿主接线，但 `core/engine.Engine.HandwritingLocal` 仍把单字识别请求序列化后交给 Rust C ABI。这样 NSGo 的手写业务仍依赖 Rust engine dispatcher，Go 只拥有外围编排。

## Decision

在 `core/handwriting` 中实现与 Rust Zinnia 移植一致的模型解析、笔画归一化、特征提取、稀疏权重分类和候选排序。`core/engine.Engine.HandwritingLocal` 直接调用这个 Go recognizer。模型路径仍只接受宿主已经校验的随包模型路径，C ABI 保留给非 Go 调用方，不再作为 Go 业务路径的识别 owner。

## Alternatives considered

- 继续让 Go 通过 `crates/engine-capi` 调 Rust。改动最小，但 Rust 仍拥有 Go 手写请求的核心推理，无法完成 engine 迁移。
- 在 Go 中调用系统 OCR 或 Android/iOS 平台识别器。结果、模型格式和候选排序会改变，也无法复用桌面 Zinnia 模型，因此不采用。

## Consequences

桌面 Go engine 不再为手写识别构造 JSON 或调用 Rust C ABI，模型解析和推理逻辑由 Go 包测试。现有 C ABI 和 Rust 实现仍保留给 C/C++ 与非 Go 宿主，平台原生手写实现继续按各自宿主边界工作。当前验证覆盖合成模型、Go 包行为、Windows amd64 交叉编译和服务接线，真实 26.8 MB 模型的 golden 对照和各平台产品验收仍需后续补跑。
