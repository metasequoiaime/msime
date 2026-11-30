# Agent Note: 删除单条在线候选的 Rust 导出

Status: implemented

## Problem

在线候选已有批量 C 入口 `msime_client_apply_online_candidates`，但 `msime_client_apply_online_candidate` 仍作为独立 Rust 导出存在。当前产品宿主和 Android、Apple、Linux、Windows 桥接都使用批量入口，单条入口只剩 host-golden recorder 和测试工具引用。

## Decision

删除单条在线候选的 C 头文件声明和 `#[no_mangle]` 导出。保留同样的 Rust 内部校验函数供 Host API 单元测试使用，把 recorder、golden replay 和 view-json 驱动的单条操作编码成只含一个元素的批量 JSON 数组后调用批量 C 入口。保留场景操作名 `apply_online_candidate`，避免改变 golden 文件和测试协议。

同步删除 inventory 的单条导出分类和导出记录，更新 host-golden README 的调用说明。

## Alternatives considered

- **继续保留单条 C 导出**：可以减少测试工具改动，但会让没有产品调用方的 ABI 长期存在，并继续维护一套与批量入口重复的边界校验，因此不采用。
- **删除 host-golden 的单条场景**：可以少改 recorder，但会减少既有 golden 对单条候选语义的覆盖，因此不采用。

## Consequences

Host API 的 C/Rust 导出减少一个，单条场景仍覆盖同样的候选文本和响应行为。生产宿主统一使用批量入口，测试工具通过单元素数组保持原有场景协议和结果形状。
