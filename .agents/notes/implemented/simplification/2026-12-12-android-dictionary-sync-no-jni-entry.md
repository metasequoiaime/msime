# Agent Note: Android 字典同步移除无上下文 JNI 入口

Status: implemented

## Problem

`DictionaryWebDavSync` 的真实设置页和键盘路径已经通过带 `Context` 的调用进入 Go Core，但设备冒烟仍依赖无上下文的 `open(String, String, String)`，使 Java 层继续保留 `NativeClient.dictionarySync` 的第二条业务入口。该入口只服务测试，无法证明发布路径的 Go Core 接线。

此前的 Go Core 接线决定见[Android 字典同步移除 JNI Rust 回退](2026-12-12-android-dictionary-sync-go.md)。本篇把那篇记录的兼容边界继续收窄。

## Decision

`DictionaryWebDavSync` 只接受带 `Context` 的打开方式。设备冒烟仍使用临时 HostOptions、目录和合成设备名，但把这些参数交给带 `Context` 的构造入口，由 `CoreClientCalls` 调用 Go Core 的 `dictionary_sync`。类内不再保留无上下文分支，也不再调用 `NativeClient.dictionarySync`。

设备冒烟中直接构造 `NativeClient` 请求的底层 JNI 检查继续保留，用来验证 JNI 导出本身；Java 业务层的同步检查通过 Go Core 完成。

## Alternatives considered

保留无上下文重载可以让设备测试继续直接调用 JNI，改动更小，但会让测试替身继续扩大 Rust 业务入口，也无法覆盖 Java 层实际使用的 Go Core 路径，因此不采用。把临时目录和 HostOptions 写入正式应用偏好再调用无参数 `open(Context)` 会污染设备状态并失去临时隔离，因此不采用。

## Consequences

Android 的字典同步 Java 业务层只有 Go Core 一个调用路径，Core 连接失败或返回无效信封时沿用 `invalid_response`，不会切回 JNI Rust。设备冒烟同时保留底层 JNI 的请求形状检查和独立的 Go Core Java 层检查。后续若要删除 `NativeClient.dictionarySync`、`client_jni.cpp` 导出或导出清单，仍需单独核对其他平台和宿主的调用者。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust` 和 `python3 scripts/test-go-no-sqlite.py`。Android 全量编译和设备模拟器验收仍受当前环境缺少 `ANDROID_SDK_ROOT` 限制，未据此宣称设备验证完成。
