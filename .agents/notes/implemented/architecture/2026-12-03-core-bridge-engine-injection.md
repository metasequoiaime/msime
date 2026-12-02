# Agent Note: 桥接进程注入 Go Engine owner

Status: implemented

## Problem

`cmd/msime-core-bridge` 已打开进程唯一的 Go Engine，但只把词库查询、修改和维护租约注入 `svc.Deps`。桥接进程里的云剪贴板 E2E 和脚本插件因此看不到 `E2ECodec`、`ScriptModuleValidator`，正常请求会回退 Rust。

## Decision

Engine 打开成功时，同时把同一个 `engine.Engine` 注入为 `account.E2ECodec` 和 `svc.ScriptModuleValidator`。桥接路由复用这些字段，保持设置宿主和核心桥接使用同一 Engine 实例。未设置 `MSIME_ENGINE_LIB` 时仍不猜测库路径，原有缺省行为不变。

## Alternatives considered

继续只注入词库接口会保留两个已迁移能力的 Rust 回退。为每个能力新建桥接包装会复制 Engine 所有权和生命周期，因此直接复用 Engine 实现的窄接口。

## Consequences

桥接进程加载 Engine 后，云剪贴板 E2E 和脚本模块校验可由 Go 路由直接调用，不再因接线缺失落入 Rust。Engine 未配置时仍按原有启动边界处理。

## Verification

运行桥接包定向测试、`go vet ./cmd/msime-core-bridge`、`pnpm run verify-notes` 和 `git diff --check`。未启动完整 Rust/native 构建。
