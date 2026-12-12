# Agent Note: Android 候选皮肤画布移除 JNI Rust 回退

Status: implemented

## Problem

Android 候选皮肤画布已经提供 `skin_package` 和 `skin_resource` 的 Go Core 路由，但带 `Context` 的真实键盘路径在 Core 连接失败、协议异常或返回非信封时仍调用 `NativeClient`。候选皮肤资源因此可能在 Go 与 Rust 两个 owner 之间切换。

## Decision

带 `Context` 的候选皮肤清单和图片资源读取只接受 Go Core 的响应。Core 失败沿用现有候选皮肤失效处理，清单读取让本次解析失败，单张图片读取跳过该图片。无 `Context` 的纯文件测试和兼容构造入口继续使用旧 JNI 边界。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续绘制，但会掩盖 Go Core 接线问题，并让资源文件锁与校验在两个 owner 间切换。把 Android 图片解码和绘制迁入 Go 会跨越 Android `ImageDecoder`、动画 Drawable 和 View 生命周期边界，超出本片。

## Consequences

真实 Android 键盘的候选皮肤清单与图片资源业务只有 Go Core 一个 owner。Core 不可用时候选皮肤恢复为宿主安全配色或跳过不可读图片，旧 JNI 仍仅服务无上下文测试入口。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 错误阻断，未据此宣称设备验收完成。
