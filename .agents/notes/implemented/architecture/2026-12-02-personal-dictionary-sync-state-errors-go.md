# Agent Note: 个人词典同步状态读取错误收敛到 Go

Status: implemented

## Problem

`personal_dictionary_sync` 的空队列刷新路径已经由 Go 负责，但个人词典状态文件读取失败或 Engine 刷新失败时仍会落到 Rust。这样本地状态错误的返回码取决于旧实现，且可能绕过 Go 的个人词典目录边界。

## Decision

合法的 Go 同步请求在读取状态、刷新 Engine 或建立空队列状态失败时直接返回 `dictionary access unavailable`。只有请求不满足 Go 路径的宿主条件或动作仍未迁移时才保留 Rust 回退。成功的空队列刷新和待处理队列同步语义不变。

## Alternatives considered

- **状态读取失败时继续回退 Rust。** 两套实现可能分别修复或覆盖同一状态文件，错误码和队列状态会分叉，因此没有采用。
- **把刷新失败当作空队列继续返回成功。** 这样会掩盖 Engine 读取失败并丢失用户词条状态，不能作为同步成功，因此没有采用。

## Consequences

Go 现在拥有个人词典同步本地状态读取和刷新失败的错误边界，异常不会隐式启动 Rust。远端复杂同步、未迁移动作和不满足 Go 宿主条件的请求继续保留原有回退。
