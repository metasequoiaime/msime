# Agent Note: 本地翻译输入校验不再回退 Rust

Status: implemented

## Problem

本地翻译的真实 PLaMo 推理和模型 worker 仍由 Rust 拥有，但 Go wire 路由此前把所有请求直接转给 Rust。畸形 JSON、相对状态目录、非法 request id、未支持目标语言、提示词控制标记、批量数量越界和非 local 查询因此绕过 Go 已知的输入边界。

## Decision

Go 在 `local_translation`、`local_translation_batch` 和 `local_translation_query` 进入 Rust 前复用协议约束完成 JSON、路径、request id、文本、目标语言、超时、批量数量和 provider 校验。`local_translation_cancel` 先解码并校验非空 request id。无效请求由 Go 返回 `local_translation_invalid_input`，合法请求继续进入现有 Rust 推理边界。

## Alternatives considered

- **继续把所有输入交给 Rust。** 可以保持现状，但会让 Go 路由无法稳定拒绝明显无效请求。
- **在 Go 中实现推理 worker。** 会把模型解析、llama.cpp 生命周期和取消语义混入本片，超出当前边界，因此不采用。
- **只检查请求字节大小。** 无法覆盖路径、语言、文本协议标记和批量结构约束，因此校验完整协议字段。

## Consequences

无效本地翻译请求不会跨语言调用，合法请求的推理结果、模型加载和 Rust fallback 语义保持不变。真实推理运行时仍需后续迁移到 Go Engine。

## Verification

服务测试覆盖合法请求继续到 Rust、过大请求、非法路径、协议标记、未支持语言、空批量和非 local provider，确认无效请求均由 Go 返回 `local_translation_invalid_input`。
