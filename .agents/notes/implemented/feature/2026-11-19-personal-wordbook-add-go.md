# Agent Note: 加入个人词书动作迁到 Go

Status: implemented

## Problem

候选菜单的 `personal_wordbook_add` 仍由 Rust 处理，而普通背单词动作和个人词条移除已经在 Go。候选释义到词头、读音首行、同词合并和个人词书容量因此继续跨语言。

## Decision

Go 处理 `personal_wordbook_add`。候选释义按换行/U+2028 取第一条非空义项，候选文本作为释义，读音只取第一行；无效词条返回稳定的 `invalid` 结果而不是错误。个人词书写入使用 `wordbooks.lock`，同词补充读音或未重复释义，释义超过上限时只保留读音变化；达到 5000 条返回 `full` 结果。个人词书的跨沙箱 `merge` 和 `drain` 仍由 Rust 负责。

## Alternatives considered

继续让候选菜单调用 Rust 可以复用已有个人词书实现，但会让 Go 词书库的合并规则无法覆盖候选入口。把候选释义写成普通导入书会失去个人词书固定 id、逐词合并和容量语义，因此不采用。

## Consequences

候选菜单加入个人词书和背单词页面移除个人词条现在共享 Go 的目录锁与合并模型，Rust 仍负责 HarmonyOS 跨沙箱发布本的合并和清理。

## Verification

`go test ./core/vocabulary ./core/svc ./core/router` 通过。测试覆盖候选释义取词、读音首行、合并、个人词书写入和真实 svc 入口。跨沙箱 `personal_wordbook_merge`/`drain`、真机候选菜单和完整 APK 验收仍待后续切片。
