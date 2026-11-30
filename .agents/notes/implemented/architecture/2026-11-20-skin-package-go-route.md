# Agent Note: 皮肤包校验入口迁到 Go

Status: implemented

## Problem

`skin_package` 会在资源读取和主题解析前再次校验已安装皮肤包。基础 manifest 已能由 Go 扫描，但这个独立校验入口仍固定经过 Rust。

## Decision

Go 复用 `catalog.LoadBasic` 校验基础包并返回相同的 `SkinSummary`。遇到高级 manifest 时，入口把原始请求交给 Rust，继续复用完整 TOML、图片和动画校验。请求边界、绝对目录和逐方法回退由 Go router 负责。

## Alternatives considered

- 直接返回基础包结构。会让高级包的资源读取看到不完整清单。
- 继续所有请求走 Rust。已迁移的基础扫描逻辑无法覆盖包校验入口。
- 在资源读取器里绕过 `skin_package`。会破坏每次读取重新验证清单的安全边界。

## Consequences

简单包的校验进入 Go，复杂包保持 Rust 精确路径，后续扩展扫描字段后可逐步减少 fallback。

## Verification

- `gofmt -w` 处理新增 Go 文件
- `go generate ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test ./core/skin/catalog ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/skin/catalog ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/skin/catalog ./core/svc ./core/router/...`
- Windows 无 cgo 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
