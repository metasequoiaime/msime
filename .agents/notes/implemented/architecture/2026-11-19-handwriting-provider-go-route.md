# Agent Note: 手写 Provider socket 请求迁到 Go

Status: implemented

## Problem

`handwriting_provider_request` 是 Linux 手写面板访问用户自有 Unix socket 识别服务的无状态入口。Rust 入口负责笔画数量、每笔点数、有限坐标、回包数量、候选文本和候选排序。

## Decision

Go 在 Linux 默认接管该方法，并保留 `MSIME_CORE_ROUTE=handwriting_provider_request=rust` 回退。Go 校验语言和笔画边界，拒绝非有限坐标。请求复用 Unix socket 的所有者检查、换行帧和 500 毫秒读取预算。回包最多十二项，候选限制为 4096 字节，并按 CJK 候选优先、保序去重的规则重排。

## Alternatives considered

继续让 Rust 处理手写 provider 可以复用既有排序函数，但会让 Linux 面板 IPC 迁移停留在 Rust。只限制候选条数而不复刻 CJK 排序会改变手写面板顺序，因此没有采用。

## Consequences

Linux 手写 provider 的 socket 边界进入 Go，实际识别模型和面板采集仍由 provider 与宿主负责。CJK 范围和候选上限属于跨语言协议，后续调整时必须同步 Rust 与 Go。

## Verification

- `go generate ./core/router`
- `go test ./core/online ./core/svc ./core/router`
- `go test -race ./core/online ./core/svc ./core/router`
- `go vet ./core/online ./core/svc ./core/router`
- `GOOS=linux GOARCH=amd64 go test -c ./core/router`
- `GOOS=windows GOARCH=amd64 go test -c ./core/router`
- `git diff --check`

本篇的桌面 Engine fallback 事实由[桌面 Engine 查询移除 Rust 回退](2026-11-21-engine-query-fallback-removal.md)取代，Engine ABI 和模型所有权决定仍然有效。
