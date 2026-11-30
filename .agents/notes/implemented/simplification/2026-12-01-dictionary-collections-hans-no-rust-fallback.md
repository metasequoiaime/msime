# Agent Note: 汉字词库导入不再重放 Rust

Status: implemented

## Problem

`dictionary_collections` 的 `hans` 导入已经由 Go 调用 `DictionaryHansEngine` 获取逐行拼音结果，但 Engine 未注入、调用失败或返回条数不完整时仍把同一请求交给 Rust。这样会让已迁移的 Engine owner 在接线错误时静默切换到第二份实现。

## Decision

完整且合法的 `hans` 导入请求只由 Go Engine 负责。缺少 Engine 返回 `engine_unavailable`，Engine 调用失败或结果无法与输入行一一对应时返回 `engine_error`，都不调用 Rust。SCEL、纯文本、集合状态、社区安装和同步仍沿用各自现有边界。

## Alternatives considered

- **继续保留 Rust fallback。** 可以兼容缺少 Engine 的旧宿主，但会隐藏 Go Engine 接线错误，并让同一导入请求在两个实现之间切换，因此不采用。
- **删除所有 `dictionary_collections` 的 Rust fallback。** 社区安装、同步和部分文本格式仍未迁移，越过这些边界会改变移动端和旧宿主能力，因此不采用。

## Consequences

Go Engine 缺失或结果异常会在 `dictionary_collections` 入口明确暴露，Rust 不再重放已经选定 Go owner 的 `hans` 导入。尚未迁移的集合动作继续保留 Rust 能力。

## Verification

覆盖 Engine 缺失和结果不完整时不调用 Rust，并保留成功的 Go 导入用例。运行 `GOTOOLCHAIN=go1.27.4 go test ./core/svc -run 'TestDictionaryCollectionsImportHans' -count=1`、`pnpm run verify-notes` 和 `git diff --check`。
