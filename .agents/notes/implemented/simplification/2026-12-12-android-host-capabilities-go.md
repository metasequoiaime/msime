# Agent Note: Android 辅助码能力读取移除 JNI Rust 回退

Status: implemented

## Problem

Android 输入方案页的辅助码内置方案目录已经优先调用 Go Core 的 `host_capabilities`，但 Core 连接失败时仍调用 `NativeClient.hostCapabilities`。辅助码方案列表因此可能由两个 owner 提供不同的能力集合。

## Decision

辅助码能力读取只接受 Go Core 的完整信封。Core 连接、协议或业务失败时清空远端列表并沿用页面已有内置默认方案，不再调用 JNI Rust。插件目录路径和其他兼容能力读取不在本片改变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时显示旧能力集合，但会掩盖 Go Core 接线问题，让设置页出现与共享规则不一致的辅助码方案。把默认方案也迁为宿主动态读取会改变 Core 不可用时的稳定降级行为，超出本片。

## Consequences

Android 辅助码方案目录只有 Go Core 一个动态 owner。Core 不可用时仍显示现有内置方案，导入插件和偏好写入行为保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
