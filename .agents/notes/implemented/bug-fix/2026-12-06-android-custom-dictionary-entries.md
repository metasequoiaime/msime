# Agent Note: Android 自建词库详情显示词条

Status: implemented

## Problem

Android 词库详情页打开命名词库时只读取 `entry_count`，页面显示词库数量和「添加词条」，没有读取共享集合接口已经提供的 `word_page`。因此用户能看到自建词库有词，却不能查看其中的词条。共享层的 `list_words` 分页契约已经记录在[命名词库分组管理与批量操作](../feature/2026-11-14-dictionary-collection-groups.md)，Android 之前没有消费这条契约。

## Decision

`DictionaryCollectionsStore.collectionWords` 调用 `msime_client_dictionary_collections` 的 `list_words` 操作，保留共享层返回的错误码提示，并从返回根对象的 `word_page` 解析集合 id、名称、页码、页数和词条。`LexiconDetailPage` 打开命名词库时先沿用原有 `flush`，再读取第 0 页并展示词语、编码和权重；超过一页时提供「上一页 / 下一页」控件，翻页只替换当前页词条与页码，不冲掉集合元数据或待写入状态。页面继续把命名词库词条作为只读行，因为集合接口没有逐条编辑操作。空集合显示「还没有词条」，读取失败仍显示原有失败提示。

本次不改变默认值、集合启用状态、写入队列或共享分页大小。共享层在请求页码超出末页时会返回最后一页，Android 直接展示服务端返回的页码。

## Alternatives considered

- **继续只显示数量**：实现成本最低，但无法解决 issue 报告的详情不可见问题。
- **一次加载所有词条**：可以避免分页状态，但会把大词库完整复制到 Android 页面进程，绕过共享层已有的分页边界，因此沿用共享层按页读取并在详情页提供翻页控件。

## Consequences

命名词库已有词条现在能在 Android 详情页按页查看，每页 100 条与共享服务的分页大小一致，超过一页可通过「上一页 / 下一页」浏览全部词条。Android host 检查通过 JVM 冒烟、设备套件源码编译和服务契约检查，仍待在模拟器或真机上完成设备验收与改前/改后截图。
