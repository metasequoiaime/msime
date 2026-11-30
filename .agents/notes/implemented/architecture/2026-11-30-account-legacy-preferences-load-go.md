# Agent Note: 账号旧目录偏好读取接入 Go

Status: implemented

## Problem

`account` 的 `preferences_load` 已有完整 Go 认证、远端读取和偏好校验。请求同时带新目录与 `legacy_directory` 时，入口仍整体回退 Rust，旧会话接管没有覆盖这个只读操作。

## Decision

当请求带目录会话、没有 `session_store`，且操作是 `preferences_load` 时，Go 先通过 `account.AdoptLegacyAccountSession` 按目标文件不存在才移动的规则接管旧目录会话，再使用现有 `account.Session.Preferences` 返回校验后的偏好文档。旧目录的其他账号操作、移动会话、匿名账号注册和 `purpose` 扩展继续由 Rust 处理。显式 `MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续让旧目录偏好读取回退 Rust。** 会保留重复认证和偏好校验路径，已有 Go 读操作也无法覆盖旧会话迁移。
- **把偏好方案、读取和写入一起迁移。** 方案查询、读取、上传和应用的协议与本机 CAS 边界不同，本片只接管偏好文档读取。
- **复制旧目录会话解析。** 会绕过共享会话存储、代次和文件锁，因此复用 `AdoptLegacyAccountSession` 与 `account.Session`。

## Consequences

账号设置可以沿用旧目录登录并由 Go 获取偏好文档，旧文件按无覆盖规则移动到新目录。其他偏好操作和移动存储边界保持 Rust owner，后续迁移必须分别验证。

验证使用合成会话和本地 TLS 假服务，覆盖偏好读取、Bearer 令牌、旧会话移动、文档投影和 Rust caller 未被调用。
