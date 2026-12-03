# Agent Note: 桌面候选释义查询切到 Go 路由

Status: implemented

## Problem

`candidate_gloss_request` 仍直接从路由进入 Rust，桌面 Go 核心没有候选释义查询的适配边界。候选释义读取会使用 Engine 的发布词库、用户释义库、离线语言词库和补充资源，不能在 Go 中打开这些文件或复制缓存实现。

## Decision

桌面三平台把 `candidate_gloss_request` 路由到 Go。Go 只负责 wire 参数解码、请求和资源路径的字节上限以及适配器选择。NSGo 的 `libmsime_host_api` transport 绑定现有 `msime_client_candidate_gloss_request`，由 Rust Engine 保留路径校验、释义缓存、词库优先级和结果 envelope。没有直连适配器的 bridge、移动宿主和显式回退继续调用 Rust。

适配器返回完整 envelope，Go 不重复定义候选释义结果或过滤规则。请求超过 262144 字节、资源路径超过 4096 字节时在 Go 边界返回原有 `invalid candidate gloss buffer`。

## Alternatives considered

- **继续让候选释义走 Rust** — 行为风险最低，但桌面 Go 路由仍缺少释义冷路径，无法统一适配器和回退测试，因此没有采用。
- **在 Go 中读取 SQLite 和离线词库** — 违反 Go 不直接打开 Engine SQLite 的架构边界，也会与 Rust 的缓存和目录锁形成两份连接，因而没有采用。
- **先新增 Engine G8 `gloss_request` ABI** — 这是最终完整迁移所需的方向，但本切片只迁路由和桌面接缝，避免在没有完成 ABI 设计、动态/静态绑定和移动调用方盘点前引入半成品协议。

## Consequences

- 桌面请求默认经过 Go。旧的 Rust fallback 事实由[桌面释义适配器移除 Rust 回退](2026-11-21-gloss-adapter-fallback-removal.md)取代。
- 释义数据和缓存的所有权仍在 Rust Engine。Go 单测覆盖注入适配器、Rust 回退和资源路径边界，桌面真机或真实编辑器验收尚未执行。

iOS 后续切换到 Go 的范围见[2026-12-03 iOS 候选释义查询入口迁移](2026-12-03-ios-candidate-gloss-go-route.md)。
