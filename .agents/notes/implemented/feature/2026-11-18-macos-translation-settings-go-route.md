# Agent Note: macOS 翻译语言设置入口切到 Go 路由

Status: implemented

## Problem

Go 已经实现 `macos.open_translation_language_settings` 的 URL 和系统打开适配，但路由表仍把入口交给 Rust。

## Decision

在 macOS 上把该方法路由到 Go，保留逐方法 Rust 回滚。Router 入口只验证默认路由状态和显式回滚，不打开真实系统设置。

## Alternatives considered

继续保留 Rust 会让已有 Go 入口闲置。用合法调用验证会打开用户的系统设置，因此采用不触发副作用的路由状态测试。

## Consequences

macOS 设置进程的翻译语言设置入口由 Go 负责，实际系统打开仍由现有 platform 适配器执行，问题时可回退 Rust。

## Verification

运行远端 macOS router、svc 和 platform Go vet/race，路由生成测试及 Linux/Windows 交叉 vet。系统设置未在测试中打开。
