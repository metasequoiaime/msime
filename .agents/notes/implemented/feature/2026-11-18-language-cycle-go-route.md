# Agent Note: 中日英循环状态机迁到 Go

Status: implemented

## Problem

`language_cycle` 是宿主按循环快捷键切换中、日、英模式时调用的纯状态机。它不访问 Engine、网络或文件，但仍由 Rust dispatcher 处理，Go core 的偏好方案类型已经具备复用这套状态规则的条件。

## Decision

六个平台默认由 Go 处理 `language_cycle`。Go 保留开关关闭时返回 `null`、中→日→英→中顺序、组字时 `commit_raw`、英文回中文优先使用历史中文方案，以及所有状态码错误文本。移动端继续由 Rust 处理。

## Alternatives considered

只在 svc 中复制模式数字和方案数字会让枚举映射与偏好类型分离，未来新增方案时容易漂移，因此直接复用 `core/prefs` 的输入方案和中文方案枚举。仅切换路由而调用 Rust 不会迁移状态机本身，因此不采用。

## Consequences

桌面循环状态机进入 Go，响应保持原有数字协议和 `null` 语义。该入口仍是纯函数，不引入 Engine 依赖；移动端路由边界保持不变。

## Verification

svc 测试覆盖完整循环、组字提交、关闭开关和非法状态码，router 测试覆盖桌面默认 Go 与单方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。


## 移动端路由扩展

本切片把 `language_cycle` 默认 Go 路由扩展到 iOS 与 HarmonyOS，继续复用共享方案枚举和状态机，保留显式 Rust 回退。
