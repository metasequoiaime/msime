# Agent Note: 移除账号聊天 Go handler 的网络缺失回退

Status: implemented

## Problem

`account_chat_stream` 的 Go handler 已负责目录会话、账号令牌选择、匿名账号准备、网络流式请求、增量事件和取消登记。桌面请求在 `Deps.Network` 未注入时仍会主动调用 Rust，导致默认 Go 路由在依赖配置错误时绕过自己的错误契约。

带 `session_store` 的请求仍由 Rust 处理，带 `legacy_directory` 的目录请求已经在 Go 中先接管旧会话文件，完整路由边界见[账号聊天流迁到 Go](../architecture/2026-11-20-account-chat-stream-go-route.md)。

## Decision

目录会话请求在 Go handler 内不再因缺少 `Deps.Network` 调用 Rust，直接返回 `account_unavailable`。`session_store` 仍保留 Rust handler 回退，因为宿主存储模式尚未迁移。`account_chat_cancel` 没有 Go 流时的 Rust 转发保持不变。Rust 仍可通过 `MSIME_CORE_ROUTE=account_chat_stream=rust` 选择整方法回滚。

## Alternatives considered

继续把网络依赖缺失交给 Rust 可以兼容实验宿主，但会让已经迁移到 Go 的目录会话路径在同一错误场景下使用另一套账号实现，并掩盖启动配置错误。删除 session-store 回退会越过尚未迁移的会话边界，因此只收窄网络缺失分支。

## Consequences

桌面目录会话默认 Go 路由在网络依赖缺失时稳定返回 `account_unavailable`，不会绕过 Go 账号流。需要注入网络服务才能执行真实聊天请求，旧会话模式和显式整方法 Rust 回滚仍可用。

验证新增无网络依赖且 Rust caller 不应执行的回归测试，并继续运行账号服务和路由测试。
