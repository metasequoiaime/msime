# Agent Note: Android 纯策略入口路由到 Go

Status: implemented

## Problem

Android 的候选颜色更新、云候选地址计算、跨次上屏空格策略、自定义翻译候选计划和中日英循环仍由 Rust dispatcher 处理，但这些入口已有不访问网络、文件或设备的 Go 规则实现。

## Decision

把五个纯策略入口的 Go 路由范围扩展到 Android。继续复用共享 Go 偏好和 provider 规则，iOS 保留 Rust，逐方法 Rust 回退保持可用。

## Alternatives considered

继续让 Android 走 Rust 会让移动宿主和桌面宿主分开计算相同策略。把规则复制到 Android Java 会增加默认值和 Unicode 边界漂移，因此没有采用。

## Consequences

Android core 直接完成本批策略计算，不发起网络请求、不写入偏好或读取设备状态。候选请求和实际设置保存仍由既有宿主边界负责。

## Verification

Go router/svc race 测试、Android arm64 交叉编译与 vet、路由生成、笔记校验，以及 Pixel 3 XL 真机上的五方法默认 Go 响应和逐方法 Rust 回退测试覆盖本切片。
