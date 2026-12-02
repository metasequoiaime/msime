# Agent Note: 词库同步本地运行依赖错误收敛到 Go

Status: implemented

## Problem

网络运行已经在 Go 中拒绝缺少 Engine 和 Network，但本地改词触发仍会在 Engine 未注入、状态空间不匹配或状态读取失败时返回未处理，随后进入 Rust。桌面 Go 宿主因此无法独立判定本地同步错误。

## Decision

有效同步配置下，本地改词路径先检查个人词库 Engine。依赖缺失返回 `dictionary_sync_unavailable`，状态目录或状态空间无法读取和匹配返回 `dictionary_sync_storage`。缺失状态仍尝试使用已批准身份创建初始状态，保持上一切片的恢复路径。

## Alternatives considered

- **保留本地改词的 Rust 回退。** 这会让同一状态文件在 Network 运行和本地运行之间使用不同的错误 owner，因此没有采用。
- **没有 Engine 时只记录待同步状态。** Go 没有个人词库的权威快照，伪造 capture 会丢失本地词条变化，因此直接报告不可用。

## Consequences

有效配置的本地改词依赖错误在 Go 中稳定返回，不再隐式启动 Rust。缺少 Engine 的宿主需要稍后重试，拥有 Engine 时继续沿用现有 capture、apply 和状态写回流程。
