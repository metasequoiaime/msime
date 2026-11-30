# Agent Note: macOS 输入源只读查询切到 Go 路由

Status: implemented

## Problem

Go 已经实现 macOS `enabled_input_modes` 和 `shuangpin_keymap_legacy` 的输入源与 defaults 读取、排序、空值和不可用错误处理，但路由表仍把两个只读方法交给 Rust。

## Decision

在 macOS 上把两个方法路由到 Go。入口测试只发送未知字段，确认默认 Go 路由和逐方法 Rust fallback，不读取当前机器的输入源列表或用户 defaults。涉及打开系统设置或写入输入源的方法继续保留 Rust。

## Alternatives considered

继续保留 Rust 会让已有 Go 读取适配器闲置。用合法无参数调用会读取用户环境并产生机器差异，因此采用参数拒绝路径，平台读取行为继续由注入式 svc/platform 测试覆盖。

## Consequences

macOS 设置进程的两个只读输入源查询由 Go 负责，异常时可以逐方法回退 Rust。系统设置打开和其它输入源写入边界不变。

## Verification

运行远端 macOS 的 router、svc 和 platform Go vet/race，路由生成测试及 Linux/Windows 交叉 vet。真实输入源和 defaults 读取未在 Router 入口测试中执行。
