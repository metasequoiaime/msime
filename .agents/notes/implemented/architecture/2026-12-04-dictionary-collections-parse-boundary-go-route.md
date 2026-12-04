# Agent Note: 词库集合请求解析边界迁到 NSGo

Status: implemented

## Problem

词库集合的文件和集合操作已经由 Go 实现，但请求包和 HostOptions 解析失败时仍把整份请求交给 Rust。这样一个不完整的 JSON 请求也能跨语言进入旧入口，集合区域无法独立保证错误边界。

## Decision

`core/svc/dictionary_collections.go` 对请求包、动作和 HostOptions 的解析失败统一返回 Go 的 `invalid dictionary collections buffer` 或 `collections_invalid`。已实现的集合操作继续使用现有 Go 存储实现，移动端 Engine ABI 和尚未实现的有效操作仍按各自现有边界处理。

## Alternatives considered

继续把解析失败交给 Rust 可以保持旧错误正文，但会让集合请求的安全边界依赖另一套反序列化入口。一次性迁移所有集合动作会扩大这片改动到社区包、同步和 Engine 维护窗口，因此先收窄解析边界。

## Consequences

集合请求的 malformed 输入不再跨语言调用，错误码稳定且可以在 Go 单测中验证。有效但尚未迁移的集合动作仍需要后续独立切片，不能因为解析边界已迁移而宣称集合功能全部完成。

