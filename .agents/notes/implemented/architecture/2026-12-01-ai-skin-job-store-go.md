# Agent Note: AI 皮肤任务会话存储操作迁到 Go

Status: implemented

## Problem

AI 皮肤的完整生成已经由 Go 处理，但 `ai_skin_job` 在 `session_store` 模式仍把插画任务的创建、查询和删除交给 Rust。这样同一批生成任务的 HTTP 与任务生命周期会跨越两个 dispatcher owner。

## Decision

`session_store` 模式的 `ai_skin_job` 复用 Go 账号客户端完成创建、查询和删除。Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主存储里的会话，401 时在同一 Go 会话内刷新并核对用户 id，防止任务操作跨账号重试。任务响应校验和错误映射沿用目录模式。

## Alternatives considered

继续让任务操作回 Rust可以复用已经注册的会话服务，但会让 Go 生成流程创建的任务在移动设置宿主中又回到 Rust，任务清理和错误边界不一致，因此不采用。把宿主存储编解码复制到 Go 会越过宿主存储边界，继续使用 Rust 的账号令牌桥接会让 AI 皮肤生成和任务操作使用两套会话 owner，因此改为复用已有的 Go 宿主存储适配器。

## Consequences

移动 Go 设置宿主的 AI 皮肤任务操作与目录模式统一，Rust 只保留会话存储和直接原生 ABI 的兼容入口。任务创建、轮询和删除仍可通过显式 Rust 路由回退。

## Verification

目录和 session store 的任务边界测试通过，session store 测试预置宿主登录会话并确认只调用 `session_store`。随后运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、`pnpm run verify-notes` 和 `git diff --check`。
