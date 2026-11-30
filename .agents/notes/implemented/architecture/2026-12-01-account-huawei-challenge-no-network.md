# Agent Note: Huawei challenge 无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `huawei_challenge` 已由 Go 负责 challenge 请求和响应投影，但网络服务未注入时入口仍把请求交给 Rust。无网络环境下这一条已具备 Go 参数边界的操作没有统一错误结果。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `huawei_challenge` 先由 Go 校验空 action，网络服务缺失时返回 `account_unavailable`，不调用 Rust。网络可用时的 challenge 请求、旧目录接管和移动会话边界保持不变。

## Alternatives considered

继续让无网络 challenge 回退 Rust可以保留旧宿主的内部网络实现，但会让同一认证准备入口依赖两套边界。无网络时伪造 challenge 会让后续登录状态失效，因此没有采用。

## Consequences

桌面目录账号在无网络时得到稳定的 Go 错误，网络恢复后仍由现有 Go challenge 流程完成认证准备。移动会话和显式 Rust 路由保持原有边界。

## Verification

服务测试覆盖无网络 Huawei challenge 返回 `account_unavailable` 且 Rust caller 未被调用。现有 HTTPS 与旧目录测试继续覆盖 challenge 请求和会话接管。
