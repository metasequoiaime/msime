# Agent Note: Go 接管 Unicode 码位查询规则

Status: implemented

## Problem

`U` 本地模式的十六进制码位解析仍由 Rust `crates/engine/src/local/unicode.rs` 执行。Go core 没有这项固定规则，桌面宿主无法在不进入 Rust 的情况下完成输入校验和候选结果投影。

## Decision

新增 `core/input/unicodequery`，迁移可选 `+`、1 到 6 位十六进制、Unicode scalar value 校验、`U+%04X` 格式、字符文本、权重和 Generated 来源。`msime-core` 通过 `input_unicode_query` wire 方法公开单行结果，非法码位返回空数组。输入注册表中的会话在读取单行候选时由 Go 生成同一结果，仍使用底层会话的代次校验和非法请求回退。实现不读文件、不读词库、不执行网络操作。

Unicode 本地模式的初始入口、光标编辑和跨模式提交仍由现有引擎维护。已进入 `U` 模式后的十六进制增量按键、退格、取消、原始提交和单候选选择由[Unicode 模式增量按键 owner](2026-12-07-go-unicode-session-key-owner.md)继续收窄；本篇仍只记录无状态码位查询规则。

## Alternatives considered

直接重写整个 Unicode 本地模式可以移除更多 Rust 调用，但还需要同步入口字母、光标、候选代次和提交来源，因此不在本切片采用。

继续让 Go core 通过 Rust 查询码位可以少加 wire 方法，但会保留已能独立验证的 Go 算法边界，因此不采用。

让 Go 重新序列化完整候选快照会丢失底层会话的 session 标识和扩展字段，因此 `CandidatesJSON` 继续委托底层会话，只有 ABI 单行 `Candidate` 由 Go 接管。

## Consequences

Go core 已拥有可被桌面宿主调用的 Unicode 码位查询规则，输入会话的单行候选也从 Go owner 返回。Rust 仍负责初始本地模式识别和完整候选快照。Go 单测和 wire 测试覆盖合法 scalar、代理项、超范围、格式边界、代次过期和候选回退。未运行真实动态库、Linux 编辑器或设备验收。
