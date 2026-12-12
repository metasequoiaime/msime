# Agent Note: Android 文本编辑按键默认顺序移除 JNI Rust 回退

Status: implemented

## Problem

Android 文本编辑面板的默认按键顺序已经通过 `default_preferences` 调用 Go Core，但 Core 连接失败或返回非信封时仍调用 `NativeClient.defaultPreferences`。同一默认偏好因此可能在 Go 和 Rust 两个业务 owner 之间切换，Go Core 接线问题也会被旧实现隐藏。

## Decision

带 `Context` 的默认按键顺序只接受 Go Core 返回的完整信封。业务失败、连接异常或协议异常都返回空列表，由现有面板按不可用状态处理，不再调用 JNI Rust。无 `Context` 的兼容入口、已保存偏好解析和按键顺序格式保持不变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续显示默认顺序，但会让默认值 owner 在两个实现间切换并掩盖共享路由问题。把 Java 侧重新实现默认顺序会复制共享偏好规则并可能改变默认值，因此不采用。

## Consequences

Android 真实设置页面的默认按键顺序业务来源固定为 Go Core。Core 不可用时面板不会伪造默认值，页面可在下次读取时重试；已保存的有效顺序和无 `Context` 的预览入口不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
