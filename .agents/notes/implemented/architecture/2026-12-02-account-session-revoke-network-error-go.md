# Agent Note: 账号设备撤销网络错误收敛到 Go

Status: implemented

## Problem

session store 模式的 `account.session_revoke` 已由 Go 负责读取会话、查询设备和撤销远端设备，但缺少 Network 时仍把请求交给 Rust。这个动作无法在无网络时完成，回退只隐藏了 Go 的依赖错误。

## Decision

请求参数有效后，session store 撤销路径在 Network 未注入时直接返回 `account_unavailable`。Network 可用时继续复用 Go 账号客户端和 session store，当前设备保护与远端撤销逻辑不变。

## Alternatives considered

- **无 Network 时继续回退 Rust。** 这会让同一 session store 请求由两个实现决定网络和会话错误，不能保持 Go 账号 owner 的一致性，因此没有采用。
- **无网络时删除本地会话。** 远端设备撤销尚未完成，清理本地状态会造成远端与本地不一致，因此没有采用。

## Consequences

session store 撤销的网络依赖错误由 Go 稳定返回，合法网络请求的查询、撤销和当前设备保护行为保持不变。
