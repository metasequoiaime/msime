# Agent Note: 移动端个人词库只读边界错误迁到 NSGo

Status: implemented

## Problem

`personal_dictionary_request` 复用完整 `dictionary` 操作枚举，但浏览资源、快照、输入记录和输入习惯等动作必须通过 `msime_client_dictionary`。移动端入口对这些动作只返回固定边界错误，仍经 Rust fallback 没有实际业务收益。

## Decision

NSGo 在 `core/svc/personal_dictionary_static_errors.go` 严格解码这些只读边界动作，在 HostOptions 合法且共享目录可用时直接返回 `dictionary read operations require msime_client_dictionary`。缺失移动端旧请求所需的 HostOptions、动作字段不完整或包含未知字段时返回 Go 的 `invalid dictionary buffer`，不再为个人词库读操作保留 Rust fallback。`updates` 继续复用本地更新状态路由，真正的个人词库队列动作保持现有 Go 实现。

## Alternatives considered

直接按 `operation` 字符串返回固定错误代码量最少，但会把畸形动作和合法动作混在一起，改变 Rust 枚举的校验边界。保留畸形请求的 Rust fallback 可以兼容旧调用方，但会让个人词库入口继续依赖 Rust，因此改为由 Go 返回同一类输入错误。把这些只读动作接入个人词库存储会让移动端入口拥有原本没有的能力，并改变调用方应使用的 API，因此只迁移固定拒绝。

## Consequences

合法移动端只读边界动作不再跨语言调用，错误码和请求字段校验保持稳定。个人词库请求的 Rust fallback 现在只保留给独立的 `personal_dictionary_sync` 兼容入口。

