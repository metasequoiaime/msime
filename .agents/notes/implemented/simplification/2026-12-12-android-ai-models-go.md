# Agent Note: Android AI 模型列表统一走 Go Core

Status: implemented

## Problem

Android AI 模型列表请求已经优先调用 Go Core 的 `ai_models`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.aiModels`。模型列表因此可能来自不同的服务配置 owner。此前路由表还没有把基础 `ai_models` 列入 Android，导致带 `Context` 的 Java 调用在 Android 仍解析为 Rust。

## Decision

Android 的基础 `ai_models` 路由加入 Go Core。带 `Context` 的 AI 模型列表只接受 Go Core 的完整信封。Core 连接、协议或业务失败统一抛出既有 `ai_settings_invalid`，不递归调用无上下文 JNI 入口。无 `Context` 的兼容入口保持不变。

## Alternatives considered

保留回退可以在 Core 暂时不可用时继续查询模型，但会掩盖服务配置和网络策略的 owner 边界。把 Android 网络请求与页面状态一并迁入 Go 会跨越宿主网络和生命周期边界，超出本片。

## Consequences

Android 真实 AI 模型列表只有 Go Core 一个业务 owner。Core 不可用时调用方沿用错误处理，现有 AI 配置不被改写。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。新增 Android 构建标签测试覆盖默认 Go 路由与环境变量回退，但本机未配置 `ANDROID_SDK_ROOT`，Android 全量编译和设备验收未完成，不能据此宣称已在设备验证。
