# Agent Note: 删除 surface route 的 Rust 导出

Status: implemented

## Problem

`parse_surface_route` 已由 Go 的 `core/hostsurface` 和 `core/svc/pure.go` 提供，路由表默认交给 Go。Host API 仍保留没有真实调用方的 `msime_client_parse_surface_route` C 导出、Rust dispatch 行和重复 ABI 测试。

## Decision

删除这个 Rust C 导出、头文件声明、dispatch 行和 Rust ABI 测试，重新生成 Host API 导出清单。Go 路由和 `core/hostsurface` 的录制、边界测试继续保留。

## Alternatives considered

- 保留 C 导出作为旧宿主兼容入口。导出清单没有真实调用方，保留它会让已接管的纯解析逻辑继续暴露 Rust owner，因此不采用。
- 删除 Go 的解析器测试。Go 仍是生产 owner，删掉边界测试会降低输入校验覆盖，因此不采用。

## Consequences

Host API 不再声明或导出 surface route 的 Rust C 函数。旧 Rust fallback 不能通过 dispatch 回退，Go 路由继续覆盖正常调用和显式输入错误。
