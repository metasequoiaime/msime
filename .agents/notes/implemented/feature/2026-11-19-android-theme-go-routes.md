# Agent Note: Android 主题目录与应用主题解析迁到 Go

Status: implemented

## Problem

Go core 已有 `theme_catalog`、`app_theme_catalog` 和 `resolve_app_theme` 的共享主题实现，但路由只覆盖桌面平台。Android 仍通过 Rust dispatcher 处理同一组不访问文件的主题业务。

## Decision

路由表把这三个方法的 Go 范围扩展到 Android。现有 `core/theme` 根据 `hostplatform.Android` 过滤主题目录，应用主题目录和应用主题解析复用同一套 Go 计算。逐方法 `MSIME_CORE_ROUTE` 回退保持不变，iOS 继续 Rust。

## Alternatives considered

继续让 Android 走 Rust 可以避免路由表和移动端验证改动，但会保留一组已经具备跨平台 Go 实现的业务分叉。为 Android 另写主题表会重复共享数据并增加漂移风险，因此没有采用。

## Consequences

Android 主题目录、应用主题目录和应用主题解析由 Go core 回答，主题结果仍按 Android 的平台过滤规则生成。桌面路由的现有范围和 iOS 的 Rust 回退保持不变。

验证覆盖 Go race、Android 目标 vet、Android arm64 交叉编译、路由生成、`git diff --check`、笔记校验和 Pixel 3 XL 真机（serial `8AFY0K0SC`，API 31）的主题路由与逐方法 Rust 回退测试。
