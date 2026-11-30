# Agent Note: 删除会话存储注销的产品 ABI

Status: implemented

## Problem

`msime_client_session_store_unregister` 只在 Android 设备冒烟和 Apple 测试函数表里使用。Android 产品注册会话存储后一直使用到进程结束，Apple 后端只注册共享存储，没有生产注销调用方。这个入口继续留在 Host API、JNI 和 Apple 函数表里，扩大了没有产品需求的 Rust ABI。

## Decision

删除 `msime_client_session_store_unregister` 的 C 导出、头文件声明、Android JNI 包装、Java 私有 native 声明和 Apple `msime_rust_client` 函数表槽位。函数表版本从 2 升到 3，保留 Rust 内部 `unregister_store` 给 `host-api` 单元测试释放测试存储。Android 设备冒烟保留注册、读写和错误路径验证，移除只验证该测试专用注销入口的断言。重新生成 Host API 导出清单和 Android 导出校验列表。

## Alternatives considered

- **保留导出，只把调用方迁到 Go**：没有生产调用方，迁移会保留一条只服务测试工具的 C ABI，因此不采用。
- **在 dispatcher 中新增同名注销方法**：会把测试专用生命周期操作重新暴露为公共协议，不能减少产品边界，因此不采用。

## Consequences

会话存储注册和释放回调仍由 Rust 管理，正在使用的 store 会在进程结束或内部测试清理时释放。生产 Apple 和 Android 宿主不再提供主动注销接口，函数表版本 3 明确要求新的布局。
