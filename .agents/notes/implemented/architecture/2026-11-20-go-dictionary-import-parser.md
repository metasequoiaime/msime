# Agent Note: 独立 Go 词典导入解析器

Status: implemented

## Problem

`dictionary_import_entries` 的解析器位于 Rust `client-services`，包含标准、Windows、Rime 和 Gboard 的列序、权重、失败行号与截断规则。直接把 `client-services` 依赖带进 Engine ABI 会越过 Engine 与服务层的许可证和所有权边界。

## Decision

先在 `core/dictionary/import` 建立独立 Go parser，保留四种格式的文本边界、Gboard v1 探测、Rime 声调归一化、失败报告和最多 1000 行扫描规则。parser 只返回内存中的条目和报告，不读写 Engine 数据库。桌面路由随后接入既有 `UserDictValidate`，每条输入由 Engine 规范化，移动端和 `hans` 格式继续回退 Rust。

## Alternatives considered

让 Engine ABI 依赖 `client-services` 可以直接复用 Rust parser，但会把 GPL 服务层和导入实现带进 MPL Engine CAPI，因此没有采用。立即切换路由并在 Go 中只实现部分格式会改变用户导入行为，也没有采用。

## Consequences

解析逻辑已经脱离 Rust 服务层，桌面生产路由已由 Go 提供，`hans` 通过已迁移的 Engine 只读拼音预览接入，移动端继续走 Rust。桌面路由不再把缺失 Engine 的请求回退给 Rust，见[桌面词库导入移除 Rust 回退](2026-11-21-dictionary-import-fallback-removal.md)。后续仍需补 Go/Rust 差分测试并覆盖全部导入报告细节。

## Verification

- `go test ./core/dictionary/import`
- `gofmt` and `git diff --check`
