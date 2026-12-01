# Agent Note: 候选皮肤会话存储只读请求迁到 Go

Status: implemented

## Problem

候选皮肤的 Go 账号客户端已经实现列表、详情和预览校验，但移动 `session_store` 请求仍把这些只读社区操作交给 Rust。安装、发布和本地同步仍有文件事务，因此不能与只读查询混在同一迁移片中。

## Decision

`session_store` 模式的 `candidate_skin_list`、`candidate_skin_detail`、`candidate_skin_preview`、评分、分类和可见性修改由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，再调用账号客户端。Go 继续使用已有的候选皮肤字段、数量、UUID、图片 MIME、文件头和 base64 大小校验。安装、发布和取消发布继续留在 Rust。

## Alternatives considered

把全部候选皮肤社区操作一起迁移会同时引入本地包安装、发布事务和同步记录，超出只读 HTTP 边界，因此不采用。让 Go 只转发只读请求到 Rust 无法移除网络 owner，也不能复用已有响应校验，所以采用令牌桥接。

## Consequences

移动 Go 设置宿主的候选皮肤浏览和远端修改与桌面共用 Go 的会话生命周期、网络和响应校验，Rust 仍持有本地安装、发布及取消发布操作的会话存储兼容路径。

## Verification

合成 HTTPS 服务端测试确认候选皮肤列表和评分的 `session_store` 请求只调用 `session_store` 原语，不调用 `account_access_token` 或整个 `community` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
