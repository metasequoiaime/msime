# Agent Note: 账号旧目录昵称修改接入 Go

Status: implemented

## Problem

`account` 的 `rename` 已有完整 Go 昵称校验、远端 PATCH、资料刷新和会话回写。请求同时带新目录与 `legacy_directory` 时，入口仍整体回退 Rust，旧会话接管没有覆盖这条账号资料操作。

## Decision

当请求带目录会话、没有 `session_store`，且操作是 `rename` 时，Go 先校验昵称动作，再通过 `account.AdoptLegacyAccountSession` 按目标文件不存在才移动的规则接管旧目录会话，最后使用现有 `account.Session.Rename` 完成远端修改和资料刷新。旧目录的其他账号操作、移动会话、匿名账号注册和 `purpose` 扩展继续由 Rust 处理。显式 `MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续让旧目录昵称修改回退 Rust。** 会让已有 Go 的昵称校验、PATCH 和资料回写无法覆盖旧会话迁移。
- **把所有旧目录账号资料操作一起迁移。** 资料、头像和认证操作有不同的网络与文件边界，本片只接管昵称修改。
- **复制旧目录会话和资料事务。** 会绕过共享会话代次、文件锁和资料回写逻辑，因此复用 `AdoptLegacyAccountSession` 与 `account.Session`。

## Consequences

账号页可以沿用旧目录登录并由 Go 修改昵称、刷新资料和保存新用户信息，旧文件按无覆盖规则移动到新目录。其他旧目录操作和移动存储边界保持 Rust owner，后续迁移必须分别验证。

验证使用合成会话和本地 TLS 假服务，覆盖昵称 PATCH、资料 GET、Bearer 令牌、旧会话移动、资料投影和 Rust caller 未被调用。
