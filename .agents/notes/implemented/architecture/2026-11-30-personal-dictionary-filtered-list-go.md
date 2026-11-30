# Agent Note: 个人词库筛选列表迁到 Go

Status: implemented

## Problem

桌面 `personal_dictionary_request` 的 Go 窄路径已经处理无筛选的个人词条列表，但 `kind`、ASCII 编码查询、汉字查询和 `user_only` 会整体回退 Rust。Engine 适配器本身只返回用户词条，Go 已有分页扫描能力，继续回退会让同一份个人词库查询在筛选条件变化时切换实现。

本篇扩展[桌面个人词典窄路径接入 Go](2026-11-20-desktop-personal-dictionary-go-route.md)的 `list` 范围。资源词典、浏览、导入、导出、移动队列和带偏好目录的重置边界不变。

## Decision

Go `personal_dictionary_request` 的 `list` 接受现有分页上限、可选 `kind`、`query` 和 `user_only` 字段。无筛选时继续直接调用 Engine 分页，有筛选时使用同一 Engine 列表接口以固定页大小扫描，再按词条种类和查询文本过滤、跳过 offset 并返回 `has_more`。ASCII 查询匹配编码前缀，非 ASCII 查询匹配词条文本，返回行继续标记 `source:"user"`。

筛选请求不读取 SQLite，也不把资源词典混入个人词条。Engine 缺失仍返回 `engine_unavailable`，结构不合法、超限和未迁移动作继续 Rust 回退。

## Alternatives considered

- **继续把所有筛选列表交给 Rust。** 改动最小，但 Go 的个人词库读取在常见查询条件下仍不可达，两个入口会出现不同的错误和分页边界，因此没有采用。
- **在 Go 中复制完整词库浏览和资源词典查询。** 这会越过 Engine 的词库所有权和资源代次校验，扩大本切片到另一套协议，因此没有采用。
- **只在第一页做筛选。** 会让分页 offset 和 `has_more` 随请求位置变化，结果不稳定，因此扫描有界的 Engine 分页并在匹配结果上应用 offset。

## Consequences

桌面个人词库的筛选列表由 Go 统一处理，查询不会因条件变化回到 Rust。大词库筛选会多次调用 Engine 列表接口，扫描上限沿用个人词库分页实现。资源词典、移动队列和复杂同步仍由 Rust 所有。

## Verification

- `go test ./core/svc -run 'PersonalDictionary' -count=1`
- `go test ./core/account ./core/svc ./core/router -count=1`
- `go test -race ./core/account ./core/svc ./core/router -count=1`
- `go vet ./core/account ./core/svc ./core/router`
- `pnpm run verify-notes`
- `git diff --check`

测试使用合成 Engine 词条，覆盖种类、编码查询和 `user_only`，不读取真实词库文件或用户输入。
