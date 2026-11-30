# Agent Note: 本地翻译入口接入 Go 路由

Status: implemented

## Problem

`local_translation_catalog` 和 `local_translation_settings` 已经进入 Go 核心，但实际翻译、批量翻译、候选查询和取消仍由 Rust dispatcher 直接处理。桌面设置应用因此无法让 Go 路由统一管理本地翻译入口，后续替换推理运行库时也没有稳定的 Go 边界。

## Decision

Go 在 macOS、Linux 和 Windows 默认接管 `local_translation`、`local_translation_batch`、`local_translation_query` 和 `local_translation_cancel` 的 wire 路由。Go 保留 Rust dispatcher 的任务形状、请求编号填充、参数上限和 `local_translation_cancel` 取消目标描述。入口只接受不为空且不超过 16 KiB 的参数，缺少 Rust fallback 时返回 `host_unavailable`。

本片把推理业务明确留在 Rust fallback。Go 不在没有本地翻译运行库和模型加载边界的情况下复制推理线程、模型生命周期或任务取消协议。后续迁移推理时，必须复用这四个入口的 Go handler 和路由，不再新增第二套 wire 入口。

## Alternatives considered

- **直接在 Go 中复刻本地模型 worker。** 这样可以一次移除 Rust 路由，但会把模型运行库初始化、资源包信任校验、共享 worker、超时和取消状态同时搬入本片，超出已有 Go Engine 边界，无法在当前切片中完成等价验证。
- **继续让四个入口全部走 Rust。** 这样保持实现不变，但 Go 核心的本地翻译调用仍绕过统一路由，后续推理迁移没有可复用的请求边界，因此没有采用。

## Consequences

Go 路由现在覆盖桌面本地翻译的全部 wire 入口，仍可通过 `MSIME_CORE_ROUTE=local_translation=rust` 等逐方法回退。实际推理结果和 Rust worker 的模型资源行为保持不变。该片不宣称本地翻译推理已经完成 Go 迁移，下一步需要把 `crates/local-translation` 的 worker 和受信模型解析接入 Go Engine，再删除当前 fallback。

定向测试覆盖四个入口的 Go 注册、任务结果、参数上限和缺少 Rust fallback 的错误映射，并更新路由生成表和路由分类回归。
