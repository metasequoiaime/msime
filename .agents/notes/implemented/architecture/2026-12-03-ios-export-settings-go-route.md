# Agent Note: iOS 设置文档导出入口迁到 Go

Status: implemented

## Problem

Go 已实现 `export_settings` 的偏好读取和设置文档导出，iOS 仍通过 Rust dispatcher 调用。偏好读取和写入链路已经迁到 Go，文档导出继续留在 Rust 会让 iOS 的设置文档路径分裂。

## Decision

iOS 将 `export_settings` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`ios`，Android 继续使用 Rust。保留 `MSIME_CORE_ROUTE=export_settings=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会使设置文档导出和 Go 的偏好存储使用两套实现。一次性迁移文档导入会扩大写入验证范围，因此本切片只迁移导出入口。

## Consequences

iOS 设置文档导出使用 Go 的 `settingsdoc.ExportDocument` 和 `PreferencesStore`。Android、设置文档导入、HarmonyOS 相关入口和其他平台行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSExportSettingsRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
