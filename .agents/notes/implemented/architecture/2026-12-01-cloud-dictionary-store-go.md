# Agent Note: 云词库会话存储请求迁到 Go

Status: implemented

## Problem

云词库的 `session_store` 请求仍由 Rust 处理，Go 目录模式已经完成云词库动作校验和账号 HTTP 请求构造。移动宿主无法复用同一套请求边界，普通云词库动作继续保留了重复的 Rust 网络 owner。

## Decision

`session_store` 模式下，普通云词库动作由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，校验并调用账号客户端。快照队列、快照恢复和文件导入导出相关动作继续走 Rust 或已有 Go 文件路径，因为它们依赖本地快照处理器和目录参数。

## Alternatives considered

把快照相关动作一并迁移会把本地快照队列和文件读写带入会话存储网络切片，边界过大，因此保留现有路径。让 Go 通过文件会话复用目录模式会绕过宿主注入的会话存储，因此复用已有的 Go 宿主存储适配器。

## Consequences

移动宿主的云词库列表、目录、变更、编辑、导入、导出和候选操作共用 Go 的会话生命周期、动作校验、账号 HTTP 请求和错误映射。快照相关操作仍由既有 Rust/Go 本地实现处理。

## Verification

新增测试确认 `session_store` 云词库列表由 Go 发出账号请求，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `cloud_dictionary` Rust 回退，同时快照操作保持 Rust 路径。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
