# Agent Note: 九键双拼布局查询迁到 Go

Status: implemented

## Problem

`nine_key_shuangpin_layout` 只读取请求中的方案和自定义表，返回内置表、首个校验问题和数字键面，却仍通过 Rust host-api 返回。该入口被设置应用的九键双拼编辑器直接使用，路由迁移需要保持方案顺序、数字表、错误投影和键面顺序一致。

## Decision

Go 在 `core/ninekey` 内嵌三套已发布的九键双拼表，复刻 Rust 的单位集合、数字键校验、缺失项顺序、自定义表回退到米旮旯 3 的规则和键面投影。`nine_key_shuangpin_layout` 在六个平台默认由 Go 处理，`MSIME_CORE_ROUTE=nine_key_shuangpin_layout=rust` 逐方法回退继续有效。

## Alternatives considered

让 Go 处理器继续通过 Engine C API 请求布局可以减少常量复制，但会让一个无状态宿主查询继续依赖 Rust 运行库，并把设置编辑器的表校验边界隐藏在引擎调用中。直接迁移宿主查询所需的固定表和校验逻辑可以保持 Go 路由自包含，且不触碰输入会话、词库和 Engine 状态。

## Consequences

设置编辑器在桌面和 Android 上不再为该查询跨 Rust host-api。Rust 输入引擎仍然保留九键双拼运行时表和会话解码，Go 资源中的三套固定表后续更新时必须与 `crates/engine/src/nine_key_shuangpin.rs` 同步。自定义表校验只负责宿主布局所需的单位与数字键规则，不扩展到运行时会话。

## Verification

- `go test ./core/ninekey ./core/svc ./core/router`
- `go test -race ./core/svc ./core/router`
- `go vet ./core/ninekey/... ./core/svc/... ./core/router/...`
- Windows/Android `core/svc` 交叉测试编译
- `go generate ./core/router`
- `pnpm run verify-notes`
- `git diff --check`


## 移动端路由扩展

本切片把相关入口扩展到 iOS 与 HarmonyOS，继续复用 Go 的共享双拼表、自定义表校验与键面投影，并保留显式 Rust 回退。
