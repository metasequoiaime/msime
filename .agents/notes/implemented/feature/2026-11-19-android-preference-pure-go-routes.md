# Agent Note: Android 偏好纯计算入口路由到 Go

Status: implemented

## Problem

Go svc 已实现 `default_preferences`、`text_trackpad_options`、`touch_quick_symbols`、`toggle_hotkey_chords` 和 `check_toggle_hotkey`，Android 仍由 Rust dispatcher 处理这些不读写偏好文件的计算入口。

## Decision

路由表把这 5 个方法的 Go 范围扩展到 Android。现有偏好类型、快捷键解析和触屏符号归一化继续复用，Android 只增加路由范围与统一的真机入口测试。桌面范围保持原样，iOS 和未覆盖平台继续 Rust，并保留逐方法环境变量回退。

## Alternatives considered

继续让 Android 走 Rust 可以减少测试改动，但会保留已经存在的 Go 纯计算实现分叉。为 Android 另写偏好计算代码会重复共享规则并增加漂移风险，因此没有采用。

## Consequences

Android core 对这 5 个方法由 Go 直接回答，参数校验和响应结构沿用现有 svc 逻辑。测试使用合成快捷键和符号，不访问用户偏好目录或真实输入法状态。

验证覆盖 Go race、Android 目标 vet、Android arm64 交叉编译、路由生成、`git diff --check`、笔记校验和 Pixel 3 XL 真机（serial `8AFY0K0SC`，API 31）的统一 Go 路由与逐方法 Rust 回退测试。
