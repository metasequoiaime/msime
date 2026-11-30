# Agent Note: 账号旧目录注销接入 Go

Status: implemented

## Problem

`account` 的 `logout` 已有完整 Go 令牌读取、远端注销和本机会话清理。请求同时带新目录与 `legacy_directory` 时，入口仍整体回退 Rust，旧会话接管没有覆盖这条生命周期操作。

## Decision

当请求带目录会话、没有 `session_store`，且操作是 `logout` 时，Go 先校验 `all` 字段，再通过 `account.AdoptLegacyAccountSession` 按目标文件不存在才移动的规则接管旧目录会话，最后使用现有 `account.Session.Logout` 完成本地清理和远端注销。旧目录的其他账号操作、移动会话、匿名账号注册和 `purpose` 扩展继续由 Rust 处理。显式 `MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续让旧目录注销回退 Rust。** 会让已有 Go 的会话清理与远端注销顺序无法覆盖旧目录迁移。
- **把所有旧目录账号操作一起迁移。** 各操作有不同的网络、文件和生命周期边界，本片只接管已有完整 Go 实现的注销操作。
- **复制旧目录会话和注销事务。** 会绕过共享会话代次、文件锁和本地清理顺序，因此复用 `AdoptLegacyAccountSession` 与 `account.Session`。

## Consequences

账号注销可以沿用旧目录登录并由 Go 清理新目录会话、请求远端注销，旧文件按无覆盖规则移动后被清理。其他旧目录操作和移动存储边界保持 Rust owner，后续迁移必须分别验证。

验证使用合成会话和本地 TLS 假服务，覆盖注销请求、Bearer 令牌、旧会话移动、本地文件清理和 Rust caller 未被调用。
