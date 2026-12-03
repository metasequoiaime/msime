# Agent Note: 打字统计路由扩展到移动端

Status: implemented

## Problem

Go 已经实现打字统计文档、批次和开关读取，但默认路由只覆盖桌面与 Android。iOS 和 HarmonyOS 仍通过 Rust dispatcher 访问同一份统计目录，移动端无法复用现有 Go 的锁和有界读写边界。

## Decision

将 `typing_statistics` 与 `typing_statistics_enabled` 默认 Go 路由扩展到 iOS 和 HarmonyOS。两个入口继续使用已有的统计目录、锁、文件格式和显式 `MSIME_CORE_ROUTE` Rust 回退，不复制平台实现。

## Alternatives considered

继续让移动端保留 Rust 可以避免修改路由表，但会让相同的统计文件在移动平台继续走另一套实现。只扩展 `typing_statistics` 而保留开关读取为 Rust 会保留跨语言边界，因此两个同一目录的入口一起切换。

## Consequences

iOS、HarmonyOS、Android 和桌面现在共享 Go 的统计读写与开关读取逻辑。移动交叉构建和真机验收不在本机执行，设备验证仍由后续平台检查完成。

## Verification

路由表、生成表、平台边界断言和移动端 Rust 回退测试已更新。提交前完成 `gofmt`、`git diff --check` 和笔记树/格式校验。移动端 Go 单测因本机新 worktree 的模块缓存缺失且磁盘空间紧张未运行。
