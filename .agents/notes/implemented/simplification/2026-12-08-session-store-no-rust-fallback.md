# Agent Note: 删除会话存储生产 Rust 回退

Status: implemented

## Problem

会话存储窄边界接入后，`sessionStoreEngineFor` 仍在缺少显式引擎时回退到 `Deps.Rust`，使生产业务可以绕过 `SessionStoreEngine`。

## Decision

生产会话存储后端只接受显式 `SessionStoreEngine`。测试夹具通过 `SessionStoreEngine` 字段注入兼容实现，协议测试仍覆盖相同的 `session_store` wire 行为。

## Alternatives considered

保留 `Deps.Rust` 回退可以减少测试改动，但会让生产路径继续依赖总 Rust caller，无法证明宿主能力已通过窄接口注入，因此不采用。

## Consequences

所有会话存储业务在缺少宿主引擎时明确不可用，不再隐式调用 Rust。现有测试夹具显式声明它们提供的是会话存储能力。
