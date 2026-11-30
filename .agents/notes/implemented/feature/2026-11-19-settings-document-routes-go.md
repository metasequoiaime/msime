# Agent Note: 桌面设置文档入口迁到 Go

Status: implemented

## Problem

`export_settings` 和 `import_settings` 的 Go svc 实现已经复刻了设置文档导出、导入、修订号 CAS 和错误码，但路由仍全部指向 Rust，桌面设置应用无法使用已经完成的 Go 偏好文档层。

## Decision

在 macOS、Linux 和 Windows 将两个入口默认路由到 Go，Android 和 iOS 继续使用 Rust。Go 处理器沿用现有 `PreferencesStore`、`settingsdoc` 和 `FlagWritesPreferences` 描述，Linux 的 runtime-options post hook 继续通过 `GoRouted` 观察 `import_settings`。`MSIME_CORE_ROUTE` 仍可逐方法回退到 Rust。

## Alternatives considered

继续等待所有偏好入口一起切换可以减少路由表变更，但会让已完成的设置文档层长期无法被桌面宿主使用。把导入导出复制到新的 handler 会产生第二份文档校验和 CAS 逻辑，因此没有采用。

## Consequences

桌面导出与导入现在共用 Go 偏好存储和设置文档实现，保留现有请求形状、文件格式、修订冲突和剪贴板历史隔离规则。移动端的原生调用仍由 Rust 承担，Windows 真机的设置文档 UI 本轮未执行。

## Verification

Go svc/router 单测通过，新增桌面 Router 实际入口和逐方法 Rust 回退测试。`go test ./core/...`、目标包 race、vet、桌面目标测试编译、`git diff --check` 和 `pnpm run verify-notes` 通过。
