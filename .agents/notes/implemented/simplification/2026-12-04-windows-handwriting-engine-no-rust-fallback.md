# Agent Note: Windows 手写引擎移除 Rust 回退

Status: implemented

## Problem

Windows 手写 `recognize` 请求已经由 Go 负责模型路径、语言和 stroke 校验，但缺少 `HandwritingEngine` 时仍把合法请求交给 Rust。这样 Engine 接线错误会被旧实现掩盖。

## Decision

合法中文 `recognize` 请求缺少 `HandwritingEngine` 时直接返回 `engine_unavailable`。非中文、未识别操作和其它 Windows 原生边界继续保持现有 Rust owner。

## Alternatives considered

- **继续回退 Rust。** 会让同一合法请求随 Engine 注入状态切换 owner，因此没有采用。
- **把缺少 Engine 当成空候选。** 会把依赖缺失误报为识别成功，破坏手写结果语义，因此没有采用。

## Consequences

Go 已完成校验的中文手写请求在 Engine 缺失时稳定返回 `engine_unavailable`，不会调用 Rust。Engine 可用时识别结果不变。

## Verification

修改 Windows 专属分支，运行 Go 静态检查、笔记门禁和差异检查。Windows 目标设备验收仍由平台 CI 覆盖。
