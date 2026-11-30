# Agent Note: HarmonyOS 账号设置同步入口迁到 Go

Status: implemented

## Problem

HarmonyOS 的 `account_harmony_settings_export` 和 `account_harmony_settings_apply` 仍由 Rust 处理，Go 核心已经承接了账号偏好文档、字段表校验和偏好目录 CAS，却没有覆盖鸿蒙自己的 `platform.harmony.*` 映射。这样鸿蒙与 Android、iOS 的宿主入口仍各自停留在旧路径，路由回退也无法逐方法验证。

## Decision

两个入口在 `ohos` 路由上交给 Go。Go 复用共享的输入设置、字段表、版本过滤、偏好存储和 CAS 规则，新增鸿蒙专属的触屏布局、主题、皮肤、键距、分离式键盘、符号栏和按键反馈映射。按键反馈继续由宿主注入，导出时不带反馈就省略三个键，应用时只有云端文档和字段表同时包含反馈键才要求宿主传入当前状态。14 键布局继续不上传，应用端保留本机已经选择的 14 键。每个入口仍可通过 `MSIME_CORE_ROUTE` 单独回退到 Rust。

## Alternatives considered

- 继续让 HarmonyOS 调 Rust，只接入 Go 路由表。这样不能让鸿蒙宿主使用 Go 的设置映射，也无法验证 `platform.harmony.*` 的 Go 行为。
- 直接复用 Android 的 `platform.android.*` 键。两台设备的键盘皮肤、键距和布局属于各自宿主，共用命名空间会让一台设备的同步覆盖另一台设备的选择。
- 在 `core/svc` 内重新实现所有偏好解析。这样会与 `core/account` 的 Android 和 iOS 规则产生第三份实现，字段类型、枚举跳过和 CAS 语义会漂移。

## Consequences

- HarmonyOS 的两个账号设置入口有 Go 实现和独立的路由回退测试，Rust 仍作为紧急回退路径保留。
- 路由生成器现在理解 `harmony` 对应的 Rust 目标环境 `ohos`，其它平台的默认路由不变。
- 本地测试覆盖导出键空间、14 键保护、主题降级、反馈复制、未知值跳过和缺少宿主反馈；尚未在 HarmonyOS 真机运行 Go 核心，因为当前 Go 宿主尚未有可用的 `ohos` 工具链和设备入口。
