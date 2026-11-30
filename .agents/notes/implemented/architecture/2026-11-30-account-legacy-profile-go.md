# Agent Note: 账号旧目录资料查询接入 Go

Status: implemented

## Problem

`account` 的 `profile` 已有完整 Go 会话、网络请求和页面投影实现。请求同时带新目录和 `legacy_directory` 时，入口仍因旧目录条件直接回退 Rust，无法复用 Rust 同样的先接管旧会话再请求资料的目录流程。

## Decision

当请求带目录会话、没有 `session_store`，且操作是 `profile` 时，Go 先通过 `account.AdoptLegacyAccountSession` 按目标文件不存在才移动的规则接管旧目录会话，再使用现有 `account.Session.Profile` 请求并保存服务端资料。带旧目录的其他网络操作、`ensure_anonymous`、移动会话和 `purpose` 扩展继续由 Rust 处理。显式 `MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续让旧目录资料查询回退 Rust。** 可以保持迁移范围最小，但会让已有 Go 资料实现失去旧目录覆盖，重复 Rust 的会话接管入口。
- **把所有旧目录账号操作一起迁移。** 认证、偏好、头像和扩展操作各有网络或生命周期边界，本片只接管已具备完整 Go 实现且与目录会话直接对应的 `profile`。
- **在服务层复制旧目录会话解析。** 会绕过共享会话存储、代次和文件锁，因此复用 `AdoptLegacyAccountSession` 与 `account.Session`。

## Consequences

账号资料请求在新目录没有会话时可以直接沿用旧目录登录并由 Go 完成服务端资料读取，服务端返回的用户资料仍写回新目录会话。匿名账号注册、其他旧目录网络操作和移动存储边界保持 Rust owner，后续迁移必须分别验证。

验证使用合成会话和本地 TLS 假服务，覆盖资料请求、Bearer 令牌、旧会话移动、资料回写和 Rust caller 未被调用。
