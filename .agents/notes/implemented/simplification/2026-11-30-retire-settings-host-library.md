# Agent Note: 退役旧桌面设置动态库

Status: implemented

## Problem

[桌面设置接入单一宿主库](../architecture/2026-11-18-settings-host-api-engine-injection.md)后，macOS、Linux 和 Windows 的设置包都加载 `msime_host_api`。旧动态库和加载回退仍随源码维护，且旧库缺少一些已迁到 Go 的方法需要的 Engine 注入。

## Decision

桌面 NSGo 只加载同一版本的 `msime_host_api`。删除 `settings-host` 的四个 C 导出、`cdylib` 构建目标及 Go 加载回退。`MSIME_HOST_LIBRARY` 继续支持指向同源的 host-api 构建。Rust bridge 仍静态链接 `settings-host`，为未替换的对照测试提供原实现。双导出检查验证产品宿主动态库和静态库的 Engine 导出，并校验 P1 的客户端导出和后来加入的快照发布入口。

## Alternatives considered

- 保留显式加载旧动态库的能力。它便于复查旧构建，但部分 Go 路由已经需要同进程的 Engine；测试通过 Rust bridge 可以继续对照。
- 同时删除 `settings-host` crate。当前 bridge 对照测试还有直接调用，需先将这些测试换成已有或新冻结的回放数据。

## Consequences

旧库路径会在加载时报告缺少 `msime_client_abi_version`。桌面包继续使用原有宿主库，Rust bridge 的初始化、注册和测试入口继续由 `rlib` 提供。
