# Agent Note: 背单词只读状态入口迁到 Go

Status: implemented

## Problem

`vocabulary_review` 返回背单词页面的完整状态，但此前整个入口都在 Rust。待复习计数已经在 Go 复用了进度和词书读取，页面打开时仍要跨语言读取同一批文件，且 Go 无法验证队列顺序和状态汇总。

## Decision

Go 默认处理 `vocabulary_review` 的 `load` 动作，覆盖 macOS、Linux、Windows 和 Android。它读取内置、插件和导入词书，读取进度文档的设置与当天回答数，按到期日期和词序构造队列，并返回 `wordbooks`、`settings`、`due`、`answeredToday`、`introducing`、`remaining` 和 `queue`。读取路径、日期和请求大小沿 C ABI 契约校验。

`answer`、`set_settings` 和 `reset` 的进度写入见[背单词进度写入动作迁到 Go](2026-11-19-vocabulary-review-progress-write-go.md)，普通词书的 `import`、`remove` 和个人词条移除见[导入和删除普通词书动作迁到 Go](2026-11-19-vocabulary-import-remove-go.md)。`MSIME_CORE_ROUTE=vocabulary_review=rust` 仍可整方法回退。所有动作与 Rust 共用同一份落盘格式。

## Alternatives considered

继续让整个入口留在 Rust 可以避免新增状态汇总代码，但会让 Go 已有的词书和进度读取无法服务页面。一次性迁移全部写入动作会同时改动进度锁、排程、词书导入和个人词书，难以把设备与跨语言回归分开，因此先落地 `load`，再迁移只依赖进度文件的三个动作。

## Consequences

页面首次打开的读路径、四种进度写入动作、普通词书导入/删除和个人词条移除已经进入 Go，个人词书添加/合并和 `vocabulary.review` Host API 扩展仍由 Rust 负责。队列、状态汇总、进度排程和词书索引现在有 Go 单测与真实 Router 入口测试，后续写入动作必须继续保持两套目录锁、原子替换和调度边界。

## Verification

`go test ./core/vocabulary ./core/svc ./core/router` 通过。测试覆盖空状态、到期卡与新卡队列、排程、设置/作答/重置写入、CSV/TSV 词书导入/删除、个人词条移除、Go 默认路由、Rust 回退和 Android/桌面路由入口。个人词书动作和真机背单词页面验收仍待后续切片。
