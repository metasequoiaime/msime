# Agent Note: 账号设备撤销会话存储请求迁到 Go

Status: implemented

## Problem

账号 `session_revoke` 的 `session_store` 请求仍由 Rust 处理。非当前设备撤销只需要设备列表和远端删除请求，当前设备撤销还需要本地退出事务。

## Decision

Go 先读取设备列表并判断目标是否为当前设备。非当前设备由 Go 调用撤销接口并返回 `signed_out: false`，当前设备继续交给 Rust 处理退出事务。Rust 只保留令牌桥接和当前设备路径。

## Alternatives considered

把当前设备也交给 Go 会绕过宿主会话存储的退出与清理逻辑。继续把所有设备撤销交给 Rust 会保留可独立迁移的远端请求，因此只迁移非当前设备。

## Consequences

移动宿主的非当前设备撤销共享 Go 的设备校验和请求逻辑，当前设备行为保持原有会话清理语义。

## Verification

新增合成 HTTPS 测试确认非当前设备撤销由 Go 读取并删除且不调用 `account` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。

当前设备撤销的 Rust 保留边界已由 [当前设备撤销迁到 Go](2026-12-02-account-session-revoke-current-go.md) 取代，非当前设备的决策仍然有效。
