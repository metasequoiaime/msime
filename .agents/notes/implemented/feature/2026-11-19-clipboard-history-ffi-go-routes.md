# Agent Note: 桌面剪贴板历史 ABI 入口迁到 Go

Status: implemented

## Problem

`capture_clipboard_history`、`load_clipboard_history`、`remove_clipboard_history` 和桌面设置页使用的 `desktop_clipboard_history` 仍由 Rust host-api 处理。Linux 常驻捕获、Windows Server、Linux Fcitx5 和桌面设置页会直接调用这些入口，虽然共享 Go 已经具备偏好锁、历史锁、旧字符串数组读取和原子写入能力。

## Decision

在 `core/svc` 中复刻四个 ABI 入口的参数上限、目录校验、实时偏好读取、历史容量和错误边界。Go 继续使用 `PreferencesStore` 与 `core/clipboard/history`，历史文件路径保持为 `<directory>/clipboard_history.json`。`desktop_clipboard_history` 在 `darwin` 和 `linux` 默认走 Go，Windows 的原生剪贴板 `sync` 仍由 Rust 处理，四个平台的三个基础 ABI 入口和逐方法 `MSIME_CORE_ROUTE` 回退保持不变。

## Alternatives considered

继续让宿主通过 Rust dispatcher 可以避免改路由，但 Linux 和 Windows 的剪贴板捕获与读取仍会绕过 Go 存储。把桌面历史改接移动端的 `MSIME` 子目录会改变已有宿主的落盘路径，因此没有采用。

## Consequences

Linux、Windows 和 Android 宿主继续使用原有方法名、请求形状和历史文件，Java/JNI 与 C++ 调用方不需要改动。Go handler 不读取系统剪贴板，只处理宿主交来的文本，系统剪贴板隐私过滤仍由各宿主负责。桌面设置入口在 macOS 和 Linux 复用 Go 历史存储，Windows 保留 Rust 的系统剪贴板同步路径，iOS 保留 Rust 路由，因为当前列出的调用方不包含 iOS 入口。

## Verification

svc 单测覆盖基础 ABI 的启用前捕获、旧字符串数组读取、删除、关闭偏好、未知字段和参数边界，以及桌面入口的列表、置顶、删除、清空、禁用和同步边界。主机 svc/router、race、Android arm64 vet 与交叉编译通过，Pixel 3 XL 真机 serial `8AFY0K0SC`（API 31）通过已有剪贴板定向 svc/Router 测试和完整 Router 套件。`core/prefs/crosslang` 的 Rust bridge 剪贴板竞态测试通过。桌面入口本轮未在 Windows 真机上验证系统剪贴板读取。
