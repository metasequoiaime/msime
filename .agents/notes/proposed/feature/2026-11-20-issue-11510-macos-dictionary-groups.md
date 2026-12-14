# Agent Note: 跟踪 macOS 词库分组与批量管理

Status: proposed

## Problem

[#11510](https://github.com/metasequoiaime/msime/issues/11510) 希望云端词库和本地词库都能按目录分组并支持批量操作。macOS 0.60.1 起提供本地命名词库，支持分组启停、导入、批量删除，后来又加入组内词条浏览与删除。报告者确认需要在「词库」设置页找到入口；[macOS 原生词库入口](../../implemented/feature/2026-12-14-macos-native-dictionary-groups-entry.md) 记录该项交付。

目前分组只有一层，账号和 WebDAV 仍按个人词条同步。组名、来源、开关、组内归属只在本机保存，云端列表没有分组。

## Proposal

多级目录先定义目录和词库各自的名称、启停以及批量选择行为。云端按组管理先定义账号和 WebDAV 的元数据同步、冲突处理和旧客户端兼容，再实现设置入口。

## Alternatives considered

- 在 macOS 单独保存上级目录：实现集中，但其他平台共用的命名词库会缺失层级信息，同步后目录和操作对象可能不一致。

## Acceptance criteria

- 本地词库、目录和云端组之间的持久化、合并以及删除契约有行为测试。
- 原生界面能打开和管理对应对象，并在实现 PR 附改前改后截图。

## Risks

共享词条可以被多个组引用，也可能原来就在个人词库中。云端冲突和目录批量操作需要保留这些归属，否则一次删除可能撤回仍在使用的词条。
