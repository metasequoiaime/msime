# Agent Note: 桌面词库导入移除 Rust 回退

Status: implemented

## Problem

桌面 `dictionary_import_entries` 已经在 Go 中完成文本解析，并通过 Engine 适配器完成词条规范化或汉字拼音预览，但 Engine 缺失时仍把请求交给 `Deps.Rust`。这使桌面导入入口继续依赖旧 settings-host 路径，且在只注入汉字预览或只注入词条校验时会把缺失能力隐藏起来。

## Decision

桌面词库导入只使用 `DictionaryValidationEngine` 和 `DictionaryHansEngine`。标准、Windows、Rime 和 Gboard 格式在 Go parser 中解析后必须有词条校验 Engine，`hans` 格式必须有汉字预览 Engine。缺失对应 Engine 时统一返回 `engine_unavailable`，不读取 `Deps.Rust`。移动端仍由路由表决定是否使用 Rust 实现。

## Alternatives considered

- **继续保留 Rust fallback** — 可以兼容未完成接线的旧设置进程，但会掩盖桌面 Engine 依赖缺失，并让同一导入请求在不同进程走两份实现，因此没有采用。
- **在 Go 中复制 Engine 的词条规范化** — 会复制拼音、五笔和快捷短语规则，结果可能与 Engine 版本漂移，因此没有采用。
- **只对 `hans` 移除回退** — 标准格式同样已经由 Go parser 和 Engine 校验完成，保留部分回退会让缺失校验能力继续静默落到 Rust，因此没有采用。

## Consequences

桌面导入的解析、Engine 校验和缺失能力错误边界都在 Go core 中可见，已有格式报告和 Engine 数据所有权保持不变。只注入不相关的 Engine 时不会发生 nil 调用，回归测试确认缺失 Engine 时 Rust caller 不会执行。
