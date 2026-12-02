# Agent Note: 个人词典导出迁到 Go

Status: implemented

## Problem

个人词典导出只读取队列保存的已确认词条页，但 `personal_dictionary_request` 的 `export` 操作仍整体调用 Rust。Go 已拥有相同的 `sync.json` 状态和文件锁，因此该只读操作存在不必要的 owner 切换。

## Decision

Go 从 `preferences_directory/PersonalDictionary/sync.json` 读取已确认条目，按 Rust 的种类、格式、分页和尾换行规则生成标准或 Windows 文本导出。状态文件异常直接返回 Go 的访问错误，不回退 Rust。

## Alternatives considered

继续把导出交给 Rust 会让设置页看到的已确认快照依赖旧实现。读取 Engine 实时词库会混入尚未写入队列的内容，改变导出契约，因此没有采用。

## Consequences

个人词典导出由 Go 队列状态负责，待处理队列应用和需要 Engine 规范化的导入、编辑操作继续保留原边界。

## Verification

- `go test ./core/dictionary/personal ./core/svc -run 'PersonalDictionary|personalDictionary' -count=1`
- `go vet ./core/dictionary/personal ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
