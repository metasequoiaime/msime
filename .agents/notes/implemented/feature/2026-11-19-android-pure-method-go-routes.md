# Agent Note: Android 纯逻辑入口路由到 Go

Status: implemented

## Problem

`host_capabilities`、`parse_surface_route`、`translation_endpoint_issue`、`voice_endpoint_issue`、`voice_credential_issue`、`voice_punctuation`、`voice_normalize_numbers` 和 `read_aloud_text` 的 Go 处理器已经存在，Android 仍把这些无文件、无网络、无桌面系统依赖的调用交给 Rust。

## Decision

路由表把这 8 个方法的 Go 范围扩展到 Android。现有纯逻辑处理器和共享数据继续复用，Android 只增加路由范围与统一的真机入口测试。桌面范围保持原样，iOS、Windows 未覆盖的方法和逐方法 Rust 回退保持不变。

## Alternatives considered

继续让 Android 走 Rust 可以减少路由测试改动，但会保留相同业务的双实现入口。为 Android 单独复制一套校验逻辑会引入移动端漂移，因此没有采用。

## Consequences

Android core 对这些方法由 Go 直接回答，参数边界和响应仍由已有 svc/provider 实现负责。真机验证不需要启动应用或触碰用户数据，只运行当前分支交叉编译的测试二进制。

验证覆盖 Go race、Android 目标 vet、Android arm64 交叉编译、路由生成、`git diff --check`、笔记校验、真机 Pixel 3 XL（serial `8AFY0K0SC`，API 31）的纯逻辑边界测试、统一 Go 路由测试和逐方法 Rust 回退测试。
