# Agent Note: 云端数据导出无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `data_export` 已经由 Go 完成目标路径校验和 ZIP 下载发布，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下导出请求因此没有复用 Go 的请求边界。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `data_export` 请求先复用 Go 的目标路径校验，合法请求在网络服务缺失时返回 `account_unavailable`，不调用 Rust。非法目标继续返回 `account_invalid`。网络可用时的登录账号、流式 ZIP 发布和详细错误保持不变。

## Alternatives considered

继续让无网络导出回退 Rust可以保留旧宿主的内部网络实现，但会让同一导出入口依赖两套目标路径边界。无网络时创建或替换本地导出文件会伪造云端数据，因此没有采用。

## Consequences

桌面目录云端导出在网络服务缺失时得到稳定的 Go 错误，Rust 不再作为隐式网络后端。网络可用时的下载和原子发布行为不变，移动会话存储仍需 Rust。

## Verification

服务测试覆盖合法目录导出无网络时返回 `account_unavailable` 且 Rust caller 未被调用。现有导出 HTTPS 测试继续覆盖 ZIP 完整性、文件名、会话代次和限流错误。
