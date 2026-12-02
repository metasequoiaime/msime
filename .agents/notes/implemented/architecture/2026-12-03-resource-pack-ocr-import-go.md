# Agent Note: Android OCR 模块本地导入迁到 Go

Status: implemented

## Problem

`ocr-module-android` 是单个锁定 APK，不需要归档成员提取，但 `resource_pack_install` 因它不在直接 `ResourcePackSet` 中而把本地文件导入交给 Rust。

## Decision

带本地文件的 `ocr-module-android` 请求复用 Go `ImportResourcePack` 和 `ResourcePackVerificationSet`，按编译期锁核对 APK 长度、SHA-256、清单和原子发布。无本地文件的网络安装、任务取消和 Android 模块运行时语义保持 Rust owner。

## Alternatives considered

继续回 Rust会让单文件 APK 走不必要的重复导入流程。把无本地文件的网络下载也切换到 Go会扩大范围并改变 Rust 的发布协议，因此本切片只接管本地文件。

## Consequences

Android OCR 模块的离线导入由 Go 负责，错误码、锁和资源包目录与其他 Go 资源包一致。网络安装和模块运行时仍保留 Rust 边界。

## Verification

- `go test ./core/resources ./core/svc -run 'ResourcePack|resourcePack' -count=1`
- `go vet ./core/resources ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
