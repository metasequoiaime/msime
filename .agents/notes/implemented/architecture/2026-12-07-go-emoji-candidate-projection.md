# Agent Note: E/M 模式候选快照投影到 Go

Status: implemented

## Problem

Go 输入会话已经接管了多个本地模式的候选读取，但 E/M 模式仍直接调用 `engine-go` 的单候选和整批快照 ABI。`core` 的 Go SQLite 门禁明确禁止输入会话自行打开 `msime-others.db`，而候选库、排序和组字状态仍属于 Engine。

## Decision

`emojiSession` 在生产会话的首个 `Shift+E/M` 前复用 `local_modes.emoji`、`local_modes.kaomoji` 和 `shift_letter_entry` 门禁。单候选和范围读取都消费底层 `CandidatesJSON(0, 0)` 快照，并将快照中的候选字段投影为 `InputCandidate` 或范围 JSON。候选资源查询、排序、代次、选择和提交继续由 Engine 维护，快照格式不合预期时回退到原 ABI。输入会话工厂把该包装接在快捷短语之后、Unicode 之前，使它覆盖两个 registry factory。

## Alternatives considered

直接在 Go 中使用 `database/sql` 和 `modernc.org/sqlite` 查询 `msime-others.db` 会违反 `scripts/test-go-no-sqlite.py` 的架构门禁，也会在同一进程内引入第二个 SQLite 所有者，因此不采用。

## Consequences

候选读取的 Go 边界统一消费 Engine 已生成的快照，入口也由 Go 复用开关和方案门禁，保留 Rust 的数据库、排序、代次和选择语义。Go 需要维护快照字段映射，快照不合预期时仍保留原 ABI 回退。单元测试覆盖 E/M 模式范围投影、座位和标志映射，以及损坏、过时代次或候选数不一致时的回退。
