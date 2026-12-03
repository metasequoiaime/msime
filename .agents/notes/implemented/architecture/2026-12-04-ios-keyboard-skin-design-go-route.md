# Agent Note: iOS 键盘皮肤设计入口迁到 Go

Status: implemented

## Problem

Go 已经实现 `keyboard_skin_design` 的目录、模板、背景和对比度计算，iOS 仍因路由范围限制继续调用 Rust dispatcher。这样同一个无状态纯计算入口在 Android 使用 Go，在 iOS 却保留了重复边界。

## Decision

iOS 将 `keyboard_skin_design` 默认切换到 Go。Go 继续使用已有嵌入目录和 `prefs.TouchKeyboardSkinDesign` 校验，不新增 iOS ABI，也不复制 Rust 的持久化或输入会话状态。保留 `MSIME_CORE_ROUTE=keyboard_skin_design=rust` 逐方法回退，其他平台路由范围不变。

## Alternatives considered

继续让 iOS 使用 Rust 可以避免修改路由表，但会让已有 Go 纯计算实现无法复用。为 iOS 新增专用 ABI 会扩大公共边界，而该方法不依赖宿主资源、文件或会话状态，因此没有采用。复制一套 Swift 计算逻辑会产生第三份实现，无法保证与 Go 和 Rust 的校验规则一致，因此没有采用。

## Consequences

iOS 与桌面、Android 共用 Go 的请求校验、目录数据和设计计算，异常时仍可按方法回退 Rust。没有新增文件格式、网络请求或平台状态。iOS 静态宿主链接不受影响，因为该切片不需要额外 ABI。

## Verification

- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `GOTOOLCHAIN=go1.27.4 GOOS=ios GOARCH=arm64 CGO_ENABLED=1 go test -c -o /dev/null ./core/router`
- `pnpm run verify-notes`
- `git diff --check`

本机未运行 iOS 真机或模拟器 UI 验收。
