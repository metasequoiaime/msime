# Agent Note: Android 九键双拼键面移除 JNI Rust 回退

Status: implemented

## Problem

Android 键盘的九键双拼键面已经通过 `nine_key_shuangpin_layout` 调用 Go Core，但 Core 连接失败或返回非信封时仍调用 `NativeClient.nineKeyShuangpinLayout`。同一个键面请求因此可能在 Go 和 Rust 两个业务 owner 之间切换，Go 路由接线问题也会被旧实现隐藏。

## Decision

九键双拼键面只接受 Go Core 返回的完整信封。业务失败、连接异常或协议异常都返回 `nine_key_layout_unavailable` 错误信封，由现有解析逻辑将不可用结果收敛为空键面，键盘继续显示数字键。`NativeClient.nineKeyShuangpinLayout` 不再作为该入口的运行时回退。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续显示字母键面，但会让同一请求在两个 owner 间切换并掩盖共享路由问题。把九键键面解析和原生键盘布局一起迁入 Go 会跨越输入会话、偏好快照和 Android View 生命周期边界，超出本片范围。

## Consequences

Android 九键双拼键面的业务来源固定为 Go Core，Core 不可用时退回既有的纯数字键面，重新进入键盘后可以再次请求。Rust C ABI 和无 `Context` 的其他宿主入口保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
