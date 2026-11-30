# Agent Note: 账号注销无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `logout` 已由 Go 负责本地会话清理和远端注销，但网络服务未注入时入口仍把请求交给 Rust。Rust 的注销契约会先使本地会话失效，再把远端失败报告给调用方，Go 入口没有复用这条本地边界。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `logout` 先由 Go 校验 `all`，清除本地实名会话，然后返回 `account_unavailable`，不调用 Rust。网络可用时的远端注销、`all` 参数和旧目录接管保持不变，移动会话仍由 Rust 处理。

## Alternatives considered

无网络时直接把请求交给 Rust会保留旧网络实现，但会让 Go 已有的注销本地清理语义依赖 Rust。无网络时返回不可用而保留本地会话会让用户看见注销失败却保留已失效的本地身份，因此没有采用。

## Consequences

无网络桌面目录注销会立即清除本地实名会话，并明确告诉调用方远端注销尚未完成。网络恢复后用户可以重新登录，网络可用时的注销行为不变。

## Verification

服务测试覆盖无网络注销清除本地会话、返回 `account_unavailable` 且 Rust caller 未被调用。现有网络注销和旧目录测试继续覆盖远端请求与会话接管。
