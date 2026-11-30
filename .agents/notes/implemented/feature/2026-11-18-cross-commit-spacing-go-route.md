# Agent Note: 跨次上屏空格策略迁到 Go

Status: implemented

## Problem

`cross_commit_spacing` 根据应用、输入方案、本地模式、隐私状态和前一字符决定是否在新上屏文本前补一个空格。偏好包已经有配置校验和排除应用规则，但入口仍由 Rust 处理。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理。Go 复用 `prefs.CrossCommitSpacing` 的配置验证和应用匹配，保留允许的中文方案、本地模式、插件行、隐私/全角输入过滤，以及 CJK 统一表意文字范围和 ASCII 字母数字边界。移动端继续由 Rust 处理。

## Alternatives considered

只迁移应用开关判断、把 Unicode 边界交给各宿主会造成不同平台在扩展区汉字和全角字符上的差异，因此边界规则与状态过滤一起放进 Go svc。只切换路由而调用 Rust 不会迁移策略逻辑，因此不采用。

## Consequences

桌面跨次上屏策略进入 Go，输出只增加必要的前导空格，原文和 enabled 状态保持协议语义。实现不访问文件、网络或 Engine。

## Verification

svc 测试覆盖应用排除、隐私、全角、方案、本地模式、扩展汉字和无边界原文，router 测试覆盖桌面默认 Go 与逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
