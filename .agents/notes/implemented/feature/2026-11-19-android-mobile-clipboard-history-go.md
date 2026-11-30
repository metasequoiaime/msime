# Agent Note: Android 移动剪贴板历史入口迁到 Go

Status: implemented

## Problem

Android 键盘和设置页通过 `mobile_clipboard_history` 访问共享的结构化剪贴板历史，但这个总入口仍由 Rust dispatcher 处理。Go 已经提供与 Rust 共用的历史存储、旧 JSON 读取、锁、分类、批量撤销和原地替换实现，Android 仍缺少把这些动作接入 Go core 的服务层。

## Decision

在 `core/svc` 中按 Rust FFI 的请求和响应契约实现 `mobile_clipboard_history`，包括目录校验、可选的独立偏好目录、容量读取、加载、捕获、置顶、删除、批量删除与恢复、分类、导出、替换、清空和按实时偏好清理。Android 路由表只把这个方法切到 Go，iOS 和其它平台继续走 Rust，`MSIME_CORE_ROUTE=mobile_clipboard_history=rust` 保留逐方法回退。

## Alternatives considered

继续让 Android 通过 Rust 可以避免新增路由测试，但会让 Android 的剪贴板业务继续绕过已经迁移的 Go 存储。把动作解析或文件写入复制到 Java 会形成第二份历史格式和锁实现，因此没有采用。

## Consequences

Go handler 读取同一份 `MSIME/clipboard_history.json`，并复用共享历史包的权限、锁和原子写入规则，Java/JNI 请求格式不变。偏好读取失败时容量沿用 Rust 的默认 50 条，`clear_if_disabled` 仍在偏好锁内确认关闭后才清空。新增的 Android 路由测试覆盖默认 Go 响应和逐方法 Rust 回退，svc 测试覆盖所有动作族与独立容量目录。

## Verification

Go svc 和 router 单测通过，Android 路由测试已加入 `android` 构建。待 Android arm64 交叉编译、真机定向测试和完整 Router 套件在 Pixel 3 XL 上运行后，补充设备证据。
