# Agent Note: 移动语音状态纯逻辑迁到 Go

Status: implemented

## Problem

`mobile_voice_status`、`mobile_voice_polish_status` 和 `mobile_voice_policy` 仍由 Rust provider 返回设置页状态文案与服务策略。三者只做字符串和布尔值计算，不访问设备、凭据、文件或网络。

## Decision

在 `core/providers/voice/status.go` 复刻系统识别、云端凭据、本地模型、润色状态和豆包旧鉴权规则。`core/svc/voice_status.go` 保留严格参数形状和 null 状态字段，三个方法在 macOS、Linux、Windows 默认路由到 Go，移动端仍保留 Rust 直到真机覆盖补齐，逐方法 Rust 回退继续有效。

## Alternatives considered

- **继续从 Rust provider 读取状态**：会让设置页的纯文案计算继续跨语言调用，无法推进 provider 业务迁移。
- **在设置页面各自判断文案**：会复制 Android、iOS 与桌面共用的状态规则，导致平台间状态漂移。

## Verification

- provider 测试覆盖云端、系统、本地模型、润色和 policy 分支。
- svc 测试覆盖状态文案与 policy envelope。
- Router 入口测试覆盖三个方法的默认 Go 路由和批量 Rust 回退。
- Go 1.27.3 下 voice、svc、router 普通/race、vet、Windows 交叉编译和 `git diff --check` 通过。

## Consequences

桌面设置进程可由 Go 计算移动语音状态。移动语音配置、凭据、设备和本地模型操作仍待后续迁移，移动端默认继续由 Rust 处理。

## Existing notes audit

检索 `mobile_voice_status`、`mobile_voice_polish_status`、`mobile_voice_policy` 和 provider 状态文案相关笔记，没有发现需要覆盖的旧决定或冲突提案。
