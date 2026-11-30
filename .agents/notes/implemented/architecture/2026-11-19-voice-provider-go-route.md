# Agent Note: 语音 Provider 非流式请求迁到 Go

Status: implemented

## Problem

`voice_provider_request` 是 Linux 宿主通过用户自有 Unix socket 服务获取最终语音文本的同步入口。Rust 入口负责语言、代次和选项边界，并把 Provider 的最终事件转成 `{text}`。流式事件、取消和状态回调由独立 ABI 继续处理。

## Decision

Go 在 Linux 默认接管同步 `voice_provider_request`，并保留 `MSIME_CORE_ROUTE=voice_provider_request=rust` 回退。Go 校验非零 generation、语言文本和 16 KiB 请求上限，发送 `stream: true` 的 Provider 外壳，读取 730 秒内的有界事件帧，只接受同一 generation 的最终事件文本。`voice_provider_cancel` 和 `voice_provider_stop` 也在 Linux 默认走 Go，继续发送带 generation 的短控制帧。流式回调 ABI 不在本切片中迁移。

## Alternatives considered

一次性把流式文本、状态、音量、取消回调和依赖错误一起迁移会改变同步 C ABI 与线程边界，难以与当前宿主逐项对照。继续让同步入口和流式入口都留在 Rust 则无法推进 Linux Provider 迁移，因此先拆出同步入口。

## Consequences

同步语音 Provider 进入 Go，流式调用和取消仍由 Rust host-api 提供。未来迁移流式 ABI 时需要复用本切片的 query 校验和 socket 安全边界，并单独验证事件类型、取消轮询和回调生命周期。

## Verification

- `go generate ./core/router`
- `go test ./core/online ./core/svc ./core/router`
- `go test -race ./core/online ./core/svc ./core/router`
- `go vet ./core/online ./core/svc ./core/router`
- `GOOS=linux GOARCH=amd64 go test -c ./core/router`
- `GOOS=windows GOARCH=amd64 go test -c ./core/router`
- `git diff --check`
