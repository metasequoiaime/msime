# Agent Note: input.resource_packs 入口迁到 Go

Status: implemented

## Problem

`input.resource_packs` 要把所有资源包状态缩成当前桌面安装真正可提供的列表。过滤条件同时依赖运行平台、edition、HostOptions 中记录的资源目录和安装布局，参数错误还要保持 Host API 的 `dispatch_invalid_params` 信封。

## Decision

Go 复用 `core/resources.ResourcePackStatuses` 的完整资源包清单，并按 Rust `offered_by` 规则过滤。Go 读取绝对 `host_options_path`，在显式 edition、HostOptions edition 和 full 的顺序中选择版本，复用已迁移的语言词库记录校验，检查随包的五笔、读音、目标读音和落定模型文件。路由先覆盖 macOS、Linux，Windows 的 Ink 中文识别器探针继续由 Rust 处理，Android 和 iOS 继续 Rust。

## Alternatives considered

直接把所有资源包状态返回给设置页会让移动端专属或已经随包提供的资源包出现在桌面下载列表中。让 Go 调 Rust 做过滤会保留 Rust 作为入口 owner，也无法复用 Go 的清单状态，因此在 Go 侧完成过滤。

## Consequences

安装布局新增随包文件或 edition 的资源条件变化时，必须同步更新 Go 的安装状态判定和过滤测试。Windows Ink 识别器与 macOS bundle 运行库探测仍属于平台专属后续补强，当前锁未发布 macOS 语音运行库时不影响可用列表。

## Verification

- `go generate ./core/router`
- `go test ./core/resources ./core/svc ./core/router`
- `go test -race ./core/resources ./core/svc ./core/router`
- `go vet ./core/resources ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
