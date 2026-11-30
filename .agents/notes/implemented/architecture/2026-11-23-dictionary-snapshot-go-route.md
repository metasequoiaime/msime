# Agent Note: 词库快照与输入习惯的四项文件操作交给 Go

Status: implemented

## Problem

`dictionary` 方法的 `inspect_snapshot`、`queue_learning_merge`、`inspect_habits`、`queue_habits_merge` 只读写 `preferences` 目录下的两份 NDJSON（`learning-snapshot.ndjson`、`learning-habits.ndjson`）和 `state/` 下的两份待合并文件，不打开 Engine。它们此前随整个 `dictionary` 方法一起留在 Rust（`crates/host-api/src/dictionary.rs` 的四个 `Operation` 变体与 `dictionary_snapshot.rs`），Go 侧的 `dictionary` 处理器逐操作回退过去，成了迁移路线上唯一还成片挂在 Rust 上的文件层操作。

这一族的校验比较密：快照的 header/footer 恰好四个成员、记录种类必须按 entry(1)→overlay(2)→position(3)→selection(4) 非降序、entry 必须有配对 overlay、position 槽位唯一、selection `count 0..10`、单行 64 KiB、文件 512 MiB、50 万条记录；输入习惯的 footer 后不能有任何内容、最后一行必须带换行、单行 256 KiB。这些规则和错误串都要与 Rust 逐字一致，否则宿主看到的失败原因会变。

## Decision

Go 在 `core/svc/dictionary.go` 的 `dictionaryMutationCall` 之后插入 `dictionarySnapshotCall`（`core/svc/dictionary_snapshot.go`），四个动作交给 `core/dictionary/snapshot` 新增的 `habits.go`、`pending.go` 与既有的 `inspect.go`；四个动作结构带 `deny_unknown_fields`（实测 `dictionary` 的 `Operation` 枚举上 `deny_unknown_fields` 生效，多一个成员回 `invalid dictionary request`，与 `common_phrases` 的单元变体不同）。其余 `dictionary` 操作仍返回 `false`，由后面的处理器或 Rust 接手。

校验顺序照 Rust 的 `dictionary_request_json` → `msime_client_dictionary`：请求解析 → `api_version != 1` → `preferences.validate()` → `preferences_directory` 只接受绝对路径 → 操作分派。缺或相对目录在排队动作上回 `personal dictionary shared directory unavailable`，但在 `inspect_*` 上不需要目录，直接读文件。

实现复用既有 `core/dictionary/snapshot` 的读取与写入规则（符号链接拒绝、私有普通文件、serde 键序对齐的 `sjson`、原子写入），只新增输入习惯的 `parse_habit`/`habit_is_storable` 与两份待合并文件的逐行复制。条数为 0 时不写文件，已有文件原样保留。

P2 语料新增 `core/internal/difftest/p2corpus/family_dictionary_snapshot.go`，在合成文件上覆盖完整的快照（五类记录、entry/overlay 配对）、完整的输入习惯（六种记录）、条数为 0 的两份文件、最后一行不带换行、文件缺失、每种坏文档（校验和、条数、footer 之后的内容、记录倒序、未配对 overlay、空行、`\r`、超长行），以及请求形状、选项形状、版本、偏好校验、目录过滤和四种动作的畸形形状；`TestRustVsGoDictionarySnapshot` 只回放本家庭自己的 P2 会话，一侧是真实 Rust 桥，另一侧是强制把 `dictionary` 交给 Go 的 core bridge。

## 既有笔记审计

- [常用语方法在 macOS 交给 Go](2026-11-23-common-phrases-go-route.md)：同一条迁移路线的前一切片，同样靠 P2 差分族钉住行为；那篇是独立方法 `common_phrases`，本篇是 `dictionary` 内部的操作分派。
- [设置页词库由 Go 完整编排](2026-11-23-settings-dictionary-go-orchestration.md)：同一条路线，那篇处理写入与导入，本篇补上只读校验与排队，两者不重叠。
- [快照检查入口迁到 Go](2026-11-20-snapshot-inspect-go-route.md)：处理的是独立的 `snapshot_inspect` 方法（宿主选择的快照），与 `dictionary.inspect_snapshot`（共享目录里的快照）共享 `core/dictionary/snapshot` 的格式规则，部分重叠；本篇不修改那条入口。
- [快照队列入口迁到 Go 边界层](2026-11-20-snapshot-queue-go-boundary.md)：`snapshot_queue` 的队列状态与 Engine staging 仍在 Rust，本篇只把 `queue_learning_merge`、`queue_habits_merge` 写下的待合并文件复制成 Go，合并进词库仍由 Rust。
- [NSGo Go 核心](../../proposed/architecture/2026-11-15-nsgo-go-core.md)：整体计划；本篇落地其中 `dictionary` 的文件层部分。

## Alternatives considered

- 一次把 `export_snapshot`、`learning_count`、`export_habits`、`merge_pending_learning` 也搬过来：前三个需要 Engine 导出快照/习惯/计数，最后一个需要 Engine 合并，`crates/engine-capi` 目前只有 `msime_engine_dictionary_state_revision` 和 `msime_engine_snapshot_stage`，要先加 ABI，规模超出本切片。
- 让 Go 直接读 Engine 的 SQLite 来回答 `learning_count`：违反「Go 不直接打开 Engine SQLite」的边界，也让词库锁与 Engine 维护租约的语义离开 Rust。
- 用一个宽松的 JSON 解码器接收四个动作：Rust 的四个变体都带 `deny_unknown_fields`，宽松解析会把新宿主传错字段的请求当成合法请求。
- 只靠单测、不录 P2 语料：这一族的错误串和失败顺序（版本、偏好、目录、文件、内容）有十余条分支，单测只能钉住我们自己写下的顺序，钉不住 Rust 的实际答复。
- 复用既有整表会话（`fuzz.describe`）：那会同时比较本切片之外的方法，当前分支上其他方法的 detail 仍有漂移，本切片的结果会被无关差异淹没。

## Testing

- `go test -count=1 ./core/...`、`go test -race ./core/svc ./core/dictionary/...`、`go vet ./core/...`、`gofmt -l`（本次文件）通过。
- 新增 `core/dictionary/snapshot/habits_test.go`、`pending_test.go`：覆盖六种习惯记录、空日志、每种坏文档（header 版本/格式/多余成员、footer 条数/校验和、footer 之后的内容、未知类型、带大写的 `typed`、相等/零/越界的计数、负时间、空行、`\r`、缺末尾换行、超长行、非 UTF-8）、符号链接与相对路径、单行上限的边界，以及待合并文件只复制学习记录、条数为 0 不覆盖已有文件。
- 新增 `core/svc/dictionary_snapshot_test.go`：四项动作的答复与两份待合并文件落盘、`inspect_*` 不需要 `preferences_directory`、缺/相对/类型不对的目录、版本、偏好、请求与动作多余成员、相对 source、缺失文件的错误顺序，以及 `export_habits` 仍回退 Rust。
- 真实差分：用 `target/debug/msime-host-bridge`（`--features dispatch-test`）录制 darwin P2 语料，7 个会话 81 步、47 个文件和目录一致；`TestRustVsGoDictionarySnapshot` 通过。对 `habits` 答复人为注入差异时该测试报红，确认断言不是空转。
- `git diff --check`、`pnpm run verify-notes` 通过。
- 未运行：Linux 与 Windows 的 P2 录制（本机无这两个平台）；Engine 侧的导出快照/习惯与合并待合并文件（本切片不涉及，留待新增 ABI 的下一切片）；原生 macOS 安装与真机设置页验收。

## Consequences

`dictionary` 的四个文件层操作现在由 Go 直接处理，Rust 只剩真正的 Engine 合并，迁移边界的 Rust 依赖从「文件 + Engine」缩到「Engine」。代价是 Go 侧多维护一份快照与输入习惯的格式校验（约 490 行），并且这份校验必须与 Rust 的 `dictionary_snapshot.rs` 保持同步，直到 Rust 那一侧删除。
