# Agent Note: iOS 设置文档导入入口迁到 Go

Status: implemented

## Problem

Go 已实现 `import_settings` 的设置文档解析、偏好合并和 compare-and-swap 写入，iOS 仍通过 Rust dispatcher 调用。设置文档导出和通用偏好保存已经迁到 Go，导入入口继续留在 Rust 会让 iOS 的设置文档链路分裂。

## Decision

iOS 将 `import_settings` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`ios`，Android 继续使用 Rust。保留 `MSIME_CORE_ROUTE=import_settings=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会使文档导入和 Go 的设置文档导出、偏好保存使用两套实现。一次性迁移设置宿主专用保存入口会扩大验证范围，因此本切片只迁移通用导入入口。

## Consequences

iOS 设置文档导入使用 Go 的 `settingsdoc.ImportDocument` 和 `PreferencesStore.Save`。Android、HarmonyOS 相关入口、设置宿主专用保存入口和其他平台行为不变，出现回归时可按方法回退 Rust。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSImportSettingsRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
