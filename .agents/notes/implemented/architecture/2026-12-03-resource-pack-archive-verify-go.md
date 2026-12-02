# Agent Note: 归档资源包发布校验迁到 Go

Status: implemented

## Problem

`resource_pack_verify` 已经能验证直接 `ResourceSet` 资源包，但 `voice-runtime` 使用归档安装流程，虽然发布目录最终只包含固定成员，验证仍整体回退 Rust。

## Decision

资源包层新增只读的 `ResourcePackVerificationSet`。它优先从编译期资源包规格中取得固定成员清单，再回退到直接 `ResourcePackSet`。验证入口复用同一份目录、清单、摘要、长度和符号链接检查。归档下载、解包和安装事务继续由 Rust 负责。

## Alternatives considered

继续让归档包验证走 Rust 可以避免增加入口，但会让发布后的固定文件校验存在两个 owner。把归档下载和解包整体复制到 Go 会扩大切片并重复 Rust 的归档事务，因此不采用。

## Consequences

已安装 `voice-runtime` 目录的完整性检查由 Go 负责，归档安装行为保持不变。资源包清单仍以编译期锁为信任根，动态目录和其他未表达为固定成员的包继续保留 Rust。

## Verification

- `go test ./core/resources ./core/svc -run 'ResourcePack|resourcePack' -count=1`
- `go vet ./core/resources ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
