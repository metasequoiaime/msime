# Agent Note: macOS 本地翻译语言查询切到 Go 路由

Status: implemented

## Problem

Go 已经实现 `macos.on_device_translation_languages` 的 edition 解析和 defaults 查询，但路由表仍把它交给 Rust。

## Decision

在 macOS 上把该只读方法路由到 Go，保留逐方法 Rust 回滚。合法调用会读取用户 defaults，Router 入口测试只验证默认路由状态和显式 Rust 回滚，不读取真实用户环境。打开系统设置的方法仍保留 Rust。

## Alternatives considered

继续保留 Rust 会让已有 Go 翻译语言查询闲置。为验证合法响应而读取当前用户 defaults 会让测试依赖机器状态，因此把行为验证留给已有注入式 svc/platform 测试。

## Consequences

macOS 设置进程的本地翻译语言查询由 Go 负责，系统设置打开入口保持 Rust。出现回归时可用 `MSIME_CORE_ROUTE=macos.on_device_translation_languages=rust` 回退。

## Verification

运行 macOS router、svc 和 platform Go vet/race，路由生成测试及 Linux/Windows 交叉 vet。Router 入口未读取用户 defaults，合法响应继续由注入式测试覆盖。
