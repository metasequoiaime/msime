# Agent Note: 停用词库按词的身份删词，不要求权重没变

Status: implemented

## Problem

停用或删除一个命名词库时，集合层按加入时的内容排「删除」，Engine 要求用户日志里那一行的权重与之相同，否则返回 `ENTRY_CHANGED`。调频学习会改写用户词的权重（`UPSERT_JOURNAL_SQL` 保留 `user_inserted`、更新 `weight`），所以词库里凡是用过、调过频的词都删不掉：停用以后仍然出候选，并在个人词库页留下失败请求。用户自己先删掉的词也一样失败。失败请求占用个人队列的 128 项活动上限，积满以后后面的加入和删除都送不出去，重试也不会成功，因为请求里带的还是旧权重。

## Decision

集合提交的删除（`DictionaryInsertPolicy::KeepPersonalAndBundled`，有旧行、没有新行）按种类、编码和正文找用户行，不比较权重；找不到时没有事可做，保存回执并返回 `Written`。这个策略只由集合的两条路径使用：直达 Engine 的批次，和 id 以 `collections-` 开头的个人队列请求。

用户在列表里编辑或删除一行仍要求权重相同：那里的权重是用户看到的内容，不同说明列表已经过时，应当重新载入。云同步和 WebDAV 用的 `KeepPersonal` 也不变。

## Alternatives considered

- 集合层送删除前先读当前权重：服务层不依赖 Engine，要为此增加一次查询回调，读到和提交之间仍可能再变。
- 遇到 `ENTRY_CHANGED` 就当作完成：队列不会再堵，但词留在词库里，停用没有生效。
- 所有删除都不比较权重：会让列表里过时的一行删掉用户刚改过的词，放弃现有的保护。

## Verification

- `collection_removal_takes_a_word_whose_weight_was_learned`：把已导入词的权重改掉后，普通删除仍返回 `ENTRY_CHANGED` 且词保留，集合删除成功；词已不在时再删一次也成功。

## Consequences

用户手工改过权重的词库词，在停用那个词库时会一起删掉；它仍属于该词库，重新启用后按词库里的权重加回。加入词库之前就有的词由集合层的 `preexisting.json` 保护，根本不会排删除，不受影响。升级前已经失败的请求在个人词库页点重试即可完成。

## Related

- [个人词库导入按有界批次共用事务](2026-10-18-personal-dictionary-batches.md)：保存点、回执和策略的来源，继续有效。
- [集合待发项直达 Engine 有界批次](2026-10-20-collection-engine-batch-delivery.md)：两条提交路径。
- [权重为 0 的个人词条可以删除和调权重](2026-10-30-personal-dictionary-zero-weight-rows.md)：用户编辑仍按列表里的权重核对。
