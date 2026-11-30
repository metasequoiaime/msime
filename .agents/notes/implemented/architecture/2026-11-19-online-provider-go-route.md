# Agent Note: 在线 Provider socket 请求迁到 Go

Status: implemented

## Problem

`online_provider_request` 是 Linux 宿主调用用户自有 Unix socket provider 的无状态协议入口。原入口仍在 Rust host-api，包含路径信任、单行换行帧、请求与回包上限、AI 与云候选配额和重复候选过滤。Go 路由若只转发 JSON，会丢失这些进程边界上的安全和协议约束。

## Decision

Go 在 Linux 默认接管 `online_provider_request`，并保留 `MSIME_CORE_ROUTE=online_provider_request=rust` 回退。Go 先校验完整 `OnlineQuery` 的必需字段、文本边界和云 HTTP 描述符，再检查绝对 socket 路径。连接前逐级拒绝不受信任的符号链接，要求私有父目录、同一用户和 Unix socket。请求以 `{"version":1,"kind":"online","query":...}` 加换行一次性写出，响应按一个换行帧读取并限制为 1,589,248 字节。回包解析保留单条和批量形状、云响应解析、来源配额、去重和超限失败语义，不保存账号、凭据或 Engine 状态。

既有云候选描述符校验继续复用 `core/prefs` 的 endpoint 规则，socket 适配层只解析 provider 回传的候选，不执行网络请求。

## Alternatives considered

继续让 Rust 处理 socket 请求可以避免复制边界逻辑，但会使 Linux Go core 的 IPC 路由仍依赖 Rust host-api，无法完成 `core/ipc` 目标的迁移。只在 Go 中转发原始 JSON 会绕过 Rust 的路径和候选配额检查，因此没有采用。

## Consequences

Linux 宿主默认通过 Go 完成这条本机协议，Rust 回退可在发现兼容性问题时逐方法启用。云响应解析和 Unix socket 安全检查各有 Go 实现，后续调整协议上限时必须同步 Go 与 Rust 的对应测试。该入口没有真机 UI 变化，也不接触账号存储。

与[自定义云候选地址](../../implemented/feature/2026-10-19-custom-cloud-candidate-url.md)中“由 Rust 负责解析”的过渡期描述相比，本切片把同一解析边界迁到 Go，以完成 IPC 方法迁移；HTTP 请求仍由 provider 服务执行。

## Verification

- `go generate ./core/router`
- `go test ./core/online ./core/svc ./core/router`
- `go test -race ./core/online ./core/svc ./core/router`
- `go vet ./core/online ./core/svc ./core/router`
- `GOOS=windows GOARCH=amd64 go test -c ./core/svc`
- `GOOS=windows GOARCH=amd64 go test -c ./core/router`
- `git diff --check`
