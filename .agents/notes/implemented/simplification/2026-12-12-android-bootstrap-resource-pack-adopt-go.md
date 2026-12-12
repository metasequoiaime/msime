# Agent Note: Android Bootstrap 资源包收编只走 Go Core

Status: implemented

## Problem

Android `Bootstrap` 在安装包升级和按需词库收编时已经持有 `Context`，但仍调用 `ResourcePacks.adopt(File, ...)` 和 `ResourcePacks.installed(File, ...)`。这些无上下文入口直接进入 JNI Rust，使资源包发布锁和摘要校验在同一启动流程里存在两个实现 owner。

## Decision

`Bootstrap` 的资源包收编和已安装状态判断统一调用带 `Context` 的 `ResourcePacks` 入口。它们通过 Android Core IPC 使用 Go `resource_pack_adopt` 和 `resource_packs`。调用范围包括首次准备前的日文词典、五笔码表、离线释义和语言词库收编，以及已有配置刷新时的随包资源补齐。无上下文资源包目录读取仍由输入法加载本地语音运行库的兼容路径保留，资源包异步安装和取消不在本片改动。

## Alternatives considered

保留 Bootstrap 的 JNI 回退可以在 Core 尚未建立连接时继续操作，但会让同一把启动锁保护的资源包事务在 Go 与 Rust 两个 owner 间切换。把 Core 服务启动和 Bootstrap 锁重新编排成更大的改动会扩大首次启动验证面，因此沿用现有 `CoreBinding` 启动顺序，让 Core 不可用时按现有失败处理在下一次准备重试。

## Consequences

Android Bootstrap 的资源包收编不再静默切回 Rust，Go Core 不可用时保留原文件并记录现有失败日志，下一次启动可重试。资源包目录的无上下文读取仍未宣称完成迁移。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。

本片收窄了 [Android 资源包状态读取只走 Go Core](2026-12-12-android-resource-pack-state-go.md) 中暂留的 Bootstrap 早期边界。
