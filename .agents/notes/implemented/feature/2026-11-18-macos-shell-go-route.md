# Agent Note: macOS shell 入口切到 Go 路由

Status: implemented

## Problem

Go 已经实现 macOS `open_directory` 和 `open_input_source_settings` 的参数校验、目录安全创建和 `/usr/bin/open` 调用适配，但路由表仍把两个方法交给 Rust。

## Decision

在 macOS 上把两个方法路由到 Go。真实 Router 入口测试只发送相对路径和未知字段，确认默认 Go 路由和逐方法 Rust fallback，不创建目录、不启动 Finder、不打开系统设置。其它会读取 defaults 或直接打开系统设置的 macOS 方法继续保留 Rust。

## Alternatives considered

继续保留 Rust 会让现有 Go shell 适配器闲置。用合法参数做 Router 测试会启动用户界面程序，因此采用前置拒绝路径，系统调用行为继续由注入式 svc/platform 测试覆盖。

## Consequences

macOS 设置进程的目录和输入源设置入口由 Go 负责，实际系统程序启动仍集中在 Go platform 适配器，问题时可逐方法回退 Rust。

## Verification

运行远端 macOS 的 router、svc 和 platform Go vet/race，路由生成测试及 Linux/Windows 交叉 vet。Finder 和系统设置未在 Router 入口测试中启动。
