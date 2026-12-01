# Agent Note: 社区资源会话存储只读请求迁到 Go

Status: implemented

## Problem

社区词包、回复模板和常用语的 Go 账号客户端已经实现网络请求与响应校验，但移动 `session_store` 请求仍把资源操作交给 Rust。资源应用、发布和保存涉及用户账号权限与词库事务，需要先保持清晰边界，再逐项迁移网络部分。

## Decision

`session_store` 模式的全部社区资源网络操作由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，再调用账号客户端。Go 保留资源种类、scope、分页、UUID、条目数量、完整资源字段校验、发布内容校验、应用前目录版本校验、评分回显和删除回显。资源应用产生的本地词库事务仍不在这个边界内，由现有客户端服务继续负责。

## Alternatives considered

把资源应用的本地词库事务一起迁移会扩大边界，超出当前 Go 服务职责，因此保留客户端服务中的应用事务。让 Go 转发请求到 Rust 会保留网络 owner，无法复用已有 Go 响应校验，因此复用已有的 Go 宿主存储适配器。

## Consequences

移动 Go 设置宿主的资源浏览和资源修改与桌面共用 Go 的会话生命周期、网络和响应校验，资源应用的本地事务继续使用客户端服务已有实现。

## Verification

新增测试确认 `session_store` 资源列表和修改请求由 Go 处理，宿主会话通过 `session_store` 原语读取，且不调用 `account_access_token` 或 `community` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
