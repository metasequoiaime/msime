# Agent Note: Android 账号云剪贴板操作移除 JNI Rust 入口

Status: implemented

## Problem

Android 账号云剪贴板的开关、保留期、置顶、删除和清空已经有 Go Core 服务与路由，但 `RustAccount.cloudClipboard` 仍直接调用 `NativeClient.accountCloudClipboard`，而路由表也没有把 `account_cloud_clipboard` 应用到 Android。

## Decision

`account_cloud_clipboard` 在 Android 纳入 Go 路由。Java 侧为请求加入 `session_store` 后经 `CoreClientCalls` 调用 Go Core，只接受完整信封，Core 不可用时返回 `account_unavailable`，不再改走 JNI Rust。端到端内容驱动仍保留现有 Android 原生边界，本切片只收口不涉及内容的账号操作。

## Alternatives considered

保留 JNI 回退能在 Core 进程不可用时继续完成操作，但会让同一个账号操作在两个实现间切换，无法保证会话状态一致。把端到端驱动一并迁移需要 Android 安全存储与设备验收，范围超过本切片，因此继续保留该边界。

## Consequences

Android 账号云剪贴板的普通操作与其他已迁移账号请求使用同一 Go Core 路由，Core 故障会显式失败。`NativeClient.accountCloudClipboard` 暂时仍作为未使用的兼容 JNI 声明保留，后续清理需要单独验证设备测试和导出合同。

## Verification

通过 Go Core 路由单测、`go vet`、笔记校验和 `git diff --check`。Android 全量编译、模拟器和真机验收未运行，本机缺少 `ANDROID_SDK_ROOT`，不能据此宣称设备验收完成。
