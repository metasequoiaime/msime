# Agent Note: iOS 语音热词入口迁到 Go

Status: implemented

## Problem

Go 已实现 `voice_hotwords` 的词典读取和热词转换，iOS 仍通过 Rust dispatcher 调用。桌面和 Android 已经使用 Go，iOS 继续使用 Rust 会让语音热词入口分裂。

## Decision

iOS 将 `voice_hotwords` 默认切换到 Go，路由范围扩展到 `darwin`、`linux`、`windows`、`android`、`ios`。保留 `MSIME_CORE_ROUTE=voice_hotwords=rust` 的逐方法回退。

## Alternatives considered

继续让 iOS 使用 Rust 会保留语音热词入口的双重实现。一次性迁移其他语音入口会扩大移动端宿主依赖验证范围，因此本切片只迁移语音热词入口。

## Consequences

iOS 复用 Go 的语音热词读取逻辑，其他语音入口行为不变，出现回归时可按方法回退 Rust。
iOS 的 `cgoTransport` 读取启动时提供的完整 `HostOptions` 文档，调用 `msime_client_voice_hotwords`，再把 Rust 已按权重排序的结果映射为 Go 所需的有序窄词条。这样保留偏好和资源代次，不用用只有四个路径的 Go 参数重建 `HostOptions`。

## Verification

- `go generate ./core/router`
- `go test ./core/router -count=1`
- `GODEBUG=asyncpreemptoff=1 go test -tags=ios ./core/router -run TestIOSVoiceHotwordsRouteUsesGoAndCanRollBack -count=1 -v`
- `npm run verify-notes`
- `git diff --check`
- `go test ./apps/settings-nsgo/internal/rust ./core/svc ./core/router`
- `go test -tags=ios ./apps/settings-nsgo/internal/rust -run TestDoesNotExist` 未完成链接，因本机未链接 iOS 的 `libmsime_host_api.a`，报告为缺少 `msime_client_*` 符号。
