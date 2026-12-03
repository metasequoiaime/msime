# Agent Note: 语音服务商切换补丁迁到 Go

Status: implemented

## Problem

`voice_provider_update` 仍由 Rust provider settings 计算 ASR/润色服务切换补丁。它只处理 token 槽位、默认端点/模型和字段清空策略，但设置进程仍依赖 Rust。

## Decision

在 `core/providers/voice` 复刻 ASR 与润色两张目录的槽位规则、离线 `system`/`local` provider、`fill_defaults`/`clear` 策略和可选字段序列化。`core/svc/voice_update.go` 保留 1 MiB 请求边界与 `invalid voice request` 错误。`voice_provider_update` 在 macOS、Linux、Windows、Android 和 iOS 默认路由到 Go，HarmonyOS 继续 Rust，逐方法 Rust 回退继续有效。

## Alternatives considered

- **继续由 Rust provider settings 处理**：会让语音服务切换继续依赖 Rust，无法和已迁移的 Go 目录共享规则。
- **始终返回 endpoint/model 字段**：会改变 `clear` 同 provider 时省略字段的补丁契约，调用方可能误清空现有值。

## Verification

- provider 测试覆盖 token 槽位、ASR 离线 provider、clear 策略和独立副本。
- svc 测试覆盖 local ASR 补丁和可选空字段的序列化。
- Router 入口测试覆盖默认 Go 路由和 Rust 回退。
- Go 1.27.3 下 voice、AI、svc、router 普通/race、vet、Windows 交叉编译和 `git diff --check` 通过。

## Consequences

桌面和 iOS 设置进程可由 Go 生成语音服务切换补丁。语音网络请求、凭据保存、设备和本地模型操作仍待后续迁移。HarmonyOS 仍使用 Rust 入口。

## Existing notes audit

检索 `voice_provider_update`、`ProviderFieldPolicy`、`ProviderService` 和语音 provider slots 相关笔记，没有发现需要覆盖的旧决定或冲突提案。
