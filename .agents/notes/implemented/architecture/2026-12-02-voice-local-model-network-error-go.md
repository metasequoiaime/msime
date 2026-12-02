# Agent Note: 语音本地模型网络错误收敛到 Go

Status: implemented

## Problem

语音本地模型的网络安装请求已经由 Go 校验镜像和执行下载，但缺少 Network 服务时仍交给 Rust。该错误路径让同一下载动作依赖两套网络 owner。

## Decision

网络安装在镜像校验通过后，如果 Network 未注入，直接由 Go 返回 `local_model_network: network unavailable`。本地文件导入继续由 Go 处理，Network 可用时的下载、进度和取消语义不变。

## Alternatives considered

- **保留 Rust 作为无 Network 时的网络后端。** 这会让调用方无法区分 Go 依赖缺失与 Rust 网络状态，也会保留双重下载实现，因此没有采用。
- **把无 Network 当作本地导入。** 网络请求没有本地文件清单，伪造本地导入会丢失下载语义，因此没有采用。

## Consequences

语音本地模型安装的 Network 依赖错误在 Go 中稳定返回，不再隐式启动 Rust。可用 Network 的下载和显式本地文件导入保持原有行为。
