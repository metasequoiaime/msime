# Agent Note: 词库静态拒绝动作迁到 NSGo

Status: implemented

## Problem

桌面端 `dictionary` 请求中的 `queue_edit`、`import_personal`、`retry` 和 `dismiss_failure` 由 Rust 解析后只返回固定的能力边界错误。这些动作真正的队列实现属于移动端 `personal_dictionary` API，桌面请求本身没有 Engine 操作，却仍然经过 Rust fallback。

## Decision

NSGo 在 `core/svc/dictionary_static_errors.go` 严格解码这四种动作和 HostOptions，在参数合法时直接返回 Rust 原有的固定错误。未知字段、缺少必填字段、错误 Host API 版本和非法偏好仍按原请求解析顺序返回对应错误。`dictionaryKnownRustOperation` 不再把这四种静态拒绝动作标作 Rust 操作，真正可执行的个人词库队列仍由 `personal_dictionary` 路由负责。

## Alternatives considered

保留 Rust fallback 可以避免新增解码结构，但这会让桌面端对一个永远不可执行的动作继续跨语言调用，无法验证 Rust 解析边界与 Go 路由一致。把这些动作接到个人词库存储会改变桌面 API 的既有能力边界，因此只迁移固定拒绝，不把移动队列实现暴露给桌面请求。

## Consequences

桌面端静态拒绝不再需要 Rust caller，错误码和 Host API 校验保持一致，移动端队列入口没有变化。后续如果桌面端要支持这些动作，必须另立切片并替换固定拒绝测试，不能直接删除 Go 路由。

