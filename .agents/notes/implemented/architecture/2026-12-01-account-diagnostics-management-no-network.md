# Agent Note: 诊断快照管理无网络边界迁到 Go

Status: implemented

## Problem

目录模式的诊断快照状态、换令牌和删除已经由 Go 完成账号身份绑定与远端请求，但网络服务未注入时入口仍把这些动作交给 Rust。无网络环境下相同操作的参数边界因此没有统一由 Go 执行。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `diagnostics_state`、`diagnostics_regenerate_token` 与 `diagnostics_delete` 请求先复用 Go 的操作和用户 ID 校验，合法请求在网络服务缺失时返回 `account_unavailable`，不调用 Rust。网络可用时的共享令牌、旧目录接管和快照所有者校验保持不变。

## Alternatives considered

继续让无网络管理请求回退 Rust可以保留旧宿主的内部网络实现，但会使已经迁到 Go 的诊断快照所有者校验分裂。无网络时执行本地删除或伪造状态会改变远端快照语义，因此没有采用。

## Consequences

桌面目录诊断快照管理在网络服务缺失时得到稳定的 Go 错误，Rust 不再作为隐式网络后端。网络可用时的状态解析、令牌刷新和删除行为不变，移动会话存储仍需 Rust。

## Verification

服务测试覆盖三种无网络管理操作，确认返回 `account_unavailable` 且 Rust caller 未被调用。现有 HTTPS 测试继续覆盖账号所有者、401 刷新和远端回执。
