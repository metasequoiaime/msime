# Agent Note: 候选皮肤会话存储只读请求迁到 Go

Status: implemented

## Problem

候选皮肤的 Go 账号客户端已经实现列表、详情、预览和远端修改校验，早期迁移只接管了移动 `session_store` 的只读和远端修改请求。安装、发布和本地同步当时仍有文件事务，暂留 Rust，后续已在[候选皮肤移动会话完整迁到 Go](2026-12-04-community-candidate-store-go.md)中接管。

## Decision

`session_store` 模式的候选皮肤远端操作由 Go 通过 `HostSessionStorage` 和 `session_store` wire 原语读取宿主会话，再调用账号客户端。Go 继续使用已有的候选皮肤字段、数量、UUID、图片 MIME、文件头和 base64 大小校验。安装、发布、取消发布和同步的文件事务后续也由 Go 路径复用。

## Alternatives considered

把全部候选皮肤社区操作一起迁移会同时引入本地包安装、发布事务和同步记录，超出只读 HTTP 边界，因此不采用。让 Go 只转发只读请求到 Rust 无法移除网络 owner，也不能复用已有响应校验，所以采用令牌桥接。

## Consequences

移动 Go 设置宿主的候选皮肤浏览、远端修改和文件事务与桌面共用 Go 的会话生命周期、网络和响应校验。

## Verification

合成 HTTPS 服务端测试确认候选皮肤列表和评分的 `session_store` 请求只调用 `session_store` 原语，不调用 `account_access_token` 或整个 `community` Rust 回退。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、`cargo check -p msime-host-api --quiet`、笔记门禁和差异检查。
