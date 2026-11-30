# Agent Note: 翻译 Provider socket 请求迁到 Go

Status: implemented

## Problem

`translation_provider_request` 是 Linux 宿主向用户自有 Unix socket provider 转发翻译候选的无状态入口。Rust 入口同时负责服务枚举、候选数量和文本限制、换行协议、八秒回包预算以及返回结果与请求候选的对应关系。

## Decision

Go 在 Linux 默认接管该方法，并保留 `MSIME_CORE_ROUTE=translation_provider_request=rust` 回退。Go 解析并规范化 `TranslationQuery` 的默认字段，拒绝未知服务和超限候选。关闭服务与离线服务在本地返回空翻译，不连接 socket；其余服务复用在线 Provider 的私有目录、所有者检查、单次换行写入和有界读取，发送 `version/kind/query` 外壳。响应只接受请求候选中的文本，翻译文本必须为非空且无控制字符，批量最多九条，整句最多一条。

## Alternatives considered

继续让 Rust 处理所有 Linux provider 请求可以减少重复协议代码，但会让同一批无状态 IPC 方法继续分散在 Rust host-api 和 Go core。只把翻译 JSON 原样转发会绕过 provider 枚举和结果候选绑定，因此没有采用。

## Consequences

Linux 翻译 provider 的协议边界进入 Go，账号凭据、HTTP 请求和 Engine 状态仍留在 provider 或宿主现有组件中。在线候选和翻译共享 socket 安全与分帧辅助逻辑，后续修改 Unix provider 的所有者规则或回包上限时要同时检查两条协议。

## Verification

- `go generate ./core/router`
- `go test ./core/online ./core/svc ./core/router`
- `go test -race ./core/online ./core/svc ./core/router`
- `go vet ./core/online ./core/svc ./core/router`
- `GOOS=linux GOARCH=amd64 go test -c ./core/svc`
- `GOOS=windows GOARCH=amd64 go test -c ./core/svc`
- `git diff --check`
