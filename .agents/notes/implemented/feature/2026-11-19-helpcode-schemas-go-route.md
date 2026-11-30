# Agent Note: 辅助码表目录迁到 Go

Status: implemented

## Problem

`helpcode_schemas` 列出资源目录和状态根目录中的自定义辅助码表元数据，校验两个目录必须是绝对路径，并把不存在的目录表示为空列表。Go core 已有与 Rust 共享规则的辅助码表发现实现，但桌面路由仍由 Rust 处理。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `helpcode_schemas`，移动端继续由 Rust 处理。svc 保留多参数 wire 形状、16 KiB 参数边界、绝对路径错误码、状态根优先和空列表序列化，目录遍历、符号链接拒绝、扩展名选择、显示名读取和排序复用 `core/prefs`。

## Alternatives considered

在 svc 中重新实现目录遍历会让设置页和 Engine 采用不同的扩展名优先级、符号链接规则和同名覆盖规则，因此复用已有 `core/prefs.ListCustomHelpcodeSchemasIn`。只切换路由并调用 Rust 不会迁移桌面目录业务，因此不采用。

## Consequences

桌面辅助码表目录查询进入 Go，不解析码表内容，Engine 仍负责实际码表加载。不存在或不可读目录返回空数组，绝对路径错误继续在入口处拒绝。

## Verification

svc 测试覆盖相对路径错误和空目录数组，router 测试覆盖桌面默认 Go 与逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
