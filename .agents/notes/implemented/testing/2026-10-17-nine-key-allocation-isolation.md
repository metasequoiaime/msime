# Agent Note: 九键精确分配对照隔离进程级缓存失效

Status: implemented

## Problem

九键完整刷新矩阵在并行全测中偶发出现分配预算失败，独立和串行运行通过。计数器虽使用线程局部状态，其他测试的 `close_cached_journals` 仍会推进进程级 `CACHE_GENERATION` 与 `STORE_GENERATION`；被测线程下一次查询须重开日志、重载个人模型，使旧新两臂不再处于相同缓存条件。

在热刷新两臂之间受控调用该生产失效入口，当前基线稳定失败为 `NineKey/ni/0/0/false: 144>136`，候选、快照和容量对照通过。这证明此机制足以使预算失败，不倒推声称捕获了前两次历史失败的精确时序。均匀进程暂停以及单侧查询暂停未复现预算失败；20 ms 事务续期不是本篇已证实的原因。

本轮读法筛选矩阵在依赖接入全测又以 `FourteenKey/ni'men'hao/1/1/true: 436>216` 失败（其余 2234 个引擎测试通过）；独立运行通过。该矩阵及它的热刷新精确预算仍在原测试进程，尚未使用既有隔离。对原矩阵热轮两臂之间受控调用 `close_cached_databases`，稳定触发 `NineKey/ni/0/0/false: 129>118`，候选和容量对照先通过。该证据证明相同机制足以破坏这组预算，也不声称捕获全测失败的精确时序。

## Decision

四个九键读法筛选与支配筛选预算测试各自在同一测试可执行文件的单目标子进程运行完整原测试体。隔离器在父级 `nine_key::isolated_test` 注册一次，四个入口共用它。保留原测试名、夹具、冷热两轮、全部状态与容量比较、精确少 1038 次、读法热刷新精确少 9 次及每格不增加分配的断言。父进程同时要求子进程成功和完整测试体返回后的目标完成标记，避免 `--exact` 错误地筛成零测试仍成功。递归标识仅通过子进程环境设置，测试专用辅助函数不进入生产 API。

## Historical note audit

- [支配行投影](../../implemented/testing/2026-10-16-nine-key-dominated-row-projection.md)持有冻结对照和分配预算，本篇补足其执行环境隔离，保留全部生产决定。
- [光标拒绝键](../../implemented/bug-fix/2026-10-16-local-caret-rejected-keys.md)记录本轮调查入口和未确认的续期假设，部分重叠，补互链说明受控证据。
- [最少切分缓冲](../../implemented/testing/2026-10-09-pinyin-min-cut-buffer.md)记录过类似并行波动，本篇不宣称解释那次现场。
- [活动 n 元表](../../implemented/testing/2026-10-14-active-dictionary-ngram-tables.md)修复共享表淘汰导致生产重载，是另一种共享状态机制，不替代其活动句柄决定。其余日文隔离笔记针对查询与词典所有权，与本篇无关。无完全吸收或过时提案。

## Alternatives considered

- **按 generation 快照重试整个形状。** 可继续留在测试进程，且仓库日志连接测试已有同代重试；但必须暴露测试观测入口、重建两臂以保留冷热形状，还要维护重试上限。本片使用进程隔离直接消除共享失效源。
- **给预算和全部关闭入口加全局读写锁。** 可以保留单进程并行；但所有失效调用都必须参与，测量体自身可能关闭缓存，扩大锁顺序和死锁审计范围。
- **冻结时钟。** 能排除事务续期的运行时长差异，但受控暂停未支持该假设，且无法阻止真实全局 generation 变化。

## Verification

- 受控失效注入在隔离后的测试体内仍以 `144>136` 失败，父测试收到原断言，Cargo 退出 101；诊断注入逐字撤销。撤销注入后的聚焦测试为 6 通过、1 忽略，两个完整原测试通过。
- 零目标和子进程断言失败的永久控制测试均通过，只有成功退出且完整目标完成才算通过。
- `cargo test -p msime-engine --locked` 默认并行运行通过：引擎 2226、golden 31，失败 0、忽略 37；格式、笔记校验与 `git diff --check` 通过。独立只读实施审查未发现阻断或重要问题，确认原测试体逐字保留。全目标 Clippy `-D warnings` 与本地 quick 均退出 0。quick 覆盖仓库契约、Rust workspace、Android/WASM、Android Java、macOS 原生宿主及共享 Apple bridge；Windows 可移植测试 155 通过，2 项宿主差异排除、66 项需 Windows。Linux Docker、完整 Windows 交叉、HarmonyOS 真工程与 pipe-only 缺前置而跳过；这些结果不构成设备验收。

## 读法筛选覆盖补齐

- 读法矩阵在默认并行集成全测中触发预算失败，单独运行通过；受控的两臂间失效注入稳定以 `129>118` 失败。
- 复用隔离器后保留同一注入，子进程仍触发原断言，父进程收到退出 101 和原错误，证明隔离不会吞掉测量体内部的失效。诊断注入已完全撤回。
- 用文本还原包装器后与修改前文件比较，夹具、冻结刷新、冷热两轮、状态/容量比较和原预算测试体逐字相同。两个既有支配筛选入口只把隔离器模块移至父级共用；零目标和失败传播控制测试仍只注册一次。

- 扩展隔离后的默认并行集成全测通过：引擎 2235、golden 31、运行时 317，失败 0、引擎忽略 37。两个控制测试包含在本轮全测中；原测试名、冷热矩阵与精确预算均保留。独立只读审查确认上述原体文本一致、helper 未改且只注册一次，当前文件没有诊断注入。
- 扩展隔离后的全目标 Clippy、Rustfmt、笔记门禁、`git diff --check` 和本地 quick 全部退出 0。quick 覆盖 Rust workspace、Android/WASM、Android Java、macOS 原生宿主和共享 Apple bridge；Windows 可移植测试 155 通过，2 项宿主差异排除、66 项需 Windows。Linux Docker、完整 Windows 交叉、HarmonyOS 真工程与 pipe-only 缺前置跳过；这些结果不构成设备验收。

## Consequences

四个预算测试各启动一个测试子进程，增加相应启动成本。隔离只处理其他测试的进程级失效，不改变被测体内部的真实失效、定时事务、生产缓存关闭或文件访问规则，也不据此宣称历史偶发失败的全部原因已穷尽。

## 2026-12-18 补充：全拼对照用例比较个人模型版本

`filtered_queries_preserve_cold_fuzzy_marking_and_cache_state` 在并行全测里偶发失败：两臂查询之间，别的用例调用 `close_cached_journals` 推进了进程级 `STORE_GENERATION`，后一臂查询前先重载个人模型，`personal_version` 就比前一臂大一。生产行为没有问题，是用例和失效源同处一个进程。

全拼词典里共有 17 个用例比较两臂的 `personal_version`，或拿它和模型当前的版本比较，原因相同，一并改为在单目标子进程里运行。隔离器因此从 `nine_key::isolated_test` 移到 crate 根，标识改名为 `MSIME_ISOLATED_TEST`；测试名、夹具和断言都不变。

受控证据：临时加一个每 0.5 毫秒调用一次 `close_cached_journals` 的用例，与 `quanpin::dictionary` 的用例并行跑。隔离前 `empty_projection_preserves_stateful_visits_rows_and_cache_storage` 以版本不等失败；隔离后同样的压力下 191 个用例全部通过。临时用例已删除。
