# Agent Note: Android 候选翻译移除 JNI Rust 回退

Status: implemented

## Problem

Android 候选翻译的自定义、小牛、腾讯、阿里云和 AI 描述器与响应解析已经优先调用 Go Core，但 Core 连接失败或返回非信封时仍调用 `NativeClient`。翻译请求构造、网络响应解析因此可能在 Go 与 Rust 两个 owner 之间切换。

## Decision

带 `Context` 的候选翻译描述器和响应解析只接受 Go Core 的完整信封。Core 不可用时返回空描述器或空译文，沿用现有记忆、退避和候选空结果行为。无 `Context` 的纯测试和兼容构造入口继续使用旧 JNI 边界。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续翻译，但会掩盖共享请求签名、鉴权和解析接线问题。把 Android 网络传输、凭据和候选生命周期全部迁入 Go 会跨越宿主 HTTP 传输与键盘异步边界，超出本片。

## Consequences

真实 Android 键盘的候选翻译业务只有 Go Core 一个 owner。Core 不可用时本次翻译不显示结果，网络失败退避和已有缓存不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
