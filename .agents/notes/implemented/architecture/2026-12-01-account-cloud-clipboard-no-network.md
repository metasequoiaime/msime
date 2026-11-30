# Agent Note: 账号云剪贴板无网络边界迁到 Go

Status: implemented

## Problem

账号云剪贴板的目录请求已经由 Go 校验动作，并能在网络可用时调用账号客户端。网络服务未注入时入口仍把所有合法目录动作交给 Rust，导致 Go 已拥有的请求边界在无网络环境下隐式切换实现。

## Decision

目录会话、没有 `session_store` 且请求已通过动作校验时，`account_cloud_clipboard` 在网络服务缺失时由 Go 返回 `account_unavailable`，不调用 Rust。移动 `session_store` 请求继续走 Rust，非法请求仍在网络判断前返回 `account_invalid`。

## Alternatives considered

继续让目录请求在无网络时回退 Rust可以保留旧宿主的内部网络实现，但会让同一账号入口依赖两套请求边界，也无法从 Go 测试确认网络接线缺失。无网络时继续执行本地云剪贴板状态变更会把未完成的远端请求误报为成功，因此没有采用。

## Consequences

桌面目录云剪贴板在网络服务缺失时得到稳定的 Go 错误，Rust 不再作为隐式网络后端。网络可用时的直接账号动作和 E2E 动作不变，移动会话存储仍需 Rust。

## Verification

服务测试覆盖合法目录动作无网络时返回 `account_unavailable` 且 Rust caller 未被调用，现有非法动作和 `session_store` 回退测试继续通过。
