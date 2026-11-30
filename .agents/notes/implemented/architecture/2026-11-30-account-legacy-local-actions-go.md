# Agent Note: 账号旧目录本地操作接入 Go

Status: implemented

## Problem

`account` 的 `status` 和 `forget` 只读取或清理本地会话文件，不需要网络。请求同时带新目录和 `legacy_directory` 时，Go 已有目录会话与旧会话接管逻辑，却因为旧目录条件直接回退 Rust，导致这两个本地操作不能复用 Go 的无覆盖迁移规则。

## Decision

当请求带目录会话、没有 `session_store`，且操作是 `status` 或 `forget` 时，Go 先用 `account.AdoptLegacyAccountSession` 按目标文件不存在才移动的规则接管旧目录会话，再通过共享 `account.Session` 完成本地操作。带旧目录的其他账号操作、移动会话和 `purpose` 扩展继续由 Rust 处理。无旧目录且缺少网络时，原有 `status` 和 `forget` 的 Go 路径保持不变，显式 `MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续让所有带 `legacy_directory` 的请求回退 Rust。** 可以避免扩大入口，但会让纯本地状态和清理操作继续依赖另一套会话实现，且重复旧目录接管逻辑，因此没有采用。
- **为旧目录复制会话解析和清理代码。** 会绕过 `account.Session`、文件锁和无覆盖迁移规则，因此复用现有会话与 `AdoptLegacyAccountSession`。
- **把带旧目录的网络操作一起迁移。** 认证、刷新、偏好和头像操作仍涉及网络或宿主会话边界，本片只接管无需网络的两个动作。

## Consequences

账号状态页和本地退出清理在新目录尚未有会话时可以直接接管旧目录文件，并与无旧目录请求共享 Go 错误和会话语义。其他旧目录操作仍需要 Rust，后续迁移时必须单独验证网络请求和移动存储边界。

验证覆盖旧目录会话被移动后 `status` 读取用户，以及 `forget` 清理接管后的会话，并确认 Rust caller 未被调用。
