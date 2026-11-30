# Agent Note: iOS 账号设置同步入口迁到 Go

Status: implemented

## Problem

iOS 账号设置导出和应用的 Go 侧本机偏好映射已经完成，包含原生键盘偏好、共享偏好、版本过滤和 plan/commit 两阶段保存，但两个 wire 入口仍由 Rust 处理。

## Decision

`account_ios_settings_export` 和 `account_ios_settings_apply` 在 iOS 上路由到 Go。Go 复用 `core/account` 的原生偏好解析、设置计划和共享偏好更新，并保持 Rust 的 `plan` 与 `commit` 两阶段边界。其他平台继续走 Rust。

## Alternatives considered

- 继续让 iOS 入口走 Rust。这样 Go 侧已有的 iOS 设置规则不会成为宿主实际使用的规则。
- 在 service 层复制 iOS 偏好映射。这样会产生第二份 native scheme、皮肤校验和版本过滤实现，容易和 `core/account` 的差分语料漂移。

## Consequences

- iOS 的两个账号设置入口可由 Go 核心直接回答，紧急路由覆盖仍可退回 Rust。
- 真实键盘设置写入仍由 iOS 宿主负责，Go 只返回 plan，并在 commit 阶段保存共享偏好。
- iOS 真机系统设置入口仍需设备解锁后验收，本切片的 Go 差分语料和 service 测试先作为代码证据。
