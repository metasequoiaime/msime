# Agent Note: Linux AI 联想请求按模型族选择输出上限字段

Status: implemented

## Problem

#12137 报告 Linux 设置测试使用 `gpt-6-luna` 可以通过，但输入时 AI 联想返回 HTTP 400。Linux provider 的配置测试已经按模型族把 `max_tokens` 改成 `max_completion_tokens` 并附 `reasoning_effort`，实际 `ai` 请求仍固定发送 `max_tokens`，因此同一份配置在两个入口使用不同的请求契约。

## Decision

Linux 在线 provider 的 AI 联想请求复用 `probe_chat_body(model, max_tokens=512)` 生成输出预算和推理参数，再覆盖联想专用的温度、JSON 响应格式和消息。GPT-6 Luna、GPT-6 Sol 及其他已登记的强制推理模型因此使用服务要求的字段，普通模型继续使用 `max_tokens`。DeepSeek 和方舟豆包的既有思考开关照旧追加。

这只改变实际 AI 联想请求，释义请求仍保持原有参数。配置测试和真实联想共用模型族规则，避免再次出现测试通过而实际请求被拒绝的分叉。

## Alternatives considered

- **所有模型统一发送 `max_completion_tokens`**：OpenAI 兼容服务中仍有只接受 `max_tokens` 的模型，统一改会破坏现有配置。
- **只改 `max_tokens` 的数值**：GPT-6 服务拒绝的是字段契约，不是预算大小，继续发送该字段不能修复 HTTP 400。
- **保持实际请求不变，要求报告者提供完整错误正文**：请求构造已经与配置测试明确不一致，且 GPT-6 的字段规则已有共享实现和回归测试，继续等待会让已知错误持续存在。

## Consequences

- GPT-6 等模型的 Linux AI 联想请求与配置测试使用相同的 `max_completion_tokens` 和 `reasoning_effort` 规则。
- 普通模型的请求字段和预算保持原样。
- 本地测试使用合成 provider 响应，未使用真实凭据，也未在 Linux 桌面或真实模型端点上验收。合并后需要报告者在 Linux 上用原配置复测。
- 本笔记收窄并落实了 [Linux 配置测试按模型族改写请求体](2026-11-24-linux-provider-gpt6-probe.md) 中原先「实际联想请求另行处理」的后续范围。

## Verification

- `python3 -m unittest platforms.linux.tests.provider.ai_service_contract.AiServiceContract.test_candidate_request_uses_model_specific_completion_budget` 通过。
- `python3 -m py_compile platforms/linux/scripts/msime-linux-online-provider platforms/linux/scripts/msime_provider_runtime.py` 通过。
- 依赖宿主库的既有 Linux provider 测试在 macOS 工作区无法完整运行，未将该环境限制归因于本次改动。
