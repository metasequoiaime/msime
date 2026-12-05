# Agent Note: Linux AI 联想按 GPT-6 模型族改写实际请求

Status: implemented

## Problem

Linux 0.18.1 的 AI 联想配置测试已经按 GPT-6 模型族发送 `max_completion_tokens` 和 `reasoning_effort`，但实际 AI 候选请求仍固定发送 `max_tokens`。`gpt-6-luna` 的配置测试因此通过，输入时的候选请求却返回 HTTP 400。语音润色使用另一套请求体，本次报告确认该路径正常。

既有笔记[记录了配置测试的 GPT-6 适配](2026-11-24-linux-provider-gpt6-probe.md)，并明确留下实际候选请求未适配的边界。本次修改收窄这个已被新报告证实的缺口。

## Decision

共享 Unix provider runtime 提供 `chat_completion_parameters`，按与 `client-providers::credential::probe` 相同的模型族规则返回输出参数。实际 AI 候选请求复用这份规则，`gpt-6-luna`、`gpt-6-sol` 使用 `max_completion_tokens: 512` 与 `reasoning_effort: "none"`，`gpt-6-astra`、`gpt-6.1-sol` 和 `glm-5.3` 使用同一输出字段与 `low`，其他模型继续使用 `max_tokens: 512`。配置测试也改由同一辅助函数构造，保持原有小探测预算语义。

候选请求原有的 JSON response format、提示词、超时、凭据绑定和结果解析保持不变。只抽取模型族参数，避免把所有 OpenAI 兼容服务都强制改成新字段。

## Alternatives considered

- **所有模型统一发送 `max_completion_tokens`**：部分 OpenAI 兼容网关只接受 `max_tokens`，会扩大回归范围，因此不采用。
- **只修配置测试**：会继续让实际输入请求对 GPT-6 返回 400，无法解决 issue 的用户场景，因此不采用。
- **只删除 `response_format`**：可能绕过某些网关的字段校验，但会丢失 JSON 模式的服务端约束，且不能修复 `max_tokens` 字段不兼容，因此不采用。

## Consequences

GPT-6 家族的 Linux AI 联想请求与配置测试共享模型参数规则，实际候选可以进入统一的响应解析链路。普通模型和服务商的请求字段保持原样。真实 OpenAI 账号和设备上的端到端响应仍需报告者在 Linux 0.18.1+ 构建中复验。
