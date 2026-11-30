# Agent Note: 桌面偏好读取入口迁到 Go

Status: implemented

## Problem

Go `prefs` 区域已经实现 `load_preferences` 的同目录缓存读取和 `try_load_preferences` 的非阻塞锁读取，但两个入口仍全部由 Rust 路由，桌面设置进程无法使用 Go 偏好层。

## Decision

在 macOS、Linux 和 Windows 将 `load_preferences`、`try_load_preferences` 默认路由到 Go，Android 和 iOS 继续 Rust。沿用现有 `PreferencesStore.LoadReusing`、`TryLoad`、偏好响应格式和 `MSIME_CORE_ROUTE` 逐方法回退。

## Alternatives considered

继续保留 Rust 可以避免路由变更，但会让桌面偏好读取继续使用另一份实现。复制一套读取缓存到新的 handler 会破坏 `prefs` 已有的跨进程锁和未知字段处理，因此没有采用。

## Consequences

桌面设置入口共用 Go 偏好读取、缓存和文件锁逻辑，移动端调用边界保持不变。Go 侧未知键诊断仍按既有实现取走路径但没有独立诊断接收端，Windows 真机偏好 UI 本轮未执行。

## Verification

新增桌面实际 Router 调用和逐方法 Rust 回退测试。`go test ./core/...`、svc/router race、vet、Android arm64 与 Windows 目标测试编译和 `git diff --check` 通过。
