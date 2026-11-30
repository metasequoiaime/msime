# Agent Note: 皮肤导入入口迁到 Go

Status: implemented

## Problem

`skin_import` 是移动设置页把用户选中的皮肤目录复制到宿主皮肤根目录的入口。Go 已有皮肤 manifest 基础校验和私有目录 API，但请求仍固定经过 Rust，桌面和 Android 的这条文件复制路径没有进入 Go core。

## Decision

Go 在 macOS、Linux、Windows 和 Android 接管候选皮肤的 `skin_import`。入口严格校验必填字段、绝对路径、外部皮肤目录名和普通 `skin.toml`，在受预算限制的暂存目录中复制普通文件与子目录，再以同目录改名完整替换旧包。源目录中的符号链接跳过，目标目录和文件使用共享存储 API 的不跟随链接和私有权限规则。清单统一交给 Go 的 `catalog.Load` 校验。iOS、HarmonyOS 及显式回滚路由仍由 Rust 提供。

## Alternatives considered

- 直接用 `os.CopyFS` 或 `filepath.Walk` 复制。它们不能同时保持不跟随链接、目标目录句柄绑定和暂存目录的原子替换约束。
- 所有 manifest 都由 Go 接管。会把复杂清单当成基础清单，导致导入后的包被目录扫描器忽略或丢失字段。
- 继续所有请求走 Rust。会让已经迁移的基础 manifest 校验和 Go 存储边界无法覆盖实际入口。

## Consequences

桌面和 Android 的文件夹导入由 Go 校验和复制。已有包会被完整替换，失败时旧包保持不变。导入复制只保留普通文件和目录，源目录符号链接沿用 Rust 的跳过规则。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/skin/folder ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/skin/folder ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/skin/folder ./core/svc ./core/router/...`
- Windows 与 Android arm64 `GOOS=... go test -c ./core/svc`
- `go generate ./core/router`
- `pnpm run verify-notes`
- `git diff --check`
