# Agent Note: 设置词库五笔查码移除 Rust 回退

Status: implemented

## Problem

桌面 `settings_dictionary` 的 `wubi_codes` 已经把五笔码表查询交给 `WubiCodesEngine`，但 Engine 未注入或调用失败时仍会把合法请求隐式交给 Rust。这样会掩盖 Engine 接线缺失，并让同一个设置动作在两个实现之间静默切换。

## Decision

`settings_dictionary` 先识别完整且合法的 `wubi_codes` 请求。该请求缺少 `WubiCodesEngine` 时直接返回 `engine_unavailable`，Engine 调用失败时返回带诊断信息的 `engine_error`，两种情况都不调用 `Deps.Rust`。参数不完整、动作未迁移或其他设置词库操作继续保留原有 Rust 边界，显式 `MSIME_CORE_ROUTE=settings_dictionary=rust` 仍可整方法回退。

## Alternatives considered

- **继续在 Engine 缺失或失败时回退 Rust。** 可以兼容旧设置宿主，但会隐藏生产接线错误，并让已迁移的五笔查码依赖第二份实现，因此没有采用。
- **移除 `settings_dictionary` 的全部 Rust 回退。** 导入、编辑、同步和其他词库维护动作仍依赖 Rust 的宿主协调或未迁移能力，超过本片范围，因此保留这些边界。
- **只在 Engine 缺失时返回错误，失败时继续回退。** 这仍会让运行时错误静默切换实现，无法保证请求始终由 Engine 所有，因此失败也改为显式 `engine_error`。

## Consequences

设置页五笔查码的依赖缺失和 Engine 失败会在 Go 核心中明确可见，Rust 不再作为该合法动作的隐式第二实现。其他设置词库操作、直接 `dictionary` 入口及显式整方法回退保持现有迁移边界，后续若收窄这些入口需分别验证其参数和 Engine 能力。
