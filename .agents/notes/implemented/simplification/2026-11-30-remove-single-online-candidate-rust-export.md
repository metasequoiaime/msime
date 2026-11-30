# Agent Note: 删除单条在线候选的 Rust 导出

Status: implemented

## Problem

在线候选已有批量 C 入口 `msime_client_apply_online_candidates`，但 `msime_client_apply_online_candidate` 仍作为独立 Rust 导出存在。当前产品宿主和 Android、Apple、Linux、Windows 桥接都使用批量入口，单条入口只剩 host-golden recorder 和测试工具引用。

## Decision

删除单条在线候选的 C 头文件声明和 `#[no_mangle]` 导出。后续清理掉已经没有生产调用方的 Rust 内部单条实现和 `SESSION_EXPORTS` 残留，Host API 回归测试把单条语义编码成只含一个元素的批量 JSON 数组后调用批量 C 入口。recorder、golden replay 和 view-json 驱动仍保留 `apply_online_candidate` 场景操作名，避免改变测试协议。

同步删除 inventory 的单条导出分类和导出记录，更新 host-golden README 的调用说明。

dispatcher parity 测试把已退役 C 导出的内部 wire 行统一列为显式 `DISPATCH_ONLY`，并移除已不存在的 `local_translation_batch` 与 `ai_test` 契约断言，避免导出收窄后测试继续要求不存在的 C 符号。

## Alternatives considered

- **继续保留单条 C 导出**：可以减少测试工具改动，但会让没有产品调用方的 ABI 长期存在，并继续维护一套与批量入口重复的边界校验，因此不采用。
- **删除 host-golden 的单条场景**：可以少改 recorder，但会减少既有 golden 对单条候选语义的覆盖，因此不采用。
- **继续保留测试专用的 Rust 单条实现**：可以少改 Host API 单测，但会让已退役的重复校验逻辑继续存在，且生产路径与测试路径分叉，因此不采用。

## Consequences

Host API 的 C/Rust 导出和 Rust 内部重复实现均被移除，单条场景仍覆盖同样的候选文本和响应行为。生产宿主统一使用批量入口，测试工具和 Host API 单测通过单元素数组保持原有场景协议和结果形状。dispatcher parity 继续覆盖内部 wire 行，同时不再把已退役导出当成 C ABI 行。
