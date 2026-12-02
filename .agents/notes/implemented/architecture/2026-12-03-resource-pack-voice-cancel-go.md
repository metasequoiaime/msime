# Agent Note: 语音运行库归档任务取消迁到 Go

Status: implemented

## Problem

`voice-runtime` 的 AAR 安装已由 Go 负责下载、提取和发布，但资源包取消入口仍只把直接 `ResourcePackSet` 视为 Go owner。取消请求因此继续调用 Rust，无法中止 Go 的归档下载和成员提取。

## Decision

归档导入和归档网络导入都登记现有 Go 资源包任务上下文，取消入口使用固定成员清单识别 `voice-runtime` 为 Go-owned。下载、ZIP 读取、摘要校验和发布阶段统一响应任务取消。

## Alternatives considered

继续把取消交给 Rust 会留下无效的双 owner 取消路径。新增独立文件取消协议会与现有 Go 任务登记重复，因此复用现有进程内任务表。

## Consequences

Android 语音运行库的网络和离线归档导入可以由 `resource_pack_cancel` 中止，直接资源包和归档资源包使用同一取消语义。其他未迁移归档仍继续调用 Rust。

## Verification

- `go test ./core/resources ./core/svc -run 'ResourcePack|resourcePack|VoiceRuntime' -count=1`
- `go vet ./core/resources ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
