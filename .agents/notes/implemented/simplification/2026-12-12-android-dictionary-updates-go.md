# Agent Note: Android 词库更新动作移除 JNI Rust 回退

Status: implemented

## Problem

Android 原生词库更新页已经优先调用 Go Core 的 `personal_dictionary_request`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.personalDictionaryRequest`。版本、节流、下载和校验动作因此可能在 Go 与 Rust 两个 owner 之间切换。

## Decision

词库更新动作只接受 Go Core 的完整信封。Core 连接、协议或业务失败直接返回空状态，由页面沿用既有“暂不可用”提示，不再调用 JNI Rust。

## Alternatives considered

保留 JNI 回退可以让旧宿主继续请求更新，但会掩盖 Go Core 接线问题，并让下载锁和版本状态在两个 owner 间漂移。把原生设置页面和网络下载迁入 Go 会跨越 Android 页面生命周期和通知边界，超出本片。

## Consequences

Android 词库更新动作只有 Go Core 一个业务 owner。Core 不可用时页面保持原词库并提示稍后重试，个人词条和学习记录不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
