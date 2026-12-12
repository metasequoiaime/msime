# Agent Note: Android 资源包安装移除 JNI Rust 回退

Status: implemented

## Problem

Android 资源包安装已经通过 Go Core 的 `resource_pack_install` job 提供进度和结果，但 Core 失败时仍回退到 JNI Rust 安装器。

## Decision

安装任务只接受 Go Core job 的结果，Core 不可用时返回资源包不可用。取消、进度监听、导入文件和发布后的权限处理保持不变。

## Alternatives considered

保留回退会让同一资源包在两个安装器之间切换，导致临时目录、锁和进度来源不一致。将 Rust 安装器继续作为真实 owner 不符合迁移目标，因此不保留回退。

## Consequences

Android 资源包安装统一由 Go Core job 负责，Core 失联时明确失败，不会继续下载或发布旧 Rust 结果。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
