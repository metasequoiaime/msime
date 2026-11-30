# Agent Note: Android 身份计算入口路由到 Go

Status: implemented

## Problem

Android JNI 的账号昵称展示名和客户端 User-Agent 仍由 Rust dispatcher 计算。两个入口只处理合成输入和平台字段，不读取账号文件或执行网络请求。

## Decision

把 `account_name` 和 `client_agent` 的 Go 路由范围扩展到 Android。继续使用共享 Go account 规则，iOS 保留 Rust，逐方法 Rust 回退保持可用。

## Alternatives considered

继续让 Android 走 Rust 会让共享身份规范化保留双实现。把展示名和 User-Agent 规则复制到 Java 会增加字符串和版本边界漂移，因此没有采用。

## Consequences

Android core 统一计算展示名和客户端标识，不接触登录会话、账号文件或网络。

## Verification

Go router/svc race 测试、Android arm64 交叉编译与 vet、路由生成、笔记校验，以及 Pixel 3 XL 真机上的两个方法默认 Go 响应和逐方法 Rust 回退测试覆盖本切片。
