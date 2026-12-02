# Agent Note: 详细账号删除接入 Go

Status: implemented

## Problem

目录会话的 `account_delete` 仍由 Rust 处理，Go 已经拥有账号删除、会话代次和匿名账号文件的读写能力，却无法提供这个入口要求的详细失败码与 `voice_samples` 结果。Rust 的合同还要求账号删除成功后尽力清理匿名账号的语音样本，清理失败不能撤销已经完成的账号删除，账号删除失败则必须保留本地登录会话。

## Decision

目录模式、没有 `session_store` 的 `account_delete` 由 Go 接管。请求带 `legacy_directory` 时先按无覆盖规则接管旧目录会话，再严格校验空 action。登录账号用详细删除请求，只有远端删除成功后才清理本地登录会话并进入匿名语音样本清理；详细删除失败直接返回对应错误，匿名清理不会启动。

`session_store` 的详细注销已由 [宿主会话存储的详细账号注销迁到 Go](2026-12-02-account-delete-store-go.md) 补齐，复用同一删除、会话清理和匿名语音结果语义。

匿名语音样本清理先复用现有匿名会话请求 `voice` 分区。服务端要求最近登录或令牌失效时，从目录保存的匿名身份重新申请匿名 challenge、登录同一匿名账号并再次删除。重新登录使用详细账号请求，保留网络失败、限流和服务端错误码，重新得到的会话写回 `anonymous-session.json`。本机没有匿名身份和会话时按成功处理，匿名清理的其他失败只嵌套在 `voice_samples` 中。

重新登录在刷新锁内再次确认匿名身份没有被其他进程替换，身份变化时不发布这次登录得到的会话。

`session_store` 移动宿主、无网络时的 Rust 回退和 `MSIME_CORE_ROUTE=account=rust` 保持原有边界。[旧的账号删除入口](2026-11-30-account-delete-go.md)也共用语音清理，主账号请求继续使用普通错误映射。

## Alternatives considered

- **继续让 `account_delete` 走 Rust。** 可以避免增加详细错误路径，但目录模式会继续维护两套账号删除与匿名会话生命周期，Go 无法覆盖这项剩余迁移。
- **把匿名清理失败提升为账号删除失败。** 可以让调用方直接重试，但账号已经不可逆地删除，重试会误导用户并重复破坏性操作，因此失败只放进 `voice_samples`。
- **沿用普通匿名登录请求。** 普通请求会把没有响应和部分服务端细节收窄成 `account_unavailable`，不满足 `account_delete` 的详细错误合同，因此匿名重新登录改用详细 challenge 与 login。

## Consequences

目录会话的 `account_delete` 现在由 Go 提供完整的删除、会话清理、旧目录接管和匿名语音样本清理流程。账号删除成功时固定返回 `voice_samples`，匿名清理失败时可携带 `retry_after_seconds`，宿主可以单独提示并重试语音样本。账号删除失败时本地会话保持原样，避免把需要重新登录的状态误当成已注销。

验证覆盖远端删除成功后的匿名旧会话重新登录与二次删除、Rust caller 未被调用、账号删除失败时保留会话以及失败时跳过匿名清理。Go 账号、服务和路由包的普通测试、竞态测试、`go vet`、笔记校验和 `git diff --check` 在提交前运行。
