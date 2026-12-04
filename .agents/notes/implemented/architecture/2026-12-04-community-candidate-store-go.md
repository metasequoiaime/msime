# Agent Note: 候选皮肤移动会话完整迁到 Go

Status: implemented

## Problem

候选皮肤的 `session_store` 只读和远端修改已经由 Go 处理，但安装、发布、取消发布和同步仍在 `community` 入口回退 Rust。移动宿主因此仍无法复用 Go 的候选皮肤文件事务和会话生命周期。

## Decision

`session_store` 的全部候选皮肤操作复用目录模式的 `callCandidateRemote` 和 `communityCandidateSync`。需要本地皮肤目录的安装、发布、取消发布和同步先由 Go 校验绝对路径，再使用已有的皮肤同步事务。列表、详情、预览和远端修改沿用 Go HTTP 校验，宿主会话只通过 `session_store` wire 原语读取。

## Alternatives considered

- **继续把文件事务留在 Rust。** 这样能避免移动会话接入皮肤同步目录，但同一候选皮肤协议会继续跨两套账号和文件 owner，因此没有采用。
- **为注入存储复制独立的候选皮肤同步实现。** 这会重复 `core/skin/sync` 的发布、安装和同步保护，增加目录状态分叉，因此没有采用。

## Consequences

移动宿主的候选皮肤安装、发布、取消发布和同步与目录模式共用 Go 文件事务和账号 HTTP API。请求缺少所需的 `skins_directory` 时由 Go 返回 `community_invalid`，不调用 Rust。

## Verification

现有候选皮肤 Go HTTP、注入会话和目录校验测试通过。提交前运行 `go test ./core/account ./core/svc`、`go vet ./core/account ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
