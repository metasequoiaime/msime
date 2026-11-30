# Agent Note: Android 移动语音配置解析迁到 Go

Status: implemented

## Problem

Android 键盘通过 `mobile_voice_configuration` 读取偏好中的识别服务、豆包握手头、润色服务和标点模式，但该入口仍由 Rust 读取偏好并解析 provider。此前 Android 的目录、状态和服务切换已经走 Go，实际键盘配置仍停在 Rust。

## Decision

在 Go core 中复用 `core/prefs` 的 PreferencesStore、`core/providers/voice` 的服务目录和 `core/providers/credentials` 的端点与豆包认证规则，完整返回 Android 既有的 camelCase 配置结构。路由只在 Android 切到 Go，iOS 和其它平台继续 Rust，逐方法回退保留。

## Alternatives considered

继续让 Android 键盘从 Rust 读取偏好会使已经迁移的 provider 规则保留第二个实现。把默认接口、模型和豆包头复制到 Java 会让设置页和键盘产生漂移，因此没有采用。

## Consequences

Go 入口读取同一份偏好文件并返回配置，不执行网络请求、不检查本地模型是否存在，也不记录返回中的凭据。Android Java 的传输和模型生命周期继续消费原有字段。

## Verification

provider、svc、router race 测试、Android arm64 vet 与交叉编译、最新 Android Router 套件，以及 Pixel 3 XL 真机上的默认配置与逐方法 Rust 回退测试通过。
