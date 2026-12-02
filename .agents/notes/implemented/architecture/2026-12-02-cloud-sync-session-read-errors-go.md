# Agent Note: 云同步目录会话读取错误收敛到 Go

Status: implemented

## Problem

云同步目录会话的 `status`、`set_enabled` 和 `sign_out` 已由 Go 负责本地状态事务，但账号会话文件读取失败时仍回退 Rust。这个异常路径会绕过 Go 的会话存储错误映射。

## Decision

目录会话读取当前身份失败时，Go 直接返回 `account_storage` 或对应的账号错误码，不再调用 Rust。成功读取、未登录状态、旧目录接管和 session store 路径保持原有实现。

## Alternatives considered

- **继续让 Rust 读取损坏或不可信的会话文件。** 两套会话存储的信任和错误规则不同，继续回退会使本地状态 owner 不确定，因此没有采用。
- **把读取失败当作未登录。** 这样可能把损坏的登录状态误显示为退出登录，掩盖存储问题，因此没有采用。

## Consequences

云同步目录会话的本地读取错误由 Go 稳定返回，Rust 只保留复杂网络同步和明确未迁移操作。合法会话行为不变。
