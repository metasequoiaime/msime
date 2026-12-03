# Agent Note: iOS 诊断包入口迁到 Go

Status: implemented

## Problem

Go 已实现 `diagnostic_bundle` 的请求校验和诊断包构建，iOS 设置页仍经 Rust dispatcher 调用。iOS 的开发者诊断入口因此没有使用共享 Go 处理逻辑。

## Decision

iOS 将 `diagnostic_bundle` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`，并保留 `MSIME_CORE_ROUTE=diagnostic_bundle=rust` 的逐方法回退。Go 继续负责状态目录、来源清单、脱敏配置和目标文件的边界校验，诊断包中的文件读取与压缩由共享诊断模块完成。

## Alternatives considered

继续让 iOS 使用 Rust 可以避免路由表改动，但会使同一诊断包契约在 iOS 与其他设置宿主采用不同 dispatcher。把 iOS 崩溃记录采集也迁入 Go 会扩大平台文件采集范围，本切片只迁移现有共享入口。

## Consequences

iOS 与桌面、Android 共用 Go 的诊断包请求校验和构建逻辑，出现问题时可按方法回退 Rust。HarmonyOS 的现有路由保持不变。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSDiagnosticBundleRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
