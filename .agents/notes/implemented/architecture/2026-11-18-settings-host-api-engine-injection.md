# Agent Note: 设置应用加载 host-api 并注入同一份 Engine

Status: implemented

## Problem

设置应用原先通过 `libmsime_settings_host` 调 Rust settings-host。该库不导出 `msime_engine_*`，所以 Go 的双拼业务只能在没有 Engine 时回退 Rust，Go 路由无法成为真正的业务 owner。

## Decision

桌面纯 Go transport 优先识别 `msime_client_abi_version`，绑定 `msime_client_call` 和 `msime_client_string_free`，并用同一路径通过 `core/engine.Open` 打开进程唯一 Engine。host-api transport 把 `svc.Init` 作为本地初始化，向 Go router 注入同一 Engine 的双拼表和自定义表校验能力。host-api 不带 settings-host 的 Rust post hooks，因此 Go hooks 保持自己的 scope。旧 `msime_settings_host_*` transport 继续作为过渡回退。

## Alternatives considered

继续把 `MSIME_HOST_LIBRARY` 只当 settings-host 会让 Go 双拼路由永久依赖 Rust。单独再加载一个 Engine 库会违反进程唯一 Engine 和双 Rust/SQLite 实例边界。让 host-api transport 继续沿用旧 settings-host 初始化符号会无法在最终库上工作，因此由 Go 复用 `svc.Init` 记录宿主参数。

## Consequences

设置应用和 Linux、macOS、Windows 的 NSGo 包装现在都指向 `libmsime_host_api`，双拼设置方法真正由 Go 处理，Rust fallback 仍提供未迁移方法，且两侧共享一个动态库中的 Engine。显式传入旧 settings-host 路径仍能启动并保留 Rust 双拼回退，供过渡测试使用。

## Verification

根模块 Engine、svc、router 测试和 vet 通过。settings-nsgo 的 hostenv、platform、Rust transport 测试和 vet 通过。远端 macOS 构建的真实 `libmsime_host_api.dylib` 通过 `TestHostLibrary`，其中 `settings.builtin_shuangpin_table` 走 Go transport 并取得 Engine 结果。包装脚本和 Linux CMake 已切换到 host-api，Windows 真机验收仍待补。

桌面动态库回退随后由[退役旧桌面设置动态库](../simplification/2026-11-30-retire-settings-host-library.md)撤销，Rust bridge 继续用于对照。
