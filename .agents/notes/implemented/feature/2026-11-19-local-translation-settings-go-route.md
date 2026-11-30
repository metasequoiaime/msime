# Agent Note: 本地翻译设置迁到 Go

Status: implemented

## Problem

`local_translation_settings` 读取或按修订号保存本地翻译设置。启用本地翻译时，它还要切换候选翻译总开关并关闭账号、腾讯、小牛、自定义和 AI 翻译，保留这些服务的凭据。桌面设置仍由 Rust dispatcher 处理。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理设置读取与 CAS 保存。Go 复用 `PreferencesStore` 的锁、修订号和原子写入，复刻本地翻译选择规则，移动端继续 Rust。

## Alternatives considered

只保存 `local_translation` 字段会留下其它翻译服务同时启用的行为差异。让宿主自行改多个偏好字段会绕过共享存储的 CAS 和未知字段保留，因此不采用。

## Consequences

本地翻译设置页面可以通过 Go 完成读取、冲突检测和保存，凭据继续由偏好存储保留且不进入响应。测试使用临时合成目录和语言值，不接触真实用户数据。

## Verification

svc 测试覆盖默认读取、启用时的服务互斥、修订号冲突和无效语言，router 测试覆盖桌面默认 Go 与 Rust 回退。提交前运行 Go 普通/race/vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
