# Agent Note: iOS 设置同步经 Go 接通原生边界

Status: implemented

## Problem

iOS 的设置同步已有 `msime_client_account_ios_settings_export` 和 `msime_client_account_ios_settings_apply` 原生 ABI，但 Go 路由仍在设置进程中重复执行字段过滤、映射计划和偏好提交。

## Decision

Go 服务新增 `AccountIOSSettingsEngine` 窄接口，分别承载 export 和 apply。注入该接口时，两个路由保留请求大小检查后把完整 JSON 交给 iOS 宿主 ABI，并返回原生 envelope。其他平台和没有该适配器的测试继续使用现有 Go 实现。

## Alternatives considered

继续让 Go 设置同步独立维护映射规则可以避免新增接口，但会让 iOS 设置进程和 Rust 宿主库出现重复的字段过滤与冲突处理。把偏好文件写回逻辑拆到 Go 和 Rust 两处会重复提交版本检查，因此没有采用。

## Consequences

iOS 设置同步的字段表、映射和提交冲突语义统一由原生宿主库处理，Go 只保留路由和回退实现。原始请求字节不被 Go 重建，整方法回退仍可用。

## Verification

新增测试确认注入原生边界后 export 和 apply 分别转发请求并返回 envelope。提交前运行 `go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`npm run verify-notes` 和 `git diff --check`。未运行 iOS 真机或静态库链接验证。
