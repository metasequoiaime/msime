# Agent Note: 云词库 Provider socket 请求迁到 Go

Status: implemented

## Problem

`cloud_dictionary_provider_request` 是 Linux 宿主向用户自有 Provider 转发云词库动作的无状态入口。Rust 入口负责识别操作、限制请求大小、校验词库操作的基本字段，并只接受对象形状的 Provider 回包。

## Decision

Go 在 Linux 默认接管该方法，并保留 `MSIME_CORE_ROUTE=cloud_dictionary_provider_request=rust` 回退。Go 保留快照、列表、目录、变更、增删改、候选和导入导出操作的入口枚举与主要字段边界，复用 Unix socket 所有者检查、换行帧和 30 秒有界读取。账号会话、词库同步、快照存储和网络认证仍由 Provider 或账号组件持有。

## Alternatives considered

继续让 Rust 处理 Provider socket 能避免重复操作表，但会让 Linux IPC 迁移停留在 Rust。把云词库账号和快照实现一起搬入 Go 会突破无状态 Provider 边界，因此没有采用。

## Consequences

云词库 Provider 的传输入口进入 Go，业务响应仍作为 JSON 对象交回宿主。新增云词库操作或收紧字段规则时，必须同步 Rust host-api 与 Go 校验表。

## Verification

- `go generate ./core/router`
- `go test ./core/online ./core/svc ./core/router`
- `go test -race ./core/online ./core/svc ./core/router`
- `go vet ./core/online ./core/svc ./core/router`
- `GOOS=linux GOARCH=amd64 go test -c ./core/router`
- `GOOS=windows GOARCH=amd64 go test -c ./core/router`
- `git diff --check`
