# Agent Note: 删除 community skin install 的 Rust 导出

Status: implemented

## Problem

`community_skin_install` 已由 Go dispatcher 接管。Rust 的 `msime_client_community_skin_install` 没有产品调用方，只剩 Android 未使用的 JNI/Java 包装和 Host API 内部测试调用，继续保留会让同一项能力同时占用公开 C ABI 和 Go dispatcher。

此前的 [Android 账号重复代码清理](../../../../implemented/simplification/2026-10-19-android-duplicate-account-code-removed.md) 将这类未接入的 Android 包装留给负责人决定。本次继续清理已完成该决定。

## Decision

保留 Host API 内部的社区皮肤安装实现和 dispatcher 的 `community_skin_install` 行为，删除 `msime_client_community_skin_install` 的 `#[no_mangle]` 导出、C 头文件声明、Android Java/JNI 包装、Android 导出检查条目，并从 Host API inventory 分类和导出清单中移除该 C 导出。社区入口内部复用的 `install_downloaded_keyboard_skin` 不变。

同步更新持久化状态清单中关于 Android JNI 和旧 C 符号的静态说明，避免把已删除的桥接写成当前调用方。

## Alternatives considered

- **保留 Android JNI 包装供设备冒烟**：可以继续检查一个没有产品调用方的旧错误响应，但 Go dispatcher 已覆盖同一请求边界，保留它会继续扩大 Android 和 C ABI 维护面，因此不采用。
- **删除社区皮肤安装业务实现**：可以进一步减少 Rust 代码，但 dispatcher 仍需要把下载设计写入试用状态和本地皮肤库，因此不采用。

## Consequences

Android 和其他宿主不再声明或链接这个 C/JNI 入口，Host API inventory 的导出数量减少一个。Go dispatcher 继续处理社区皮肤安装，安装失败时撤销试用的回滚逻辑和错误码保持不变。内部 Rust 测试继续覆盖该共享实现。
