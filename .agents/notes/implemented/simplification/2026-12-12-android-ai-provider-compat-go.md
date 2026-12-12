# Agent Note: Android AI 设置兼容入口收窄

Status: implemented

## Problem

Android AI 设置页的目录、服务切换和模型列表都已经由带 `Context` 的 Go Core 路径提供，但 `AiProviderSettings` 仍暴露不带 `Context` 的旧 JNI 兼容方法。它们没有真实产品调用方，却让设置业务继续看起来可以绕过 Go Core。设备回归也直接调用这些旧方法，导致测试守着已经不属于产品页面的边界。

## Decision

`AiProviderSettings` 只保留带 `Context` 的 `catalog`、`switchProvider` 和 `fetchModels`。设备回归通过 `CoreClientCalls` 读取 Go Core 目录，并用带 `Context` 的切换方法验证字段槽位和凭据、提示词保持不变。`NativeClient` 中对应的底层 JNI 导出和清单本片不删除，留给独立的 JNI 合同收编切片处理。

## Alternatives considered

继续保留无 `Context` 方法可以让旧设备回归不改，但会保留没有产品调用方的 Java 兼容面，并让测试继续把 JNI Rust 当作 AI 设置的可用 owner。一次性删除底层 JNI 导出可以更彻底地收窄边界，但会同时改动 JNI 合同清单和原生桥，超出本片的 Java 入口收窄范围。

## Consequences

Android AI 设置页面和设备回归只能通过 Go Core 获取目录和计算切换补丁，旧 Java 兼容入口不再可调用。底层 JNI 导出暂时仍在合同清单中，后续删除时需要单独更新 `NativeClient`、`client_jni.cpp`、验证脚本和导出清单。设备测试仍覆盖真实原生页面的模型请求和保存行为，本片没有把设备验证写成已完成。

## Verification

通过 `pnpm run verify-notes`、`git diff --check`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。`bash scripts/verify-local.sh --quick` 的 Rust、Wasm、Linux 原生宿主和大多数契约检查通过，但整体仍因主线已有的 `android jni names`、`android host java` 及独立 Java 合成检查失败而返回非零。Android 全量编译和设备验收仍受这些主线 Java 编译错误与本机未配置 `ANDROID_SDK_ROOT` 阻断。
