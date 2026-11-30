# Agent Note: 词库列表移除 Rust 回退

Status: implemented

## Problem

桌面完整 edition 的 `dictionary` 空查询分页列表已经通过 `DictionaryRequestEngine` 读取 Engine 词库，但 Engine 未注入或调用失败时仍会把合法列表请求隐式交给 Rust。这样会隐藏 Engine 接线问题，并让同一列表请求在两个实现之间静默切换。

## Decision

Go 先识别符合 Engine G8 首个切片契约的 `list` 请求。请求使用完整 edition、空查询、非 `user_only` 分页且参数合法时，缺少 `DictionaryRequestEngine` 直接返回 `engine_unavailable`，Engine 调用失败返回带诊断信息的 `engine_error`，两种情况都不调用 Rust。筛选、未迁移动作、非完整 edition、参数错误和其他词库操作继续保留 Rust 边界，显式 `MSIME_CORE_ROUTE=dictionary=rust` 仍可整方法回退。此决定收窄了[Engine 只读词库列表接入 Go 路由](2026-11-20-engine-dictionary-request-go-route.md)中关于 Engine 错误回退的过渡边界。

## Alternatives considered

- **继续在 Engine 缺失或失败时回退 Rust。** 可以兼容旧宿主，但会掩盖 Engine 接线错误，并让已完成的列表能力依赖第二份实现，因此没有采用。
- **删除 `dictionary` 的全部 Rust 回退。** 筛选、导出、同步和其他操作仍未由当前 Engine ABI 覆盖，超过本片范围，因此保留未迁移请求的边界。
- **只处理 Engine 缺失，失败时继续回退。** 运行时错误仍会静默切换实现，无法保证列表请求的 owner 一致，因此失败同样返回显式错误。

## Consequences

完整 edition 的无筛选列表会明确暴露 Engine 依赖缺失和调用失败，Engine 的启用方案、词库租约、排序和数据所有权保持不变。筛选和其他词库请求仍需后续扩展 Engine ABI 或迁移对应业务后再收窄 Rust 边界。

[个人分页契约修正](2026-11-22-dictionary-personal-page-go-contract.md)部分取代本篇的错误和识别范围：各 edition 的空查询个人页使用相同边界，维护忙／访问不可用／读取拒绝保持原 Host API 的封闭错误，不再返回底层 `detail`；已选择 Engine 的失败仍不重放 Rust。包含内置行的普通快捷短语列表继续旧边界。

[完整读取编排](2026-11-22-dictionary-read-go-orchestration.md)继续收窄边界：完整 `list`、`browse`、`export` 由 Go 处理，已迁移动作的非法页也不回退；错误顺序与封闭错误保持原 Host API。其他动作和显式整方法 Rust 选择仍保留。
