# Agent Note: 翻译响应解析方法迁到 Go

Status: implemented

## Problem

`format_translation_gloss`、`parse_ai_translation_response`、`parse_custom_translation_response` 和 `parse_niutrans_translation_response` 仍由 host-api 的 Rust FFI 处理。它们只解析有界响应并规范化文本，业务所有权尚未进入 Go。

## Decision

在 `core/providers/translation` 复用统一的 gloss 规范化规则，并实现 Chat Completions、通用自定义服务和 NiuTrans 的响应解析。`core/svc/translation.go` 只负责 wire 参数、缓冲区上限和 envelope，保留 Rust 的 null 结果与错误文本。四个方法和已迁移的腾讯方法一起在 macOS、Linux、Windows 默认路由到 Go，逐方法环境变量回退继续有效。

AI 解析保留首个 choice、代码块包裹 JSON、`translation` 字段和 4096 个 Unicode 字符上限。通用解析保留 `error`、`code`、`data`、`translation`、`result`、`translations` 的优先级和空字段行为。NiuTrans 保留 `errorCode`、`errorMsg` 字段存在即失败的规则。

## Alternatives considered

- **只把路由切到 Go，继续让 handler 调 Rust**：可以减少路由表中的 Rust 状态，但业务所有权仍在 Rust，无法推进最终 Engine-only 目标。
- **每个 svc handler 各自解析 JSON**：实现直接，但会复制格式化和响应优先级规则，后续 provider 调用方无法共享同一契约。

## Verification

- `core/providers/translation` 测试覆盖 AI 代码块、错误 envelope、通用响应优先级、NiuTrans 错误字段、空回答、空白折叠和控制字符。
- `core/svc` 测试覆盖四个方法的 wire envelope，并保留腾讯方法测试。
- `core/router` 测试夹具已登记新方法，现有桌面路由和 Rust 回退测试通过。
- Go 1.27.3 下 `go test ./core/providers/translation ./core/svc ./core/router` 通过，后续补 race、vet 和 Windows 交叉编译。

## Consequences

桌面调用这些翻译响应方法时，业务解析由 Go 完成，Rust 仍可通过逐方法回退使用。网络请求构造、provider 凭据和流式服务仍属于后续迁移范围，本片不改变它们。

## Existing notes audit

检索 `parse_ai_translation_response`、`parse_custom_translation_response`、`parse_niutrans_translation_response`、`format_translation_gloss` 和翻译 provider 相关笔记，没有发现需要覆盖的旧决定或冲突提案。本片与已实现的腾讯响应解析笔记共享同一业务域，但保留独立提交和独立验证记录。
