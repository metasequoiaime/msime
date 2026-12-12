# Agent Note: Android 语音服务切换移除 JNI Rust 回退

Status: implemented

## Problem

Android 语音服务切换已经优先调用 Go Core 的 `voice_provider_update`，但 Core 连接失败、协议异常或返回非信封时仍调用 `NativeClient.voiceProviderUpdate`。服务字段和凭据槽位因此可能由两个 owner 分别计算。

## Decision

语音服务切换只接受 Go Core 的完整信封和对象补丁。Core 连接、协议或业务失败统一转为既有 `voice_provider_update_failed` 校验错误，不修改待保存文档，也不调用 JNI Rust。

## Alternatives considered

保留 JNI 回退可以让旧宿主在 Core 不可用时继续切换，但会让地址、模型清空和凭据槽位策略在两个 owner 间漂移。把 Android 凭据存储和页面提交一并迁入 Go 会跨越宿主敏感字段边界，超出本片。

## Consequences

Android 语音服务切换只有 Go Core 一个业务 owner。Core 不可用时调用方保持原偏好并显示既有失败处理，字段清空、槽位过滤和保存时机不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 编译错误阻断，未据此宣称设备验收完成。
