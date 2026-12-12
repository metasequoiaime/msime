# Agent Note: Android 五笔查码移除 JNI Rust 回退

Status: implemented

## Problem

Android 五笔查码页已经有 Go Core 的 `personal_dictionary_request` 路径，但查询失败或响应不是完整信封时仍调用 `NativeClient.personalDictionaryRequest`。查码因此可能在 Go 和 Rust 两个 owner 间切换。

## Decision

五笔查码只接受 Go Core 的完整信封。Core 连接、协议或业务失败直接显示既有查码失败状态，不回退到 JNI Rust。设备验收继续通过页面真实调用验证 `wubi_codes`。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续查码，但会掩盖设置服务接线问题并使同一份五笔码表存在两个入口。底层 `NativeClient` 导出和独立打包 smoke 的 JNI 合同仍留给后续底层收编切片。

## Consequences

Android 五笔查码的业务来源固定为 Go Core。Core 不可用时页面显示失败，其他码表展示、当前码表标记和设备验收流程不变。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。本机未配置 `ANDROID_SDK_ROOT`，未运行 Android 宿主检查或模拟器验收。
