# Agent Note: AI 服务商切换补丁迁到 Go

Status: implemented

## Problem

`ai_provider_update` 仍由 Rust provider catalog 计算服务商切换补丁。它只处理当前字段、端点/模型槽位和默认值，不访问网络、凭据或文件，但设置进程仍依赖 Rust。

## Decision

在 `core/providers/ai` 复刻服务商切换规则：保存旧 provider 的自定义端点和模型槽位、读取新 provider 槽位、空槽使用目录默认值、按 AI endpoint 校验决定 `enabled`，并拒绝未知或超限字段。`core/svc/ai_update.go` 保留 16 KiB 请求边界和 `ai_invalid` 错误。`ai_provider_update` 在 macOS、Linux、Windows、Android 和 iOS 默认路由到 Go，HarmonyOS 继续 Rust，逐方法 Rust 回退继续有效。

## Alternatives considered

- **继续由 Rust provider catalog 处理**：会让 AI 设置切换的纯业务规则继续留在 Rust，无法和已迁移的 Go 目录、端点校验共享实现。
- **只更新 provider 和默认字段，不保存槽位**：会丢失用户的自定义端点和模型，改变设置页切换行为。

## Verification

- provider 测试覆盖默认槽位、自定义槽位往返、未知 provider、超限字段和不安全 endpoint 禁用。
- svc 测试覆盖完整 patch envelope。
- Router 入口测试覆盖默认 Go 路由和 Rust 回退。
- Go 1.27.3 下 provider、credentials、svc、router 普通/race、vet、Windows 交叉编译和 `git diff --check` 通过。

## Consequences

桌面和 iOS 设置进程可由 Go 计算 AI 服务商切换补丁。AI 网络请求、模型拉取和凭据处理仍待后续迁移。HarmonyOS 仍使用 Rust 入口。

## Existing notes audit

检索 `ai_provider_update`、`provider_update`、AI provider slots 和 `uses_token` 相关笔记，没有发现需要覆盖的旧决定或冲突提案。
