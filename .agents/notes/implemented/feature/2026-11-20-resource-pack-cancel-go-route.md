# Agent Note: 资源包取消入口迁到 Go

Status: implemented

## Problem

本地资源包导入已经由 Go 负责，但 `resource_pack_cancel` 仍只调用 Rust。Go 导入任务只观察 job context，宿主单独发送取消请求时无法取消正在进行的文件匹配、摘要计算或原子发布。

## Decision

macOS、Linux、Windows 和 Android 的 `resource_pack_cancel` 入口由 Go 处理。Go 资源包 owner 为每个导入任务登记可取消的 context，按资源包 id 取消匹配任务。Go-owned 的固定锁格式包由 Go 直接回答，Rust-owned 的网络下载、归档和动态资源安装继续转给 Rust。资源包安装任务结束时从登记表移除，空包名只作为内部 API 的全量取消能力，wire 层沿用非空字符串校验。

## Alternatives considered

- 只把路由切到 Go，不维护任务登记表。这样请求看似成功，却不能停止 Go 的本地导入，取消入口会变成空操作。
- 把网络资源包下载一并迁到 Go。网络下载、断点续传和动态格式仍由 Rust 持有，本切片只补本地导入与取消之间缺失的 Go owner 边界。
- 让 `resource_pack_install` 自己轮询额外的取消文件。这样会引入新的文件协议和清理竞态，无法复用进程内的任务生命周期。

## Consequences

- Go 本地导入支持独立 `resource_pack_cancel` 请求，任务在下一次 I/O 检查处返回 `local_model_cancelled`。
- Go-owned 资源包的取消不再经过 Rust，Rust-owned 资源包仍收到取消请求并保持原有行为。
- 取消登记表只保存任务 id 和 context cancel 函数，不记录路径、用户输入或凭据。

## Verification

- `go test ./core/resources ./core/svc ./core/router`
- `go test -race ./core/resources ./core/svc ./core/router`
- `go vet ./core/resources ./core/svc ./core/router`
- Windows 无 cgo 路由测试编译
- `pnpm run verify-notes`
