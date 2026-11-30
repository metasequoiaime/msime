# Agent Note: 遥测授权读取入口迁到 Go

Status: implemented

## Problem

`telemetry_consent` 的授权读取仍由 Rust host-api 处理，而 Go 已经移植偏好中的 usage reporting consent 和独立 Reporting Authority。桌面设置进程和接收沙箱的本地读取可以共用这些锁与文档校验。

## Decision

`telemetry_consent` 在 macOS、Linux 和 Windows 默认由 Go 处理目录授权读取、`authority_directory` 只读状态和带 `publication` 的权威发布。Go 复用 `PreferencesStore.UsageReportingConsent`、edition 选择、`authority.Authority.WithCurrent` 和 `authority.Authority.PublishFrom`，保持 `{enabled, epoch, since_unix_ms}`、暂停状态和 `directory`/`edition` 互斥边界。移动端仍保留 Rust 回退。

Go 入口不在读取路径初始化新的授权历史，只有现有偏好授权状态才返回 enabled。权限目录、偏好目录和 JSON 大小在本地先校验。

## Alternatives considered

重新实现 authority.json 的锁和校验会产生第二份跨沙箱授权协议，破坏已经移植的 `core/prefs/authority` 所有权，因此复用 `PublishFrom` 完成发布。继续把 publication 留在 Rust 会让桌面发布者仍绕过 Go 路由和已存在的共享实现，因此没有采用。

## Consequences

桌面授权读取、状态轮询和发布写入可以走 Go，复用同一 authority 锁顺序、policy digest 和偏好锁语义。移动宿主继续由 Rust 保护。

## Verification

- `go test ./core/svc -run 'TestTelemetryConsent'`
- `go test -race ./core/svc -run 'TestTelemetryConsent'`
- `go vet ./core/svc`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

授权依赖的 Go 偏好与 authority 移植见 [偏好授权实现](../../../../core/prefs/authority/authority.go)。
