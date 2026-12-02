# Agent Note: 语音运行库归档本地导入迁到 Go

Status: implemented

## Problem

`resource_pack_install` 的 `voice-runtime` 本地导入请求选择的是 Android `.aar` 归档。普通 Go 资源包导入器只接收已经分开的成员文件，因此该请求一直整体回退 Rust。

## Decision

Go 只接管 `voice-runtime` 带本地文件的导入。实现按编译期锁校验归档文件长度和 SHA-256，使用 ZIP 读取器精确寻找锁定的两个 `arm64-v8a` 成员，拒绝目录、符号链接、重复成员、缺失成员和摘要不符，然后把提取出的成员交给现有原子资源包发布事务。无本地文件的网络安装、其他平台的 tar/xcframework、任务取消登记和归档下载继续由 Rust 负责。

## Alternatives considered

继续把 `.aar` 本地导入交给 Rust 可以避免实现归档读取，但会让 Go 已经拥有的资源包锁和发布事务在同一入口分裂。把所有平台归档一起迁移会同时引入 tar、xcframework 和平台签名规则，超出本切片范围，因此只处理当前 Android 锁定的 ZIP。

## Consequences

Android 语音运行库的离线导入不再需要 Rust 资源包 handler，成员提取后复用现有 Go 摘要、锁和原子发布语义。网络安装和其他归档格式仍有明确 Rust owner，后续可以按平台单独迁移。

## Verification

- `go test ./core/resources ./core/svc -run 'ResourcePack|resourcePack|VoiceRuntime' -count=1`
- `go vet ./core/resources ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
