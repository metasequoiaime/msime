# Agent Note: 词库同步设备写操作错误收敛到 Go

Status: implemented

## Problem

`dictionary_sync` 的设备批准和拒绝已经调用 Go 的 WebDAV 密钥环实现，但网络服务、远端存储或缓存写入失败时仍返回未处理，让统一边界把请求交回 Rust。有效身份下同一设备写操作因此存在两套错误 owner。

## Decision

配置和本机密钥串有效时，设备批准与拒绝始终由 Go 处理。没有网络服务、无法构造 WebDAV 存储、远端错误和缓存写入错误分别映射到同步不可用、WebDAV 错误、密钥环已知错误或同步存储错误。无效配置和缺少身份仍保留统一边界的旧回退条件，`create_identity:false` 的身份缺失继续先返回 `clipboard_identity_missing`。

## Alternatives considered

- **设备写失败时继续回退 Rust。** 这样可以保留旧实现的网络重试，但会让相同密钥环写入在 Go 和 Rust 之间重复执行，冲突与错误码也无法稳定归属，因此没有采用。
- **把所有密钥环错误都压成 `dictionary_sync_unavailable`。** 这会丢掉 `not_found`、密钥冲突和待批准状态等调用方需要处理的结果，因此保留已定义的错误码映射。

## Consequences

有效身份的设备批准和拒绝不再隐式启动 Rust，网络、冲突和本地缓存故障在 Go 中完成。无效配置、缺少身份和显式回退路径仍由原有边界处理，后续可以继续迁移设备换钥操作。
