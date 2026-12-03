# Agent Note: 云剪贴板 E2E 驱动入口迁到 Go

Status: implemented

## Problem

`cloud_clipboard_e2e` 只负责驱动端到端加密协议的 sans-IO 步进，桌面 host-api 仍把它交给 Rust C ABI。账号云剪贴板路径已经把同一份进程唯一引擎注入 Go，wire 入口还没有复用这个边界。

## Decision

`cloud_clipboard_e2e` 在 macOS、Linux 和 Windows 默认由 Go 处理。服务层只检查 Rust C ABI 保持的 2 MiB 请求上限，然后把原始 JSON 字节交给注入的 `E2ECodec.E2EDrive`，成功结果作为原始 JSON value 返回，错误码原样放入 wire envelope。Go 不解释 `clipboard` 或 `learning` 域，也不保存驱动状态。

没有注入 E2E 引擎时回 Rust，Android、HarmonyOS 和其他移动端继续由 Rust 持有原有宿主入口。iOS 后续通过[ iOS 云剪贴板 E2E 入口迁到 Go](2026-12-04-ios-cloud-clipboard-e2e-go-route.md)接入静态宿主 ABI。空请求和超过上限的请求在 Go 入口直接返回 `invalid cloud clipboard e2e buffer`，避免把无效指针形状交给驱动。桌面未注入时的 Rust 回退后来由[云剪贴板 E2E 驱动移除桌面 Rust 回退](2026-11-21-cloud-clipboard-e2e-fallback-removal.md)取代。

## Alternatives considered

在 Go 服务里复制云剪贴板或输入习惯协议会产生第二份加密实现，并让共享核心接触私钥状态，破坏 sans-IO 驱动的单一来源。继续让桌面 wire 调 Rust 会重复经过 host-api，无法和账号路径共用已经注入的引擎边界。

## Consequences

桌面 wire 调用与账号会话现在共用同一份 E2E 引擎，协议行为和私钥状态仍由 Rust engine-runtime 驱动决定。旧 settings-host 和移动宿主没有 E2E 注入时保持 Rust 回退，迁移不会改变移动端调用方式。

## Verification

- `go generate ./core/router`
- `go test ./core/account ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`

账号目录路径的依赖注入决定见 [账号云剪贴板桌面路径](2026-11-20-account-cloud-clipboard-go-route.md)。
