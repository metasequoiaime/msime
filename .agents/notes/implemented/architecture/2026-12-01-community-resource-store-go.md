# Agent Note: 社区资源会话存储只读请求迁到 Go

Status: implemented

## Problem

社区词包、回复模板和常用语的 Go 账号客户端已经实现列表与详情校验，但移动 `session_store` 请求仍把这两类只读操作交给 Rust。资源应用、发布和保存涉及本地词库事务，不能和只读网络迁移混合。

## Decision

`session_store` 模式的 `resource_list` 和 `resource_detail` 由 Go 调用账号客户端，Rust 只桥接账号令牌。Go 保留资源种类、scope、分页、UUID、条目数量和完整资源字段校验。资源发布、应用、保存、评分和取消发布继续保留 Rust。

## Alternatives considered

把全部资源操作一起迁移会引入词库应用、发布内容和本地保存事务，超出当前只读网络边界，因此不采用。让 Go 转发只读请求到 Rust 会保留网络 owner，无法复用已有 Go 响应校验，所以采用令牌桥接。

## Consequences

移动 Go 设置宿主的资源浏览与桌面共用 Go 网络和响应校验，Rust 仍持有资源应用、发布和本地保存的会话存储兼容路径。

## Verification

新增测试确认 `session_store` 资源列表无网络时由 Go 返回账号错误且不调用 `community` Rust 回退。提交前运行 Go 测试、vet、笔记门禁和差异检查。
