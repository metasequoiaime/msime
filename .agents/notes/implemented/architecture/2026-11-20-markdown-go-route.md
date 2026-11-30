# Agent Note: Markdown 转 HTML 入口迁到 Go

Status: implemented

## Problem

`markdown_to_html` 是公告正文的无状态入口。请求仍直接穿过 Rust dispatch，Go core 无法在统一 wire 层先执行大小和参数边界检查。

## Decision

macOS、Linux、Windows 和 Android 的 Go router 默认接收 `markdown_to_html`。Go 严格按 Rust dispatch 的 `Text` 参数解码，拒绝空参数、非字符串 JSON 和超过 256 KiB 的 UTF-8 文本，然后把原始 JSON 字符串交给 Rust 的 `pulldown-cmark` 渲染器。iOS、HarmonyOS 原生入口继续由 Rust 直接处理，`MSIME_CORE_ROUTE` 仍可逐方法回退。

Markdown 渲染暂不在 Go 重写。`pulldown-cmark` 的 HTML 字节输出和链接、图片、原始 HTML 安全策略需要兼容实现，不能用不等价的轻量解析器替换。

## Alternatives considered

- 在 Go 中直接引入新的 Markdown 依赖。会扩大 Go core 的依赖和分发面，且尚未证明输出能逐字节匹配 Rust。
- 在 Go 中实现一个简化 Markdown 解析器。会改变公告的列表、链接、图片和 HTML 转义行为。
- 继续让请求绕过 Go。行为保持不变，但 Go core 无法统一入口边界。

## Consequences

Go 入口现在统一执行请求形状和 256 KiB 上限，Rust 仍是唯一 Markdown 渲染实现。没有改变公告内容、缓存格式、链接安全策略或平台原生调用路径。

## Verification

- `gofmt -w` 处理新增 Go 文件
- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router/...`
- Windows 无 cgo 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
