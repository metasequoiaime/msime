# Agent Note: 移除语法资源检查的网络缺失回退

Status: implemented

## Problem

`resource_pack_check_grammar_updates` 的 Go handler 已负责固定目录读取、响应大小限制、目录解析和本地版本比较。网络依赖未注入时 handler 仍把请求交给 Rust，导致默认 Go 路由在启动配置错误时绕过 Go 的网络错误契约。

在线目录的来源和校验边界见[语法资源更新检查迁到 Go](../architecture/2026-11-19-resource-pack-grammar-updates-go-route.md)。

## Decision

Go handler 在 `Deps.Network` 未注入时直接返回 `local_model_network: network unavailable`，不再主动调用 Rust。网络请求仍使用已有 `core/netx` 和固定上游目录，显式 `MSIME_CORE_ROUTE=resource_pack_check_grammar_updates=rust` 仍可整方法回滚。

## Alternatives considered

继续在网络依赖缺失时调用 Rust 可以兼容实验宿主，但会让 Go 默认路由使用另一套目录读取和校验实现，并掩盖启动配置错误。删除整方法 Rust 路由会破坏故障恢复能力，因此只移除 handler 内部回退。

## Consequences

默认 Go 路由在网络依赖缺失时稳定返回网络不可用错误，未改变在线目录来源、解析和本地资源比较。直接注册 Go handler 的测试宿主需要注入网络服务才能执行真实目录请求。

验证新增无网络依赖且 Rust caller 不应执行的回归测试，并继续运行语法资源检查服务测试。
