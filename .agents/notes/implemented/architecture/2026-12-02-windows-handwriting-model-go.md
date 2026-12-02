# Agent Note: Windows 手写模型识别迁到 Go

Status: implemented

## Problem

Windows 原生 `windows_handwriting` 入口包含系统中文识别器状态、原生 Ink 识别和本地模型回退。Go 已有 `HandwritingEngine` 本地模型能力，但该入口仍全部由 Rust host-api 处理。

## Decision

Windows Go 路由接管带 `model` 且语言为 `zh-CN` 的 `recognize` 请求，复用现有手写笔画边界和 `HandwritingEngine.HandwritingLocal`。系统状态查询、未带模型的原生 Ink 识别、非中文语言和未注入 Engine 的请求继续回退 Rust，保留 Windows 原生能力。

## Alternatives considered

把系统识别器状态和 Ink 识别复制到 Go 会重复 Windows 原生 API 所有权，超出共享 Engine 边界。让所有请求直接走 Go 会在没有系统识别器或未注入 Engine 时改变错误和候选语义，因此按模型回退边界接入。

## Consequences

Windows 手写模型回退路径可复用 Go Engine 适配，原生系统识别器仍由 Rust/Windows host 保持。Go 路由只在 Windows 编译，其他平台不增加该方法。

## Verification

运行 Go 格式检查、相关手写测试、`go vet` 和笔记门禁。由于本机磁盘空间低于仓库规定的新构建门槛，未启动 Windows 交叉构建或原生 Windows 验收，PR 验证段明确保留这一缺口。
