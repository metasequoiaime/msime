# Agent Note: 腾讯翻译响应解析迁到 Go

Status: implemented

## Problem

`parse_tencent_translation_response` 仍由 `crates/host-api/src/tencent_translation.rs` 处理。它是无网络、无持久化的纯响应解析逻辑，适合直接迁到 Go core，减少设置宿主对 Rust 业务 dispatcher 的依赖。

## Decision

在 `core/providers/translation` 实现响应解析，在 `core/svc/translation.go` 注册同名 wire 方法。Go 保留 Rust 的正文 1 MiB 上限、批次数量 1 到 10、`Response.Error` 拒绝、`TargetTextList` 数量和字符串类型校验，以及空白折叠、控制字符和 4096 字节 gloss 限制。格式不匹配的响应返回成功 envelope 中的 `null`，边界错误返回 `invalid Tencent response buffer`。

`core/router/routes.json` 将该方法在 macOS、Linux 和 Windows 路由到 Go，环境变量仍可逐方法回退到 Rust。Engine 和宿主初始化不参与该方法。

## Alternatives considered

- **继续通过 Rust transport 调用**：无需迁移代码，但无法减少 Rust 业务所有权，保留现有依赖。
- **在 svc 中直接解析 JSON**：改动较少，但会把可复用的翻译业务规则放在 wire 注册层，后续其他调用方无法复用。

## Verification

- `core/providers/translation` 测试覆盖正常响应、空槽位、错误响应、 malformed JSON 和边界。
- `core/svc` 测试覆盖 wire envelope 和边界错误。
- `core/router` 测试覆盖桌面 Go 路由和逐方法 Rust 回退。
- 使用本机 Go 1.27.3 运行上述测试。Go 1.27.4 当前本机安装被环境中的失效 `GOROOT` 阻断，未声称已用 1.27.4 验证。
- `go generate` 已更新 `core/router/routes_gen.go`，并通过 `git diff --check`。

## Consequences

桌面设置进程调用该方法时业务解析由 Go 完成，Rust 仍保留为显式回退路径。当前记录语料没有该方法的响应步骤，因此未把它加入既有 Rust 差分语料回放，新增行为由定向 Go 测试和路由回退测试覆盖。

## Existing notes audit

检索 `parse_tencent_translation_response`、腾讯翻译响应、`format_translation_gloss` 和翻译 provider 相关笔记，没有发现需要更新的已实现决定或冲突提案。
