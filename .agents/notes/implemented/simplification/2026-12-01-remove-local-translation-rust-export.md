# Agent Note: 收窄本地翻译 Rust 导出

Status: implemented

## Problem

本地翻译的单条请求只有 NSGo dispatcher 使用。桌面原生窗口通过 Go core 的 `local_translation` 方法进入，Rust 的实现仍作为同名 C ABI 导出，形成没有原生产品调用方的公共边界。

## Decision

把单条本地翻译实现改为 `host-api` crate 内部函数，dispatcher 直接调用它，删除 C 头文件声明并重新生成 Host API 导出清单。保留请求校验、任务取消、模型推理和设置页行为，测试继续覆盖内部边界。

## Alternatives considered

- **删除本地翻译实现**：会破坏 NSGo 本地翻译功能和已存在的模型任务路径，因此不采用。
- **继续保留单条 C 导出**：没有原生生产调用方，只增加 ABI 维护面，因此不采用。

## Consequences

Host API C 导出减少一个，`local_translation` dispatcher 方法和本地模型行为不变。原生宿主不能绕过 dispatcher 直接调用这条测试与设置页共用的 Rust 实现。
