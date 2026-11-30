# Agent Note: 命名触屏皮肤库迁到 Go

Status: implemented

## Problem

`custom_skin_library` 的读取、创建、改名、更新和删除只涉及本地 JSON、文件锁、名称规范化与触屏皮肤设计校验，但仍由 Rust host-api 持有。

## Decision

Go 新增 `core/skin/library`，复用现有 `storage`、`filelock`、`prefs.TouchKeyboardSkinDesign` 和 Unicode grapheme 计数，保持 `CustomSkins/library.json`、`library.lock`、12 项上限、9 MiB 文件上限、32 个 grapheme 名称上限、重复名称与稳定错误码。每次变更在同一把锁下重新读取、规范化、原子写回并返回完整库。

macOS、Linux、Windows 和 Android 默认走 Go，iOS、HarmonyOS 与 `MSIME_CORE_ROUTE` 回退继续由 Rust 处理。

## Alternatives considered

- 继续让 Rust 处理。会让桌面和 Android 的命名皮肤库继续跨核心传输。
- 只迁移列表读取。这样变更仍有两套锁、规范化和容量规则。
- 在宿主界面各自保存 JSON。会复制持久化格式并破坏并发写入的一致性。

## Consequences

Go core 现在拥有该本地库的完整文件行为，触屏设计的字段规则仍集中在共享 `prefs`。没有改变 UI、皮肤默认值或社区下载协议。

## Verification

- `gofmt -w` 处理新增 Go 文件
- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/skin/library ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/skin/library ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/skin/library ./core/svc ./core/router/...`
- Windows 无 cgo 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
