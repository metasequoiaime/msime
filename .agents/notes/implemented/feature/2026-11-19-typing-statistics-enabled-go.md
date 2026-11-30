# Agent Note: 打字统计开关读取入口迁到 Go

Status: implemented

## Problem

Go 已经实现了 `typing_statistics_enabled` 对 `typing-statistics.json` 的私有目录、锁、大小限制和布尔值读取，但路由只覆盖 Android，桌面仍从 Rust 读取同一份状态。

## Decision

将 `typing_statistics_enabled` 在 macOS、Linux、Windows 和 Android 默认路由到 Go，iOS 保留 Rust。请求和 i32 返回形状、缺失文件返回 0、损坏文件返回 `invalid` 以及逐方法 `MSIME_CORE_ROUTE` 回退保持不变。

## Alternatives considered

继续按平台分裂会让桌面和 Android 对同一持久化文档使用两套读取规则。复制一份桌面专用读取器会重复锁和文件权限实现，因此没有采用。

## Consequences

四个平台共用 Go 的只读统计开关读取，macOS 的 `typing_statistics` 写入和通知 hook仍由 Rust 承担。iOS 原生边界保持 Rust，Windows 真机统计 UI 本轮未执行。

## Verification

现有 svc 边界测试、扩展后的桌面/Android Router 实际入口和 Rust 回退测试通过。`go test ./core/...`、svc/router race、vet、Android arm64 与 Windows 目标测试编译和 `git diff --check` 通过。
