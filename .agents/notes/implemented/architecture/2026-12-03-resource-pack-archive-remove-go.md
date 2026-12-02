# Agent Note: 归档资源包删除迁到 Go

Status: implemented

## Problem

`resource_pack_remove` 已能删除直接 `ResourceSet` 资源包，但 `voice-runtime` 的安装目录使用归档包成员清单，入口因此把删除请求交给 Rust。删除已发布目录只需要固定清单和安全目录操作，不需要重新解包归档。

## Decision

删除入口复用 `ResourcePackVerificationSet`，允许直接资源包和已表达为固定成员清单的归档包走同一套 Go 删除实现。安装、收编和归档解包仍保留各自的 Rust owner。

## Alternatives considered

继续让归档包删除走 Rust 会保留不必要的文件事务重复。把归档安装也一并迁移需要新增压缩包解析和平台成员提取，超出删除操作的边界，因此不采用。

## Consequences

已发布的 `voice-runtime` 目录可以由 Go 安全删除，缺失目录仍返回 `removed:false`。固定成员清单继续来自编译期锁，动态资源和未表达为固定成员的包保持 Rust 路径。

## Verification

- `go test ./core/resources ./core/svc -run 'ResourcePack|resourcePack' -count=1`
- `go vet ./core/resources ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
