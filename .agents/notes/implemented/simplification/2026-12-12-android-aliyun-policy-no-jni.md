# Agent Note: Android 阿里云策略移除 JNI Rust 回退

Status: implemented

## Problem

Android 阿里云候选翻译的带 `Context` 策略已经调用 Go Core 的 `aliyun_translation`，但 Core 连接失败或返回非信封时仍调用无上下文 `call`，把同一份配置校验和默认值请求交给 JNI Rust。真实输入法因此可能在两个业务 owner 之间切换。

## Decision

带 `Context` 的阿里云策略只接受 Go Core 的完整信封。Core 不可用或协议异常时返回空结果，由现有候选翻译路由、配置校验和默认值读取沿用不可用语义。无上下文兼容入口和 `NativeClient.aliyunTranslation` 底层合同保持不变。

## Alternatives considered

保留回退可以在 Core 暂时失联时继续翻译，但会掩盖 Go 路由故障，并让凭据校验结果与候选路由来源不一致。删除全部无上下文入口会同时影响兼容测试和底层 JNI 合同，超出本片范围。

## Consequences

Android 真实阿里云候选翻译只有 Go Core 一个业务 owner。Core 不可用时不再静默使用 Rust 结果，设置页和输入法可以按现有空路由或不可用提示重试。无上下文测试边界仍可单独收窄。

## Verification

通过 `python3 scripts/test-android-aliyun-policy-routing.py`、`git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
