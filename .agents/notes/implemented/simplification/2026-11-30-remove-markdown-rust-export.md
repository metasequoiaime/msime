# Agent Note: 删除 Markdown 的 Rust 导出

Status: implemented

## Problem

`markdown_to_html` 已由 Go 的 `core/svc` 提供，路由表默认在桌面和 Android 交给 Go。Host API 仍保留一个没有真实调用方的 `msime_client_markdown_to_html` C 导出、Rust dispatch 行和重复的 ABI 测试。

## Decision

删除 `msime_client_markdown_to_html` 的 Rust 导出、C 头文件声明、Rust dispatch 行和重复的 Host API 测试。Rust notices 继续复用 client-services 的 Markdown 渲染器生成通知缓存中的 HTML，Go wire 方法继续由 `core/markdown` 提供。重新生成 Host API 导出清单，保留 Go 路由和其行为测试。

## Alternatives considered

- 保留 C 导出作为旧宿主兼容入口。导出清单没有真实进程调用方，保留它会继续暴露一条已经由 Go 接管的 Rust 业务入口，因此不采用。
- 删除 notices 内部的 Rust Markdown 渲染器。通知缓存仍由 Rust Host API 负责，内部渲染不属于本次无调用方 C 导出清理，因此保留。

## Consequences

Host API 不再声明或导出这个 Markdown C 函数，旧的 Rust fallback 也不能通过 dispatch 回退。Go 路由和 `core/markdown` 测试继续覆盖请求边界、链接协议和 HTML 输出。通知读取仍能在 Rust Host API 内生成 HTML，直到 notices 本身迁到 Go。
