# Agent Note: 调试回显迁到 Go 路由

Status: implemented

## Problem

`debug.echo` 是 dispatcher 的纯 JSON 回显方法，原先仍由 Rust 回答，使 Go 路由在最简单的无状态调试入口上保留了不必要的 Rust 依赖。Rust 的方法只把请求解析为 `serde_json::Value`，再以 envelope 返回；非法 JSON 还必须继续得到 `dispatch_invalid_params` 和相同的解析错误详情。

## Decision

Go 复用 `core/base/serde.ParseValue` 解析 `debug.echo` 的原始 JSON，使用现有 `InvalidParams` 和 `OK` 构造 envelope，并保持 `FlagJobAllowed` 的方法描述。六个平台默认路由到 Go，`MSIME_CORE_ROUTE=debug.echo=rust` 保留回退。

## Alternatives considered

- **继续让调试方法全部由 Rust 处理。** 这样不会增加 Go 代码，但纯回显路径仍依赖 Rust，且无法验证 Go dispatcher 对任意 JSON envelope 的兼容性，因此没有采用。
- **直接使用 `encoding/json` 解码并重编码。** 标准库的数字和 serde JSON 值语义不完全相同，可能改变边界值和错误详情，因此复用已有 serde 兼容解码器。

## Consequences

- `debug.echo` 的生产默认调用不再进入 Rust，保留显式回退以便联调和故障恢复。
- `debug.progress`、`debug.host_call` 和 `debug.cancel_probe` 仍由 Rust 提供，完整调试 dispatcher 迁移尚未完成。
- 新增 Go 入口、路由回滚测试和合成 JSON 回归，未涉及界面、文件或真实输入。
