# Agent Note: 宿主会话存储的 Google 浏览器登录迁到 Go

Status: implemented

## Problem

账号 `google_login` 和 `google_cancel` 的 `session_store` 请求仍由 Rust 处理。Go 已有回环授权、浏览器回调、会话保存和取消流程，移动宿主仍无法复用这套能力。

## Decision

Go 为每个宿主会话存储和网络服务保留一个共享的 `Session`，`google_login` 通过 Go 的 `SignInGoogleWithBrowser` 发起回环登录，并经 Go wire 宿主调用 `open_url`。`google_cancel` 查找同一宿主会话存储的登录对象并取消正在进行的浏览器登录，不创建新的网络请求。

## Alternatives considered

只迁移 `google_login` 而让取消继续走 Rust 会使两个请求操作不同的会话对象，取消无法终止 Go 发起的授权。每次请求新建 Session 会丢失进行中的取消状态，因此复用按宿主存储和网络服务隔离的会话对象。

## Consequences

宿主会话存储的 Google 浏览器登录和取消共享 Go 的回环授权校验、浏览器打开、令牌交换和会话代次语义。`open_url` 仍通过现有 Go wire 宿主调用，不改变平台宿主接口。

## Verification

新增宿主会话存储取消测试，确认没有进行中的登录时 Go 直接返回成功且不调用 Rust。提交前运行定向 Go 测试、竞态测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
