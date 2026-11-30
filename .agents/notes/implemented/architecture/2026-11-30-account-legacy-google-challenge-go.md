# Agent Note: 账号旧目录 Google challenge 接入 Go

Status: implemented

## Problem

`account` 的 `google_challenge` 已有完整 Go challenge 请求、回环参数校验和响应投影。请求同时带新目录与 `legacy_directory` 时，入口仍整体回退 Rust，旧会话接管没有覆盖这条认证准备操作。

## Decision

当请求带目录会话、没有 `session_store`，且操作是 `google_challenge` 时，Go 先校验 challenge 动作并通过 `account.AdoptLegacyAccountSession` 按目标文件不存在才移动的规则接管旧目录会话，再使用现有 `account.Session.GoogleIDTokenChallenge` 或回环 challenge 方法。旧目录的其他账号操作、移动会话、匿名账号注册和 `purpose` 扩展继续由 Rust 处理。显式 `MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续让旧目录 Google challenge 回退 Rust。** 会让已有 Go challenge 校验和页面投影无法覆盖旧会话迁移。
- **把 Google 登录全流程一起迁移。** challenge、回环授权、token 登录和取消各有宿主边界，本片只接管 challenge 请求。
- **复制旧目录会话解析。** 会绕过共享会话存储、代次和文件锁，因此复用 `AdoptLegacyAccountSession` 与 `account.Session`。

## Consequences

账号页可以沿用旧目录登录并由 Go 获取 Google challenge，旧文件按无覆盖规则移动到新目录。其他旧目录认证操作和移动存储边界保持 Rust owner，后续迁移必须分别验证。

验证使用合成会话和本地 TLS 假服务，覆盖 challenge 请求、无授权头、旧会话移动、响应投影和 Rust caller 未被调用。
