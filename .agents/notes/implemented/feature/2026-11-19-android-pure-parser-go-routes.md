# Agent Note: Android 纯解析入口路由到 Go

Status: implemented

## Problem

Android 的豆包认证头生成、翻译 gloss 格式化、AI 与翻译响应解析、语音模型字段校验仍由 Rust dispatcher 处理，但这些入口已有不访问网络、凭据文件或设备状态的 Go 实现。

## Decision

把八个纯解析入口的 Go 路由范围扩展到 Android。共享 Go provider 和偏好校验继续作为唯一规则来源，iOS 保留 Rust，逐方法 Rust 回退保持可用。

## Alternatives considered

继续让 Android 走 Rust 会让同一份响应和字段规则保留双实现入口。把解析逻辑复制到 Android Java 会让 JNI 宿主承担协议细节并增加漂移，因此没有采用。

## Consequences

Android core 直接完成本批纯计算，不产生网络、文件或设备副作用。实际传输、凭据存储和界面行为仍由现有宿主边界负责。

## Verification

Go router/svc race 测试、Android arm64 交叉编译与 vet、路由生成、笔记校验，以及 Pixel 3 XL 真机上的八方法默认 Go 响应和逐方法 Rust 回退测试覆盖本切片。
