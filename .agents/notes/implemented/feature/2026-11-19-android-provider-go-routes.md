# Agent Note: Android provider 入口路由到 Go

Status: implemented

## Problem

Android 的 AI 接口地址校验、AI 服务商切换、语音服务商切换和语音 WebSocket 地址描述仍由 Rust dispatcher 处理，但四个入口已有不访问网络的 Go 实现。

## Decision

把四个入口的 Go 路由范围扩展到 Android。AI 和语音 provider 的字段补丁继续使用共享 Go provider 规则，地址校验和 WebSocket 描述继续使用 Go credentials 规则，iOS 保留 Rust，逐方法 Rust 回退保持可用。

## Alternatives considered

继续让 Android 走 Rust 会让 Android 设置和桌面设置使用两套 provider 规则。把校验和字段补丁复制进 Android Java 会让 JNI 宿主承担业务规则并增加漂移，因此没有采用。

## Consequences

Android core 直接处理 provider 字段和端点描述，不执行网络请求、不读取凭据或设备状态。真正的传输和凭据存储仍由宿主边界负责。

## Verification

Go router/svc race 测试、Android arm64 交叉编译与 vet、路由生成、笔记校验，以及 Pixel 3 XL 真机上的四方法默认 Go 响应和逐方法 Rust 回退测试覆盖本切片。
