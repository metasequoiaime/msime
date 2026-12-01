# Agent Note: AI 皮肤完整生成迁到 Go

Status: implemented

## Problem

`ai_skin_generate` 的目录模式仍在 Rust 中完成模型目录查询、对话请求、三路插画任务、轮询、取消和清理。`ai_skin_plan` 与插画任务操作已经进入 Go，生成主流程继续留在 Rust 会让账号令牌、任务生命周期和进度事件分成两套实现。

## Decision

`ai_skin_generate` 和 `ai_skin_cancel` 由 Go svc 处理。Go 复用 account 的共享令牌刷新、`providers/skin` 的系统提示词与方案解析，并行创建三张插画任务，按开始顺序返回结果，在每个任务结束、失败或取消时删除上游任务。插画任务的进度通过 Go job 的 `{completed}` 事件发布，保持现有宿主契约。`session_store` 模式通过 Go 的 `HostSessionStorage` 读取、写入和锁定宿主存储，Rust 只提供 `session_store` wire 原语；匿名注册也复用 Go 的会话生命周期。

## Alternatives considered

只把生成路由切到 Go、再从 Go 调 Rust 会保留 Rust 的账号和任务生命周期，不能完成这条业务边界的迁移，因此不采用。先迁模型对话、保留 Rust 出图会让任务的账号代次和取消清理跨语言传递，仍会有两套生命周期，所以直接迁移目录模式的完整流程。

## Consequences

桌面和移动 Go 设置宿主不再通过 Rust dispatcher 执行 AI 皮肤生成，模型、插画任务、进度事件、取消和账号会话选择由 Go core 统一持有。带 `session_store` 的宿主安全存储仍由宿主实现，Go 通过统一的 Rust wire 原语访问。Rust 的 C ABI 生成导出暂时保留给直接调用原生 ABI 的旧宿主使用。

## Verification

`go test ./core/svc -run 'TestAiSkinGenerate'` 通过，覆盖目录请求校验、Go 取消登记，以及 `session_store` wire 存储上的完整生成流程。全量 `core/svc` 仍有既有测试桩与当前 providers/resource 断言不一致的失败，未由本切片引入。
