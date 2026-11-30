# Agent Note: 账号旧目录 Google 登录取消接入 Go

Status: implemented

## Problem

`account` 的 `google_cancel` 只清理 Go 会话内的 Google 登录取消状态，不需要远端请求。请求同时带新目录与 `legacy_directory` 时，入口仍因旧目录条件回退 Rust，无法复用 Go 的会话迁移与取消状态逻辑。

## Decision

当请求带目录会话、没有 `session_store`，且操作是 `google_cancel` 时，Go 先校验空动作并通过 `account.AdoptLegacyAccountSession` 按目标文件不存在才移动的规则接管旧目录会话，再使用现有 `account.Session.CancelGoogleSignIn` 返回成功。旧目录的其他账号操作、移动会话、匿名账号注册和 `purpose` 扩展继续由 Rust 处理。显式 `MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续让旧目录 Google 取消回退 Rust。** 会让无网络的 Go 本地取消逻辑在旧会话迁移场景不可达。
- **把 Google 登录全流程一起迁移。** challenge、回环授权和 token 登录各有网络与宿主回调边界，本片只接管取消状态。
- **复制旧目录会话和取消状态。** 会绕过共享会话存储、代次和文件锁，因此复用 `AdoptLegacyAccountSession` 与 `account.Session`。

## Consequences

账号页可以从旧目录接管会话并在 Go 中取消待处理的 Google 登录状态，不会发送网络请求。其他旧目录操作和移动存储边界保持 Rust owner，后续迁移必须分别验证。

验证使用合成会话和禁止网络请求的本地 TLS 假服务，覆盖旧会话移动、无网络调用、成功响应和 Rust caller 未被调用。
