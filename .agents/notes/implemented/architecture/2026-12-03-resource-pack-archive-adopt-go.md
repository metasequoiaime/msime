# Agent Note: 归档资源包成员收编迁到 Go

Status: implemented

## Problem

升级前已解压到本机目录的资源包成员需要被收编到新的资源包目录。`resource_pack_adopt` 只认直接 `ResourceSet`，因此 `voice-runtime` 的固定成员收编仍回退 Rust，尽管收编过程只需要安全改名、摘要核对和原子发布。

## Decision

资源包收编复用 `ResourcePackVerificationSet` 的固定成员清单。Go 继续负责来源目录安全检查、同文件系统改名、摘要核对、清单写入、锁和回滚。归档下载、解包以及没有固定成员清单的动态资源继续由 Rust 负责。

## Alternatives considered

继续让归档包收编走 Rust 会保留固定成员操作的重复 owner。把归档文件解析和成员提取一起放进 Go 会扩大切片并重复安装器逻辑，因此不采用。

## Consequences

包含已解压固定成员的 `voice-runtime` 来源目录可以由 Go 原子收编，缺失文件和摘要错误仍不会发布半成品。归档安装流程保持不变。

## Verification

- `go test ./core/resources ./core/svc -run 'ResourcePack|resourcePack' -count=1`
- `go vet ./core/resources ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
