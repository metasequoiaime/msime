# Agent Note: iOS 辅助码方案入口迁到 Go

Status: implemented

## Problem

Go 已经实现 `helpcode_schemas` 的资源目录和状态根目录校验，iOS 仍因路由范围限制调用 Rust dispatcher。iOS 设置页读取自定义辅助码表时因此没有复用现成的 Go 边界。

## Decision

iOS 将 `helpcode_schemas` 默认切换到 Go。Go 继续使用已有绝对路径校验、长度限制和 `prefs.ListCustomHelpcodeSchemasIn`，不新增 iOS ABI，也不复制插件或持久化逻辑。保留 `MSIME_CORE_ROUTE=helpcode_schemas=rust` 逐方法回退，Android 和其他平台保持原路由范围。

## Alternatives considered

继续让 iOS 使用 Rust 可以避免修改路由表，但会保留同一资源扫描入口的两套边界。为 iOS 新增专用 ABI 会扩大公共契约，而该入口只访问已经由 Go 传入的路径，因此没有采用。把辅助码目录扫描复制到 Swift 会产生平台分叉，无法与桌面和 Android 的路径规则保持一致，因此没有采用。

## Consequences

iOS 与桌面共用 Go 的请求校验和辅助码目录扫描，错误码和回退开关保持现有约定。该切片不改变文件格式、插件内容或资源来源。本机未运行 iOS UI 真机验收。

## Verification

- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `GOTOOLCHAIN=go1.27.4 GOOS=ios GOARCH=arm64 CGO_ENABLED=1 go test -c -o /dev/null ./core/router`
- `pnpm run verify-notes`
- `git diff --check`
