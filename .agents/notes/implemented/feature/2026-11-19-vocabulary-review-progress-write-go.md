# Agent Note: 背单词进度写入动作迁到 Go

Status: implemented

## Problem

`vocabulary_review` 的 `load` 已经由 Go 组装状态，但用户点击认识、不认识、设置每日额度或清空进度时仍回 Rust。页面读写同一份 `vocabulary-progress.json`，继续分开会让锁、排程和当天计数的边界难以保持一致。

## Decision

Go 处理 `answer`、`set_settings` 和 `reset`。所有修改都在 `vocabulary-progress.lock` 独占锁内读取、校验、修改并通过私有目录的原子替换写回。作答复用 Go 的两按钮排程，认识按 1 天、6 天和 ease 增长，不认识降低 ease、清零连续复习并留在当天；首次作答更新 `introduced`，每次作答更新 `answered`，旧的每日记录按 366 天窗口裁剪。新进度文档会初始化空的 `cards` 和 `daily` map，避免第一次作答写入 nil map。

个人词书的逐词添加和合并仍回 Rust，普通词书的 `import`、`remove` 以及个人词书的 `remove_personal_word` 见[导入和删除普通词书动作迁到 Go](2026-11-19-vocabulary-import-remove-go.md)。`MSIME_CORE_ROUTE=vocabulary_review=rust` 继续可用。

## Alternatives considered

让 Go 写入后再调用 Rust 重新读状态可以减少 Go 的响应组装，但会在一次动作里跨两个 owner 取得同一进度锁，容易产生锁顺序和部分写入问题。一次性迁移跨沙箱个人词书会把两个目录、逐词合并和进度调度混在一批，无法单独验证，因此先迁移本地个人词书动作。

## Consequences

认识、不认识、会话设置、清空进度、普通词书导入和删除、个人词条移除以及候选菜单加入已由 Go 完成，跨沙箱个人词书合并/清理仍由 Rust 完成。Go 与 Rust 继续共享进度 JSON、锁名、字段默认值和排程常量，个人词书迁移必须复用现有词书目录锁。

## Verification

`go test ./core/vocabulary ./core/svc ./core/router` 通过。测试覆盖 SM-2 两按钮排程、CSV/TSV 导入、普通词书导入/删除、个人词条移除、Go 默认路由、Rust 回退、设置写入、作答计数和保留设置的进度重置。个人词书动作、真机背单词页面和完整 APK 验收仍待后续切片。
