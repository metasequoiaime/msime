# Agent Note: 桌面偏好维护入口迁到 Go

Status: implemented

## Problem

Go `prefs` 区域已经实现 `save_preferences`、`restore_default_preferences`、`recover_preferences` 和 `repair_preferences`，但桌面原始入口仍由 Rust 路由，Linux 的 runtime-options post hook 也无法覆盖这些 Go 写入结果。

## Decision

在 macOS、Linux 和 Windows 将四个偏好维护入口默认路由到 Go，Android 和 iOS 继续 Rust。四个入口沿用 `PreferencesStore` 的 CAS、默认值恢复、损坏备份和修复逻辑，Linux `GoRouted` post hook 继续发布 runtime-options。`MSIME_CORE_ROUTE` 仍可逐方法回退到 Rust。

## Alternatives considered

只迁移 `settings.save_preferences` 会让原始 `save_preferences` 与恢复入口继续分裂，桌面原生调用仍绕过 Go。复制新的维护 handler 会重复已经完成的偏好存储和备份实现，因此没有采用。

## Consequences

桌面设置文档、读取、保存、恢复和修复入口现在共用 Go 偏好存储。Android/iOS 的原生服务调用边界保持 Rust，Windows 真机偏好维护 UI 本轮未执行。

## Verification

新增四个桌面 Router 实际调用和逐方法 Rust 回退测试。`go test ./core/...`、svc/router race、vet、Android arm64 与 Windows 目标测试编译和 `git diff --check` 通过。
