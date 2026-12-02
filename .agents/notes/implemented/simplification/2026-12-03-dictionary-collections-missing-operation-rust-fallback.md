# Agent Note: 收口命名词库缺失动作的 Rust 回退

Status: implemented

## Problem

命名词库入口已经在 Go 中拒绝未知动作，但 `action` 缺少 `operation` 或无法解析时仍把请求转给 Rust。无动作请求没有可识别的兼容能力，继续回退会绕过 Go 的统一错误边界。

## Decision

命名词库请求只要无法解析出非空 `operation`，直接返回 `collections_invalid`。已知但仍由 Rust 处理的动作和选项文档解析失败的兼容路径保持不变。

## Alternatives considered

继续回退 Rust 可以保留旧入口对缺失字段的错误细节，但会让空动作绕过 Go 的请求校验。把选项文档解析失败也一起改掉会改变已有 Rust 错误契约，因此不扩大范围。

## Consequences

缺少动作的命名词库请求不再调用 Rust，未知动作与缺失动作统一返回 `collections_invalid`。已知写动作和异常选项仍保持现有 owner。

## Verification

新增测试断言缺失 `operation` 返回 `collections_invalid` 且 Rust 未调用。提交前运行定向 Go 测试、race、`go vet ./core/svc`、笔记门禁和差异检查。
