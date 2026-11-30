# Agent Note: 社区举报和作者屏蔽迁到 Go

Status: implemented

## Problem

`community_moderation` 只负责固定举报原因、举报请求校验和社区 HTTP 错误映射，却仍由 Rust host-api 处理。它不依赖 Engine、词库或平台网络栈，适合直接迁移到 Go core。

## Decision

Go 实现 `reasons`、`report` 和 `error` 三个操作。举报操作复用 Go 的 UUID 解析、文本控制字符边界和账号错误码，保留六个原因的顺序、六种社区资源类型、去首尾空白、1000 个 Unicode 字符上限、换行和制表符规则，以及空 detail 不写入请求体。错误操作复用 `account.ErrorFromHTTPResponse`、`Code` 和 `ModerationMessage`，保留审核不可用、限流和服务不可用的重试判定。

macOS、Linux、Windows 和 Android 默认走 Go，iOS 与 HarmonyOS 原生 host-api 继续由 Rust 处理，`MSIME_CORE_ROUTE` 可逐方法回退。

`community` 的目录型会话通过 Go 发送举报并管理作者屏蔽。桌面举报描述及实际发出的报告共用校验和请求体。举报优先使用已登录账号，按共享令牌规则使用已存在的设备匿名会话，收到 401 只在同一身份内刷新并重试。

屏蔽、列举和解除屏蔽要求登录，和其他登录账号操作共用代次保护。客户端用作品编号创建屏蔽，用屏蔽记录编号解除屏蔽。列表最多 500 条，响应只接受屏蔽编号、显示名和创建时间。直接使用宿主注入会话的调用仍走原服务。

## Alternatives considered

- 继续让 Rust 处理。会把一个无状态、无平台依赖的校验入口留在跨核心边界之后。
- 只在 Go 检查请求再转发 Rust。没有必要保留同一套报告构造和错误映射的 Rust 实现。
- 让 `community_moderation` 描述入口执行网络请求。描述入口目前由宿主传输层调用，包含同一规则的请求描述仍供宿主使用。目录型会话的网络操作由已有的 `community` 入口接管。

## Consequences

Go core 提供举报描述、错误映射和目录型会话的社区网络操作。合成 HTTP 测试覆盖匿名与登录账号的选择、401 刷新、屏蔽响应和列表上限。宿主入口测试覆盖无会话和非法参数。

## Verification

- `gofmt -w` 处理新增 Go 文件
- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router/...`
- Windows 无 cgo 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
