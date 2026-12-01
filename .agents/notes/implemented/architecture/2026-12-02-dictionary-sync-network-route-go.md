# Agent Note: 接入 dictionary_sync Go 网络路由

Status: implemented

## Problem

Go 已有完整网络轮次和 WebDAV 原语，但 `dictionary_sync` 服务路由仍把所有网络触发器交给 Rust。

## Decision

增加 WebDAV `Get/Create` 适配器。已有有效状态、派生密钥和个人词库 Engine 时，网络触发器由 Go 执行 `RunNetwork`，成功后原子写回状态并返回 Go report/status。缺少接管条件时保留原路径。

## Alternatives considered

- **在没有密钥或状态时强行接管。** 会改变首次登记和密钥环语义，因此没有采用。

## Consequences

已有设备的网络 run 已具备 Go 路由入口，密钥环设备登记和首次初始化仍由后续切片处理。
