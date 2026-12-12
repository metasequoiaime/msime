# Agent Note: Android 资源包操作移除 JNI Rust 回退

Status: implemented

## Problem

Android 资源包卸载和收编已经有 Go Core 的 `resource_pack_remove`、`resource_pack_adopt` 路由，但带 `Context` 的入口在 Core 失败时仍调用 JNI Rust。

## Decision

两个带 `Context` 的操作只接受 Go Core 的完整信封。Core 不可用或协议无效时返回现有资源包失败，不切换到 JNI Rust。异步安装任务和取消语义留在后续独立切片。

## Alternatives considered

保留回退会让资源包状态文件在两个实现间交替修改，容易产生发布目录和锁状态不一致。把异步安装一起改动会扩大验证面，因此单独保留。

## Consequences

Android 资源包卸载和收编统一由 Go Core 负责，失败时显式返回资源包错误。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
