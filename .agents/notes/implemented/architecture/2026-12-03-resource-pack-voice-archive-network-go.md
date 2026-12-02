# Agent Note: 语音运行库归档网络安装迁到 Go

Status: implemented

## Problem

`voice-runtime` 的本地 `.aar` 导入已经由 Go 处理，但没有本地文件的网络安装仍回 Rust。Android 归档地址、摘要和成员清单已经固定，可以复用同一套 Go 下载、提取和原子发布流程。

## Decision

Go 使用锁定的 Android AAR URL 下载归档，限制响应长度并校验归档摘要，再提取两个固定 `arm64-v8a` 成员并调用现有归档发布事务。网络策略、进度、取消和 HTTP 错误沿用资源包入口。其他平台归档和动态资源继续由 Rust 负责。

## Alternatives considered

继续让 Android 归档网络安装走 Rust 会保留与本地导入不同的资源包 owner。把所有平台归档同时迁移会引入 tar、xcframework 和签名规则，因此只处理已经有 Go ZIP 提取器的 Android AAR。

## Consequences

Android `voice-runtime` 的网络与离线安装共享 Go 的摘要、成员和原子发布逻辑。下载失败或提取失败不会发布不完整目录，其他平台的安装边界保持不变。

## Verification

- `go test ./core/resources ./core/svc -run 'ResourcePack|resourcePack|VoiceRuntime' -count=1`
- `go vet ./core/resources ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
