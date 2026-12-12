# Agent Note: Android 九键双拼布局移除 JNI Rust 回退

Status: implemented

## Problem

Android 九键双拼设置页已经优先调用 Go Core 的 `nine_key_shuangpin_layout`，但 Core 连接失败或返回非信封时仍重新调用 `NativeClient.nineKeyShuangpinLayout`。布局校验和错误说明因此可能来自两个 owner。

## Decision

九键双拼布局查询只接受 Go Core 的完整信封。Core 连接、协议或业务失败返回既有的空布局结果，不再调用 JNI Rust，表编辑、导入导出和错误展示逻辑保持不变。

## Alternatives considered

保留 JNI 回退可以让设置页在 Core 暂时不可用时继续校验，但会掩盖共享布局接线问题并使校验规则分叉。把 Android 表编辑界面迁入 Go 会跨越原生输入控件和文件选择器边界，超出本片。

## Consequences

Android 九键双拼布局校验只有 Go Core 一个业务 owner。Core 不可用时当前编辑内容不通过校验，用户可以稍后重试，偏好文件不会写入第二套结果。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
