# Agent Note: 删除未注册的通用 Rust JSON 回退

Status: implemented

## Problem

`rust_route_boundaries.go` 仍保留一个通用 `rustJSONBoundary`，但当前所有注册区域已经有自己的 Go 处理器，仓库中没有调用点。保留它会让后续代码误以为这些入口仍可通过通用 Rust 回退接入。

## Decision

删除未使用的通用边界和对应 Rust caller 依赖，保留字典同步、社区和词条镜像各自的 Go 边界。

## Alternatives considered

保留未使用 helper 方便未来快速接回 Rust，但这会恢复已经收窄的总回退形状，且没有任何当前行为依赖，因此不采用。

## Consequences

路由边界文件不再声明通用 Rust JSON 转发工具。未来新增宿主能力必须定义具体窄接口或业务边界，不能复用一个无审计的总回退。
