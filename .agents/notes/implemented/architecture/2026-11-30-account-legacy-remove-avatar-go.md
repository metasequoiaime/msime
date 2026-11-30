# Agent Note: 账号旧目录移除头像接入 Go

Status: implemented

## Problem

`account` 的 `remove_avatar` 已有完整 Go 令牌认证、远端删除、资料刷新和会话回写。请求同时带新目录与 `legacy_directory` 时，入口仍整体回退 Rust，旧会话接管没有覆盖这条头像操作。

## Decision

当请求带目录会话、没有 `session_store`，且操作是 `remove_avatar` 时，Go 先校验动作，再通过 `account.AdoptLegacyAccountSession` 按目标文件不存在才移动的规则接管旧目录会话，最后使用现有 `account.Session.RemoveAvatar` 完成远端删除和资料刷新。旧目录的其他账号操作、移动会话、匿名账号注册和 `purpose` 扩展继续由 Rust 处理。显式 `MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续让旧目录移除头像回退 Rust。** 会让已有 Go 的删除、资料刷新和会话回写无法覆盖旧会话迁移。
- **把所有旧目录资料操作一起迁移。** 昵称、头像上传和认证操作有不同的网络与文件边界，本片只接管移除头像。
- **复制旧目录会话和头像事务。** 会绕过共享会话代次、文件锁和资料回写逻辑，因此复用 `AdoptLegacyAccountSession` 与 `account.Session`。

## Consequences

账号页可以沿用旧目录登录并由 Go 移除远端头像、刷新资料和保存新用户信息，旧文件按无覆盖规则移动到新目录。其他旧目录操作和移动存储边界保持 Rust owner，后续迁移必须分别验证。

验证使用合成会话和本地 TLS 假服务，覆盖头像 DELETE、资料 GET、Bearer 令牌、旧会话移动、资料投影和 Rust caller 未被调用。
