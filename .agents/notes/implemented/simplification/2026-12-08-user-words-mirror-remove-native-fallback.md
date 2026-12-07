# Agent Note: 删除个人词条镜像的 iOS Rust 原生回退

Status: implemented

## Problem

个人词条镜像的捕获、发布、应用和延迟处理已经由 Go 的 `userwords.Runner` 与窄个人词库 Engine 实现，iOS 设置应用仍注入 `msime_client_user_words_mirror`，使完整镜像请求绕过 Go。

## Decision

移除 `UserWordsMirrorEngine` 依赖、iOS cgo 适配和设置 transport 注入字段。镜像编排统一由 Go 持有，词条读取、编辑和维护租约继续通过 `PersonalDictionaryEngine` 注入，显式方法级 Rust 回退机制保留。

## Alternatives considered

继续使用原生完整入口可以保留 iOS 的旧宿主编排，但会让 Go 已实现的账号与词条边界继续分裂。把个人词库算法复制进镜像服务会击穿 Engine 所有权，因此只复用已有窄接口。

## Consequences

iOS 与其他平台共用 Go 的镜像状态、冲突、延迟和错误处理，词库底层读写仍由共享 Engine 提供。键盘扩展独立 ABI 不在本切片范围内。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py` 和 `git diff --check`。
