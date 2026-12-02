# Agent Note: Android OCR 模块网络安装迁到 Go

Status: implemented

## Problem

`ocr-module-android` 的 APK 锁已存在，Go 资源包规格也已经记录了它的固定成员，但 `ResourcePackSet` 没有公开该规格，导致没有本地文件的安装请求无法进入 Go 下载、摘要和原子发布流程。

## Decision

将 `ocr-module-android` 的固定资源规格加入 Go `ResourcePackSet`。现有 `resource_pack_install` 网络路径因此按 APK 锁文件下载并发布，网络缺失直接由 Go 返回资源包网络错误。其他平台和 OCR 运行时行为保持不变。

## Alternatives considered

继续让 OCR 网络安装回 Rust 会保留与其他固定资源包不同的下载 owner。把 APK 内容解析为运行时模块放入本切片会改变宿主加载边界，因此只迁移资源包下载和发布。

## Consequences

OCR APK 的来源 URL、摘要、大小和发布清单由 Go 统一处理，Rust 仍负责任务取消和运行时模块加载。

## Verification

- `go test ./core/resources ./core/svc -run 'ResourcePack|resourcePack' -count=1`
- `go vet ./core/resources ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
