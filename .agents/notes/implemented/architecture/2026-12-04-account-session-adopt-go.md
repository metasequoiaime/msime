# Agent Note: 账号会话采用迁到 Go

Status: implemented

## Problem

目录模式的 `session_adopt` 是账号入口中最后一个完整由 Rust 处理的复合操作。它在两个沙箱之间采用登录会话或匿名会话，涉及刷新锁、会话代次、旧布局兼容和匿名身份文件，继续留在 Rust 会让同一目录账号生命周期跨两套实现。

## Decision

Go 在 `core/account` 实现 `Session.AdoptSession` 和 `Session.AdoptAnonymousSession`，复用现有会话编解码、私有文件校验和刷新锁。Go 入口只接受目录模式，读取发布会话和可选匿名身份后，在本地锁内按 `user.id`、`expires_at`、发布来源和会话类型决定采用、清除或保持。发布文件沿用目录模式的防符号链接、权限和属主检查，鸿蒙发布文件按有效 uid 校验。匿名身份在采用时与会话一同替换，写会话失败会恢复原身份。注入的 `session_store` 请求和旧的 `legacy_directory` 组合仍按原契约拒绝。

## Alternatives considered

- **继续让 Rust 处理 `session_adopt`。** 这能直接复用现有实现，但会保留账号目录生命周期的跨语言边界，且 Go 其余会话操作已经无法观察采用结果，因此没有采用。
- **在服务层复制一套文件读写和锁逻辑。** 这样可以绕开 `core/account`，但会重复私有文件权限、旧布局和刷新锁规则，容易与现有登录和刷新路径分叉，因此没有采用。

## Consequences

目录模式的 `session_adopt` 不再调用 Rust，登录会话、匿名会话和匿名身份采用共享 Go 的会话状态与错误映射。`session_store` 仍不提供该操作，宿主注入存储的 ABI 和 Rust 注册表不变。会话采用规则现在同时受 Go 单测和现有文件兼容测试约束。

## Verification

新增账号采用、清除、不可读本地会话和匿名身份跟随测试。运行 `go test ./core/account ./core/svc`、`go vet ./core/account ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
