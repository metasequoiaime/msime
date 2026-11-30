# Agent Note: Android HTTP 描述入口路由到 Go

Status: implemented

## Problem

Android JNI 仍将 AI 和翻译 HTTP 描述入口交给 Rust，包括 AI 候选与翻译请求、腾讯、小牛、自定义和阿里云翻译。Go 已经拥有相同的请求校验和描述构造规则。

## Decision

把六个 HTTP 描述入口的 Go 路由范围扩展到 Android。Go 只构造并校验请求描述，不执行网络传输，iOS 保留 Rust，逐方法 Rust 回退保持可用。

## Alternatives considered

继续让 Android 走 Rust 会让请求体、鉴权字段和边界规则保留双实现。把请求构造复制进 Java 会把密钥和协议细节扩散到宿主，因此没有采用。

## Consequences

Android core 统一生成 AI 和翻译请求描述，网络执行仍由现有 JNI/宿主传输边界负责。测试使用禁用或目录请求，不发送网络请求。

## Verification

Go router/svc race 测试、Android arm64 交叉编译与 vet、路由生成、笔记校验，以及 Pixel 3 XL 真机上的六方法默认 Go 响应和逐方法 Rust 回退测试覆盖本切片。
