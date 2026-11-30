# Agent Note: 诊断快照管理接入 Go

Status: implemented

## Problem

目录宿主通过 `account` 查看诊断快照、换访问令牌和删除快照时仍由 Rust 处理。上传时返回的账号 ID 可能属于匿名会话，设置应用后来登录另一个账号后也必须操作原快照。

## Decision

目录模式的 `diagnostics_state`、`diagnostics_regenerate_token` 和 `diagnostics_delete` 使用 Go 的账号客户端、旧目录无覆盖接管和 `WithSharedAccessToken`。每次按请求中的 `user_id` 选择会话，服务端拒绝令牌时只在原账号刷新一次。当前两种会话都不属于原账号时返回 `account_identity_changed`。

三个操作沿用 15 秒时限、原有响应大小上限和详细错误。状态继续校验快照 ID、时间、分区和访问记录。换令牌的回执只返回给宿主，按已有前缀、长度和字符约定校验。快照上传及注入会话存储继续依赖原有入口。

## Alternatives considered

- **复用不绑定账号的共享令牌。** 可以省掉账号 ID 检查，但从匿名上传切换到登录状态后会查看或修改另一账号的快照。

## Consequences

目录宿主可经 Go 管理已上传的诊断快照。测试通过本地 HTTPS 覆盖主账号与匿名账号并存、身份不符时不联网、401 后刷新原匿名会话、三种操作的返回形状，以及访问记录中 64 位整数的保留。
