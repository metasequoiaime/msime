# Agent Note: 账号旧目录偏好上传接入 Go

Status: implemented

## Problem

`account` 的 `preferences_upload` 已有完整 Go 账号认证、字段方案过滤、本机偏好读取、CAS 合并和远端写回。请求同时带新目录与 `legacy_directory` 时，入口仍整体回退 Rust，旧会话接管没有覆盖这条写操作。

## Decision

当请求带目录会话、没有 `session_store`，且操作是 `preferences_upload` 时，Go 先校验上传动作和本机偏好目录，再通过 `account.AdoptLegacyAccountSession` 按目标文件不存在才移动的规则接管旧目录会话，最后使用现有 `account.Session.UploadDesktopSettings` 完成过滤、合并和写回。旧目录的其他账号操作、移动会话、匿名账号注册和 `purpose` 扩展继续由 Rust 处理。显式 `MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续让旧目录偏好上传回退 Rust。** 会让已有 Go 的字段过滤和 CAS 写回无法覆盖旧会话迁移，并保留重复的账号认证路径。
- **把偏好方案、读取、上传和应用一起迁移。** 各操作的远端请求和本机写入边界不同，本片只接管已具备完整 Go 事务的上传操作。
- **复制旧目录会话解析或上传事务。** 会绕过共享会话代次、本机偏好存储和写回校验，因此复用既有 Go 会话与上传方法。

## Consequences

账号设置可以沿用旧目录登录并由 Go 完成偏好上传和远端 revision 更新，旧文件按无覆盖规则移动到新目录。其他偏好操作和移动存储边界保持 Rust owner，后续迁移必须分别验证。

验证使用合成会话和本地 TLS 假服务，覆盖方案读取、云文档读取、CAS 写回、Bearer 令牌、旧会话移动、revision 结果和 Rust caller 未被调用。
