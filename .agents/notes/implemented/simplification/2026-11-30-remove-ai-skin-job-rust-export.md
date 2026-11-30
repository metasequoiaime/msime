# Agent Note: 删除 AI skin job 的 Rust 导出

Status: implemented

## Problem

`ai_skin_job` 已由 Go dispatcher 统一接管。Rust 的 `msime_client_ai_skin_job` 仍被 Android 设备冒烟、iOS 测试函数表和 Rust 内部测试辅助调用，但没有产品宿主调用方，C/JNI/Swift 桥接继续扩大 Rust 的 ABI 和维护面。

此前的 [Android 账号重复代码清理](../../../../implemented/simplification/2026-10-19-android-duplicate-account-code-removed.md) 明确把 `aiSkinJobRaw` 留作负责人决定，本次用户要求继续清理已完成这个决定。

## Decision

保留 `ai_skin_job` 的 Rust 内部实现和 dispatcher 行为，删除 `msime_client_ai_skin_job` 的 `#[no_mangle]` 导出、C 头文件声明、Android JNI/Java 包装、设备冒烟条目、Swift 函数表字段和 iOS 替身。函数表版本升到 2，使旧布局的表不会被新宿主误收。同步清理已不再对应 C 导出的分类记录并重新生成 Host API 导出清单。

真实 AI 皮肤生成、取消和任务操作继续由 Go 路由使用同一套 client-services 业务逻辑，保留 `ai_skin_job` 的 wire shape、会话存储和错误码。

## Alternatives considered

- **保留 Android 冒烟入口**：可以继续覆盖一个已没有产品调用方的请求不合法响应，但会继续公开 JNI 和 Rust C ABI，且 Go dispatcher 已覆盖同一边界，因此不采用。
- **删除整个 AI 皮肤任务实现**：可以进一步减少 Rust 代码，但会破坏 Go 路由通过 dispatcher 使用的任务操作，因此不采用。

## Consequences

Host API 的导出清单少一个 Rust C 导出，Android 和 Apple 宿主不再声明或链接该入口。函数表版本变化会拒绝旧布局的动态表，重新编译的宿主使用新布局。AI 皮肤任务仍可通过 Go dispatcher 处理，client-services 的任务网络逻辑和测试继续保留。导出清单检查不再报告已移除入口的过期分类记录。
