# Agent Note: Android 路由 fixture 覆盖完整 Go 路由

Status: implemented

## Problem

通用 Router 测试 fixture 没有把 `phase2AndroidGoMethods` 加入 Rust 回退覆盖。随着 Android 路由逐批迁移，完整 Android 测试二进制会因 `list_font_families`、`resolve_font_families`、`migrate_android_key_layout` 和 `typing_statistics_enabled` 没有 Go handler 而在构造 Router 时失败。另有桌面 route 测试用 `linux` build tag，Android 目标也满足该 tag，导致它们在 Android 上错误执行并把桌面默认 Rust 路由当成失败。

## Decision

让通用 fixture 与其它 Android Go 方法集合一样，把 `phase2AndroidGoMethods` 显式覆盖为 Rust。桌面 route 测试统一改为 `linux && !android`，Android 由对应的 Android route 测试覆盖。生产路由和设备专项测试不变。

## Alternatives considered

无。fixture 必须覆盖每个生产默认 Go 路由，否则通用测试无法构造纯 Rust 回退环境。

## Consequences

Android 完整 Router 测试现在只运行 Android 适用的 route 入口，桌面专属入口继续由桌面目标验证。

## Verification

Android arm64 测试二进制完整运行、`core/router` race、Android target vet 和 `git diff --check` 覆盖修复。
