# Agent Note: 导入和删除普通词书动作迁到 Go

Status: implemented

## Problem

`vocabulary_review` 的进度动作已经在 Go，但 `import` 和普通导入词书的 `remove` 仍回 Rust。导入词书的索引、书文件和进度选择因此跨两个实现，页面一次动作不能完整走 Go。

## Decision

Go 复刻 CSV/TXT 导入器的分隔符探测、引号与双引号、BOM、注释、CRLF、坏行统计、重复词、字段边界和 8 MiB/2 万行限制。导入生成 `user-<随机十六字节>` id，在 `wordbooks.lock` 内先原子写书文件再写 `index.json`，随后在进度锁内选中新书并保留原有每日额度与会话上限。

普通导入书删除先验证进度文档，再在词书目录锁内更新索引并删除书文件，最后清理该书的卡片和当前选择。个人词书的 `remove_personal_word` 也在同一把目录锁内更新 `personal.json` 和索引，最后一个词会移除整本个人词书。候选菜单的 `personal_wordbook_add` 复用同一目录锁和合并规则，跨沙箱合并/清理见[跨沙箱个人词书同步迁到 Go](2026-11-19-personal-wordbook-sync-go.md)。内置词书和插件词书分别返回原有 `wordbook_builtin`、`wordbook_pack`。

## Alternatives considered

只把导入文本传给 Rust 可以避免复制 CSV 解析规则，但会让已迁移的 Go 进度动作再次跨语言写同一选择状态。直接删文件再重建索引更简单，却会在崩溃后留下指向不存在文件的索引行，因此沿 Rust 的索引先写/书先写顺序实现。

## Consequences

普通词书的导入、选择和删除以及个人词书添加、合并和移除已由 Go 处理，跨沙箱发布合并已由 Go 处理。Go 的词书库现在同时承担读写，继续使用原有目录锁与私有文件 API，Rust 调用方仍可读同一落盘格式。

## Verification

`go test ./core/vocabulary ./core/svc ./core/router` 通过。测试覆盖 CSV 引号、TSV、坏行、重复词、导入后选择、删除后清理、移除个人词条和候选释义合并。真机候选菜单/背单词页面、跨沙箱设备验收和完整 APK 验收仍待后续切片。
