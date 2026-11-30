# Agent Note: 跨沙箱个人词书同步迁到 Go

Status: implemented

## Problem

HarmonyOS 键盘沙箱发布的个人词书仍由 Rust 处理，设置应用合并和键盘清理使用的 `personal.json` 规则没有进入 Go。候选加入、个人词条移除和跨沙箱同步因此分属不同实现。

## Decision

Go 处理 `personal_wordbook_merge` 和 `personal_wordbook_drain`，Android 默认路由到 Go。发布文件先通过单本词书的大小、id、名称和条目校验。合并时可选的上一版读不懂或不存在会被当作空版本，只把当前发布本中新增或改变的条目交给个人词书合并；清理时只移除与发布快照完全相同的条目，发布后被改过的条目保留。读、改、写都在 `wordbooks.lock` 内进行，最后一个条目被移除时删除个人词书文件和索引行。

## Alternatives considered

继续由 Rust 处理可以复用跨沙箱入口，但会让 Android 的个人词书四个动作分裂，并重复读取相同 JSON。清理时按词头删除更简单，却会误删发布后释义已变化的条目，因此使用完整条目相等判断。

## Consequences

个人词书本地添加、移除和跨沙箱合并/清理现在共享 Go 的词书锁与写入模型，Rust 仍保留逐方法回退。发布文件路径仍由宿主提供，Go 只接受绝对路径和受限大小。

## Verification

`go test ./core/vocabulary ./core/svc ./core/router` 通过。测试覆盖发布本合并、改动条目保留、发布本清理和两个真实 svc 入口。真机 HarmonyOS/Android 跨沙箱页面和完整 APK 验收仍待设备切片完成。
