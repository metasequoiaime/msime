# Agent Note: 账号旧目录服务商查询接入 Go

Status: implemented

## Problem

`account` 的 `providers` 只需要账号服务商目录和已有 Go 会话的网络请求。请求同时带新目录与 `legacy_directory` 时，入口仍把整个操作交给 Rust，旧会话接管和 Go 的服务商页面投影因此没有覆盖旧目录迁移场景。

## Decision

当请求带目录会话、没有 `session_store`，且操作是 `providers` 时，Go 先通过 `account.AdoptLegacyAccountSession` 按目标文件不存在才移动的规则接管旧目录会话，再使用现有 `account.Session.Providers` 和页面投影。旧目录的其他账号操作、移动会话、匿名账号注册和 `purpose` 扩展继续由 Rust 处理。显式 `MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续让旧目录服务商查询回退 Rust。** 可以保持旧分支，但会让已有 Go 只读实现无法复用旧会话迁移，并保留重复的服务商页面投影。
- **把所有旧目录账号操作一起迁移。** 认证、资料、偏好、头像和扩展操作有不同的网络与生命周期边界，本片只接管纯服务商目录查询。
- **复制旧目录会话读取。** 会绕过共享会话存储、代次和文件锁，因此复用 `AdoptLegacyAccountSession` 与 `account.Session`。

## Consequences

账号页在新目录没有会话时可以从旧目录读取登录身份并由 Go 请求服务商目录，旧文件按无覆盖规则移动到新目录。其他旧目录操作的 Rust owner 保持不变，后续迁移必须分别验证各自协议。

验证使用合成会话和本地 TLS 假服务，覆盖服务商请求、旧会话移动、无授权头、页面投影和 Rust caller 未被调用。
