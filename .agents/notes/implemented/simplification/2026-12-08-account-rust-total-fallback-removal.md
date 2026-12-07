# Agent Note: 删除账号入口的 Rust 总回退

Status: implemented

## Problem

账号请求在所有已知操作的 Go 分支之后仍保留一个 `accountRust` 总回退。该回退对当前账号操作集合没有可达请求，但让未来新增或组合错误的请求重新进入 Rust，掩盖了 Go 路由覆盖缺口。

## Decision

账号入口删除 `accountRust` 辅助函数。已注册但未被当前 Go 分支承接的请求返回 `account_unavailable`，未知操作仍返回 `account_invalid`。会话存储请求在缺少网络时也沿用 Go 的不可用错误，已有宿主存储协议不变。

## Alternatives considered

保留总回退可以让 Rust 继续处理未覆盖的组合，但会绕过 Go 的所有权边界，也无法从测试中证明账号操作已经由 Go 接管，因此不采用。

## Consequences

账号入口不再把请求交给 Rust 总处理器。全量已知操作的无网络回归矩阵确认不会触发 Rust，后续新增账号操作必须显式加入 Go 分支并定义错误边界。
