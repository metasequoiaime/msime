# Agent Note: 桌面释义缓存写入切到 Go 路由

Status: implemented

## Problem

桌面 NSGo 核心已经在 Go 中处理多个服务入口，但 `translation_gloss_save` 仍从路由直接进入 Rust。设置进程因此无法把这项服务纳入 Go 的依赖注入、路由回退和边界测试。释义缓存的实际目录维护和 Engine 写入仍属于现有 `host-api`，不能在 Go 里复制一套存储实现。

## Decision

桌面三平台把 `translation_gloss_save` 路由到 Go。Go 负责 wire 参数解码、请求大小边界和依赖选择。桌面 `host-api` transport 通过 `msime_client_translation_gloss_save` 提供窄适配器，继续由现有 Rust Engine 完成目录租约、过滤、格式化和原子写入。没有该适配器的 stdio bridge、移动宿主和显式 Rust 回退继续使用原 Rust 方法。

适配器返回 host-api 的完整 envelope，Go 不重新定义 `saved` 结果模型，也不改变 Rust 的错误文本和过滤规则。请求超过 `131072` 字节时在 Go 边界直接返回原有的 `invalid translation persistence buffer`。

## Alternatives considered

- **继续让 `translation_gloss_save` 走 Rust** — 不增加接线风险，但 Go 核心仍缺少桌面释义入口，无法验证路由与适配器生命周期，因此没有采用。
- **在 Go 中直接实现释义文件写入** — 可以去掉一次 host-api 调用，但需要复制 Engine 的目录锁、维护租约、过滤和持久化规则，后续 Rust 与 Go 会发生双实现漂移，因此没有采用。
- **让 Go 先解码全部翻译规则再逐条调用 Engine** — 当前 Engine C ABI 没有逐条保存释义的导出，新增一套 ABI 会扩大本切片的边界。保留现有批量 host-api 导出，等 Engine 冷路径 ABI 定型后再拆分。

## Consequences

- 桌面请求默认经过 Go 路由。旧的 Rust fallback 事实由[桌面释义适配器移除 Rust 回退](2026-11-21-gloss-adapter-fallback-removal.md)取代。
- 释义缓存的实际存储所有权仍在 Rust，移动端和没有 host-api 适配器的调用方行为不变。
- Go 单测覆盖注入适配器、Rust 回退和请求大小边界。桌面真机或真实编辑器验收尚未执行，本切片没有把它标记为已完成真机验证。

iOS 后续切换到 Go 的范围见[2026-12-03 iOS 释义缓存写入入口迁移](2026-12-03-ios-translation-gloss-save-go-route.md)。
