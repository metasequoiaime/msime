# Agent Note: Android 账号设置同步入口迁到 Go

Status: implemented

## Problem

Android 的 `account_settings_export` 和 `account_settings_apply` 已有 Go 侧设置映射、版本过滤、字段表校验和回放语料，但路由仍把两个入口交给 Rust，导致原生设置与本地备份不能使用同一份 Go 核心实现。

## Decision

两个入口在 Android 上路由到 Go。Go 处理偏好目录校验、共享偏好读写、版本过滤、Android 本地设置白名单、自定义键盘皮肤库、按键反馈和 `skipped` 结果。`account_settings_apply` 只在偏好实际变化时执行 CAS 保存，保留 Rust 的修订号和冲突语义。其他平台继续使用 Rust 路由。

## Alternatives considered

- 继续让 Android 调 Rust，只在 Go 中保留未接入的映射函数。这样不能完成 Android 宿主到 Go 的迁移，已有 Go 回放测试也不能覆盖生产入口。
- 先把账号设置逻辑复制到 `core/svc`，再逐步删除 `core/account` 的实现。这样会产生两份设置规则，版本过滤、皮肤库和字段类型容易漂移，因此复用现有 `core/account` 契约。

## Consequences

- Android 的账号设置同步入口不再经过 Rust 回退，紧急环境变量仍可单方法回退。
- iOS、HarmonyOS 和桌面账号设置入口保持原路由，后续切片分别处理各自宿主注入数据。
- Android 真机验收需要在设备端运行现有设置同步和本地备份测试，本切片只添加路由回退覆盖并复用现有设置差分语料。
