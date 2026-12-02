# Agent Note: 普通资源包网络导入取消迁到 Go

Status: implemented

## Problem

普通锁定资源包的网络安装已经由 Go 下载和发布，但任务登记在下载入口缺失。`resource_pack_cancel` 因此无法中止网络 fetch，取消响应与归档导入不一致。

## Decision

网络导入入口复用现有 Go 资源包任务表，在开始下载前登记资源包上下文。fetch 在取消期间返回错误时统一转换为资源包导入取消错误，让服务层保持已有错误码。

## Alternatives considered

继续只在本地文件复制阶段登记任务会留下网络下载无法取消的窗口。新增网络专用取消协议会重复现有资源包任务表，因此没有采用。

## Consequences

普通直接锁定资源包的网络下载可以由 `resource_pack_cancel` 中止，下载和发布事务继续使用同一 Go owner。未迁移的动态资源格式仍保持 Rust 路径。

## Verification

- `go test ./core/resources ./core/svc -run 'ResourcePack|resourcePack|VoiceRuntime' -count=1`
- `go vet ./core/resources ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
