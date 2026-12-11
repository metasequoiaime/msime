# Agent Note: Android 遥测移除业务 Rust 回退

Status: implemented

## Problem

Android 的遥测入口已经在 Go 路由表中覆盖 `telemetry_begin`、`telemetry_clear`、`telemetry_consent`、`telemetry_end`、`telemetry_flush` 和 `telemetry_record_crash`，但 `Telemetry.telemetry` 在 Go Core 连接失败或返回非信封时仍调用对应的 `NativeClient` JNI 方法。同一份队列、授权和会话状态因此可能由 Go 与 Rust 两个 owner 处理。

## Decision

带 `Context` 的 Android 遥测生命周期、授权、刷新和系统诊断记录只调用 Go Core，并把连接或信封错误交给既有的 best-effort 调用方处理。崩溃线程最后写入现场、原生崩溃处理器安装/解除和捕获目录仍保留 Android 的直接 JNI 边界，因为这些步骤不能等待 Core IPC。

## Alternatives considered

继续保留连接失败时的 JNI 回退可以让 Core 进程未启动时暂时上报，但会让同一状态目录在两个实现间竞争，也会隐藏 Go Core 启动或路由接线问题。把崩溃线程的最后写入也改成 Core IPC 会在进程已处于故障状态时增加阻塞和依赖，超出本切片的安全边界。

## Consequences

正常 Android 遥测业务只有 Go Core 一个 owner，Core 不可用时按既有 best-effort 语义记录不可用并等待下一次生命周期事件重试。崩溃收尾仍能在没有 Core 的情况下写入本地现场，原生捕获 ABI 和文件格式不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`pnpm run verify-notes` 和 `git diff --check`。Android Gradle 全量编译受主线已有 Java 错误阻断，未据此宣称设备验收完成。

