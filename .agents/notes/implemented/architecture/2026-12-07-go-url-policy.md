# Agent Note: Go 接管网址模式无状态规则

Status: implemented

## Problem

网址模式的触发键、可接受字符和邮箱、协议、顶级域名补全仍只在 Rust `crates/engine/src/local/url.rs` 中实现。Go core 没有可复用的规则边界，宿主只能继续调用 Rust 会话才能取得这些决定。

## Decision

新增 `core/input/url`，按 Rust 网址模式的固定表和边界实现 `EntryKeys`、`Opens`、`WubiContinues`、`Accepts`、`SchemeCompletions`、`EmailCompletions` 和 `TLDCompletions`。Go core 通过 `input_url_*` wire 方法公开这些无状态决定，输入键范围在 wire 边界限制为单字节。邮箱后缀和协议顺序保持 Rust 表顺序，补全函数不访问文件、词库或网络。`urlSession` 在网址预编辑达到 512 字节时接管仍被网址接受的 ASCII 键，直接返回已处理结果，拒绝的结束键和未达到上限的输入继续交给底层状态机。

输入会话的完整网址状态机仍保留在 Rust。这个切片先迁移可独立验证的规则边界，后续网址会话 owner 可以复用相同的 Go 表和校验，不在宿主重复实现。

## Alternatives considered

直接在 Go wrapper 中重写网址状态机可以一次移除更多 Rust 按键调用，但还需要同步候选行、代次、光标、提交来源和宿主结束标点，当前 wire 还没有这些状态的独立 owner，因此不在本切片采用。

继续让 Go core 通过 Rust 请求这些无状态结果可以少加 wire 方法，但会把已迁移的 Go core 继续绑定到 Rust 规则，后续无法单独替换网址会话，因此不采用。

## Consequences

Go core 已拥有可被桌面宿主调用的完整网址无状态规则，并在长度上限守卫上成为输入 owner。Rust 仍是网址触发、候选、光标编辑和提交的状态 owner。Go 单测覆盖 Rust 网址规则的边界表、wire 请求响应和长度守卫。未运行真实动态库、Linux 编辑器或设备验收。
