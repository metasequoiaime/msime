# Agent Note: AI 皮肤任务目录参数错误收敛到 Go

Status: implemented

## Problem

`ai_skin_job` 的目录会话请求在目录缺失、相对路径或超出长度时仍会回退 Rust。该请求不满足 Go 目录会话契约，回退会让明确的参数错误交给另一个 owner。

## Decision

没有 `session_store` 的请求必须提供绝对目录，目录缺失、相对路径或长度超限统一返回 `ai_skin_invalid`。合法目录会话和 `session_store` 路径保持现有 Go 实现，显式的网络与账号错误继续按原账号错误码返回。

## Alternatives considered

- **保留 Rust 处理非法目录。** 这会让路径信任边界依赖 Rust，并允许同一错误在不同宿主返回不同结果，因此没有采用。
- **把非法目录当作缺少账号网络。** 目录参数本身无效，返回网络错误会掩盖调用方错误，因此没有采用。

## Consequences

AI 皮肤任务的目录参数校验完全由 Go 负责，非法请求不再启动 Rust。合法目录和 session store 行为不变。
