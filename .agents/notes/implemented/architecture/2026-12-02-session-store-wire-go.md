# Agent Note: 为 Go 核心增加宿主会话存储 wire 桥接

Status: implemented

## Problem

Go 核心已经接管 `session_store` 的普通账号网络操作，但云剪贴板 E2E 仍依赖 Rust 会话对象，因为 Rust 注册表持有宿主 `load/save/remove/lock/unlock` 回调和剪贴板 keystore。

## Decision

在 host-api dispatcher 增加 `session_store` 内部 wire 方法，暴露注册存储的元信息、读写、删除和锁操作。Go 实现 `SessionStoreBackend` 适配器，通过现有 Rust fallback 调用这些原语，再用 `HostSessionStorage` 和 `NewSessionWithEngine` 运行云剪贴板 E2E。仅切换 `account_cloud_clipboard` 的非直接 `session_store` 操作，其他会话事务保持原路径。

## Alternatives considered

继续由 Rust 处理 E2E 会让 Go 无法接管宿主密钥串。复制一套宿主回调到 Go ABI 会重复注册生命周期和锁语义，因此复用现有 host-api dispatcher 作为窄桥。

## Consequences

Go 可读取和更新宿主注入的账号、匿名和剪贴板 keystore 槽，并复用已有 E2E 驱动。wire 原语只在进程内 dispatcher 暴露，不改变 C 注册 ABI。

## Verification

新增 Go wire backend 单测、云剪贴板路径回归，并运行 Go 测试、vet、Rust host-api `cargo check`、笔记门禁和差异检查。
