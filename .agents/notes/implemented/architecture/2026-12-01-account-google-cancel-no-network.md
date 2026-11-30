# Agent Note: Google 登录取消无网络边界迁到 Go

Status: implemented

## Problem

目录模式的 `google_cancel` 只清理会话内正在进行的 Google 登录，不需要网络，但网络服务未注入时入口仍把请求交给 Rust。

## Decision

目录会话、没有 `legacy_directory` 和 `session_store` 的 `google_cancel` 先由 Go 校验空 action，直接取消 Go 会话中的登录状态并返回成功，不调用 Rust。网络可用时的行为、旧目录接管和移动会话边界保持不变。

## Alternatives considered

继续让本地取消操作回退 Rust会保留旧宿主实现，但会让不需要远端请求的会话状态依赖 Rust。把取消请求返回不可用会让用户无法结束本地进行中的登录，因此没有采用。

## Consequences

桌面目录账号在无网络时也能取消进行中的 Google 登录，Go 与网络可用路径共用会话状态。移动会话和显式 Rust 路由仍保持原有边界。

## Verification

服务测试覆盖无网络取消成功且 Rust caller 未被调用。现有网络和旧目录测试继续覆盖会话接管及登录取消。
