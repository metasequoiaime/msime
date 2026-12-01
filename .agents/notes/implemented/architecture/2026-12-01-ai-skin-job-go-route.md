# Agent Note: AI 皮肤任务操作迁到 Go

Status: implemented

## Problem

`ai_skin_job` 的创建、查询和删除只需要账号令牌与任务接口，但 Go 路由仍把整条请求交给 Rust。生成主流程和取消登记表仍由 Rust 维护，使这三个任务操作无法复用已经存在的 Go 账号会话和 HTTP 客户端。

## Decision

目录会话的 `ai_skin_job` 在 Go 中校验 action、路径、任务 id 和提示词，通过共享登录账号优先、匿名账号回退的令牌选择调用 `/v1/skins/jobs`。`session_store` 继续交给 Rust，因为 Go 还没有宿主注入存储适配。服务端任务状态、图片头、尺寸、base64 大小和失败原因在 Go 入口校验，账号错误沿用现有账号错误映射。

## Alternatives considered

把 `ai_skin_cancel` 一起迁到 Go可以减少一个 Rust handler，但取消标记必须和 Rust 生成入口共享进程内注册表，两个实现无法互相取消。先迁任务 HTTP 操作可以独立验证，生成与取消保持现有配对，因此没有拆开取消协议。

## Consequences

NSGo 目录会话的 AI 皮肤任务查询和管理不再依赖 Rust dispatcher，网络、账号刷新和匿名会话复用 Go 账户层。移动宿主存储、完整生成和取消登记继续由 Rust 负责，后续生成迁移需要接入同一任务账号选择规则。

## Verification

服务测试覆盖无网络时的 create、get、delete 校验、`session_store` 的 Rust 回退和账号任务接口的错误边界。Go 账号与服务测试、race、vet、笔记门禁和差异检查通过。
