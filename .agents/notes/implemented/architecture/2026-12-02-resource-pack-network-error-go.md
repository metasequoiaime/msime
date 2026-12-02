# Agent Note: 资源包直连安装网络错误收敛到 Go

Status: implemented

## Problem

Go 已完整持有 direct resource pack 的锁、校验和导入流程，但网络安装在 Network 未注入时仍回退 Rust。对于 `wubi` 等 direct pack，这只是在隐藏 Go 的依赖错误。

## Decision

direct pack 的网络安装在请求已通过资源包和镜像校验后，Network 缺失时由 Go 返回 `local_model_network: network unavailable`。非 direct pack 仍由 Rust 负责，带本地文件清单的导入继续由 Go 处理。

## Alternatives considered

- **无 Network 时继续回退 Rust。** 这会让 direct pack 存在两套网络导入 owner，错误码和锁语义可能分叉，因此没有采用。
- **将所有 resource pack 强制转到 Go。** 非 direct pack 的锁格式和协议尚未迁移，强制切换会超出本片范围，因此保留其 Rust owner。

## Consequences

Go 现在拥有 direct pack 网络安装的依赖错误边界，Rust 只保留未迁移 pack 的安装流程。网络可用和本地导入行为保持不变。
