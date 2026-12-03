# Agent Note: 双拼键位提示入口迁到 Go

Status: implemented

## Problem

`shuangpin_key_hints` 和 `shuangpin_zero_initials` 仍由 Rust Engine host 入口提供。两个调用只读五套内置双拼表，不需要会话、文件或网络，Go handler 已覆盖桌面与 Android。

## Decision

Go 从 Rust `shuangpin/profile.rs` 的五套固定表生成静态映射，按相同的键顺序、`v` 到 `ü` 的显示转换、单位排序和未知方案空对象规则回答两个入口。`custom` 不提供键位提示，因为调用方只有方案名拿不到用户自定义表。macOS、Linux、Windows 和 Android 默认路由到 Go，iOS 保留 Rust，`MSIME_CORE_ROUTE` 仍可逐方法回退。

## Alternatives considered

把表留在 Rust 并让 Go 每次通过 Engine 调用可以避免重复静态数据，但需要扩展 engine-capi host-support ABI，增加绑定和运行时依赖。直接在各宿主复制提示表会重新引入跨平台漂移，已有决策要求提示和引擎使用同一份表，因此没有采用。

## Consequences

五套内置方案的键位提示和零声母编码由 Go 核心直接回答，Android 也能走同一实现。Rust 表发生变化时，Go 静态表需要同步生成，svc 测试固定关键键面和白名单结果。摘要的空分类也保留 `unknown: 0`，与 Rust 的序列化结果一致。当前切片没有完整 APK 或 iOS 真机验收。

## Verification

svc 测试覆盖小鹤提示、零声母、未知方案和长度边界。Router 测试覆盖默认 Go 路由和 Rust 回退。Go core 全量测试、race、vet、Linux Rust/Go 差分以及 Android Pixel 3 XL 真机上的 arm64 交叉编译测试通过。没有执行完整 APK 构建，磁盘空间不足以安全启动新的完整构建树。


## 移动端路由扩展

本切片把相关入口扩展到 iOS 与 HarmonyOS，继续复用 Go 的共享双拼表、自定义表校验与键面投影，并保留显式 Rust 回退。
