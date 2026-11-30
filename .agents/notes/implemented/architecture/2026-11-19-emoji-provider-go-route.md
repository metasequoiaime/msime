# Agent Note: Emoji Provider socket 请求迁到 Go

Status: implemented

## Problem

`emoji_provider_request` 是 Linux 独立表情面板访问用户自有 Unix socket 目录服务的无状态入口。Rust 入口负责查询默认值、搜索和分类文本边界、条数上限、socket 安全检查以及返回条目的文本和注释校验。

## Decision

Go 在 Linux 默认接管该方法，并保留 `MSIME_CORE_ROUTE=emoji_provider_request=rust` 回退。查询缺省 `limit` 时补为 48，显式零值仍按无效请求处理。请求以 `version/kind/query` 外壳和换行帧发送，回包最多 96 项，每项的文本和注释分别限制为 64 和 256 字节。socket 继续要求绝对路径、私有父目录、同一用户和安全的符号链接祖先。

## Alternatives considered

继续让 Rust 处理表情 provider 可以避免重复边界检查，但会使独立表情面板的 Linux IPC 入口留在 Rust。只把目录服务返回的 JSON 透传给面板会让无界文本和条目数量跨过 host-api 边界，因此没有采用。

## Consequences

Linux 表情 provider 请求进入 Go，表情资源目录、面板绘制和本地 `emoji_catalog_request` 仍由原有宿主负责。Go、Rust 两侧必须保持条目上限和文本长度同步。

## Verification

- `go generate ./core/router`
- `go test ./core/online ./core/svc ./core/router`
- `go test -race ./core/online ./core/svc ./core/router`
- `go vet ./core/online ./core/svc ./core/router`
- `GOOS=linux GOARCH=amd64 go test -c ./core/router`
- `GOOS=windows GOARCH=amd64 go test -c ./core/router`
- `git diff --check`
