# Agent Note: Android 联系人名单移除 JNI Rust 回退

Status: implemented

## Problem

Android 联系人页的名单读取和保存已经通过 `plugins` 的 `load_mentions`、`save_mentions` 操作接入 Go Core，但调用层在 Core 连接失败或返回非信封时仍调用 `NativeClient.plugins`。同一份联系人名单因此可能在 Go 和 Rust 两个业务 owner 之间切换。

## Decision

联系人页只接受 Go Core `plugins` 调用返回的完整信封。Core 不可用时返回 `storage` 失败信封，由现有页面失败提示处理，不再调用 JNI Rust。联系人读取、权限申请、电话本扫描和页面展示仍由 Android 宿主负责。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续保存联系人，但会掩盖 Go Core 接线问题并让持久化格式在两个 owner 间切换。把联系人扫描和权限 API 迁入 Go 会越过 Android 内容提供器与页面生命周期边界，超出本片范围。

## Consequences

Android 联系人名单的业务存储只有 Go Core 一个 owner。Core 失联时页面沿用现有读取失败或保存失败提示，重新进入或再次操作可以重试；联系人权限、电话本读取、JSON 字段和存储路径保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
