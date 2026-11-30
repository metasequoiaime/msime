# Agent Note: 候选选中文字颜色更新迁到 Go

Status: implemented

## Problem

`candidate_color_update` 为设置页的候选选中文字颜色返回偏好补丁，负责颜色格式校验、十六进制大写、切换自定义主题、继承当前主题基底和重置皮肤槽位。完整规则已经在 `core/prefs.SelectedTextUpdateFor` 中，但桌面路由仍由 Rust 处理。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理 `candidate_color_update`，移动端继续由 Rust 处理。svc 保留 1 KiB 请求上限、`current` 缺省系统主题、`value` 的字符串或 null 形状，以及共享偏好补丁的字段和错误。

## Alternatives considered

在 svc 中重新验证颜色和主题状态会与 `core/prefs.CustomTheme.Validate` 产生两套规则，因此直接复用 `prefs.SelectedTextUpdateFor`。只切换路由并调用 Rust 不会迁移颜色更新业务，因此不采用。

## Consequences

桌面设置页可以直接从 Go core 取得候选颜色补丁，偏好保存仍由调用方完成。颜色选择和清除都不访问网络或文件，Rust 回退仍可按单方法环境变量启用。

## Verification

svc 测试覆盖颜色选择、清除和类型错误，router 测试覆盖桌面默认 Go 与逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
