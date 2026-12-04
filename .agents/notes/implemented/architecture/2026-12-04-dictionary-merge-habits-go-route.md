# Agent Note: 输入习惯合并由 Go 编排

Status: implemented

## Problem

`merge_pending_learning` 的输入习惯文件仍由 Rust Host API 认领、校验、重试和合并，导致学习状态与输入习惯不能共享 Go 的文件状态机。

## Decision

ABI 1.26 追加 `msime_engine_dictionary_learning_habits_merge`。Engine 只在维护窗口内消费 Go 交付的六类习惯记录并返回合并统计。Go 负责习惯文件认领、格式校验、失败次数、三次放弃和响应组合。没有对应 Engine 能力时保留旧 Rust 路径。

## Alternatives considered

- 继续调用 Rust 完整动作可以少加 ABI，但会保留输入习惯文件的业务编排。
- Go 直接打开习惯 SQLite 表会复制日志结构、上限和本机优先规则，也会绕过 Engine 维护租约，因此不采用。

## Consequences

待合并学习状态和输入习惯都具备 Go 侧文件认领与 Engine 原语边界。ABI 次版本增至 1.26。更新检查和同步网络动作仍待迁移。

## Verification

- Go 服务、Engine binding、daemon、bridge 和 NSGo 包测试通过。
- `cargo check -p msime-engine-capi` 通过。
- cbindgen 头文件已重新生成。
- 真实动态库、冻结 ABI 1.25 拒绝、设备验收和完整 quick 门禁未运行。
