# Agent Note: Android 剪贴板历史移除 JNI Rust 回退

Status: implemented

## Problem

Android 带 `Context` 的剪贴板历史存储已经优先调用 Go Core 的 `mobile_clipboard_history`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.mobileClipboardHistory`。设置页和键盘因此可能让同一份历史文件在 Go 与 Rust 两个 owner 之间切换。

## Decision

带 `Context` 的剪贴板历史请求只接受 Go Core 的完整信封；Core 业务失败、连接异常或协议异常沿用现有不可用错误。设备冒烟也通过带 `Context` 的产品构造入口验证，旧的无上下文构造器和 JNI 请求分支一并移除。

## Alternatives considered

保留 JNI 回退可以兼容 Core 未启动的旧宿主，但会隐藏 Go Core 接线问题并造成跨 owner 文件锁竞争。设备冒烟原先直接构造无上下文存储，继续保留会让验证绕过产品路径，因此改用 `forMode(Context, MAIN)`。

## Consequences

Android 设置页、真实键盘和设备冒烟的剪贴板历史业务只有 Go Core 一个 owner；Core 不可用时明确失败并等待上层重试，历史格式、目录和模型转换保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 错误阻断，未据此宣称设备验收完成。
