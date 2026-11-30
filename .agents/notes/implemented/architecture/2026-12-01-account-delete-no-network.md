# Agent Note: 账号删除无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `delete` 和 `account_delete` 已由 Go 负责账号删除和匿名语音清理，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下这两个必须访问云端的动作没有统一的 Go 请求边界。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `delete` 与 `account_delete` 先由 Go 校验空 action，合法请求在网络服务缺失时返回 `account_unavailable`，不调用 Rust。网络可用时的账号删除、详细错误、匿名语音清理和旧目录接管保持不变。

## Alternatives considered

继续让无网络删除回退 Rust可以保留旧宿主的内部网络实现，但会让账号删除入口依赖两套请求边界。无网络时清理本地会话或匿名语音文件会伪造云端删除结果，因此没有采用。

## Consequences

桌面目录账号删除在无网络时得到稳定的 Go 错误，Rust 不再作为隐式网络后端。网络可用时的删除事务和失败保留会话行为不变，移动会话仍需 Rust。

## Verification

服务测试覆盖两种无网络删除请求，确认返回 `account_unavailable` 且 Rust caller 未被调用。现有网络删除测试继续覆盖远端错误、会话保留和匿名语音清理。
