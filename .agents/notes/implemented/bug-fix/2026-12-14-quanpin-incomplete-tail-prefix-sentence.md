# Agent Note: 全拼未完成尾音节保留最长完整前缀整句

Status: implemented

## Problem

#11795 报告在 Windows 全拼逐键输入长句时，整句模型和神经网络生成的长句持续闪烁。核对原始附件 `server.log` 与录屏逐帧证实：每次按键均在 1 ms 内同步返回，并非宿主窗口或异步重排延迟；每按下一个新声母或半个未完成音节（如 `gan'jue'hou'mian'de'c`、`...ci'h`、`...yi'zhi'sh`）形成单个未完成尾音节时，所有长句候选瞬间消失并退回两字短词，补齐韵母后长句立即重新出现，形成肉眼可见的闪烁。

根因在 `QuanpinDictionary::query_series_with_typos`：当 `segments` 末尾出现单个未完成音节时，`lattice_accepts_incomplete_segments` 要求全部完整或至少两个不完整段，于是跳过整串的 `merge_sentences`，而前缀循环只查询词典行，不保留前一步最长完整前缀的词网格整句。

## Decision

在 `QuanpinDictionary::query_series_with_typos` 中，当 `segments` 长度至少为 3、整串本身不满足 `lattice_accepts_incomplete_segments`、最后一个段不是完整音节、且去掉尾段后的前导前缀满足 `lattice_accepts_incomplete_segments` 时（`retains_complete_prefix_sentence`），在前缀循环处理 `count == segments.len() - 1` 这一组时调用 `merge_prefix_sentences`，把最长完整前缀的词网格整句合入该前缀组。

具体边界与不变量如下：

- **整段词条优先**：完整前缀组位于 `count == segments.len()` 整段查询之后，因此已有覆盖整串的词典命中（如 `ni'hao'ke'ji'q` 命中「你好科技清」）仍坐首位，完整前缀整句紧随其后；整段无词条时，完整前缀整句坐首位。
- **按键消费与读音契约**：前缀整句的 `pinyin` 与 `canonical_pinyin` 为完整前缀切分（不含未完成尾段），会话 `candidate_answers_key` 为 `false`，选中后只提交前缀整句并把未完成尾段留在预编辑中。
- **不叠加纠错整句**：`merge_prefix_sentences` 传入 `include_typos = false`，避免给前缀纠错句打上整串 `corrected_from` 导致选词错扣按键。
- **输出条数上限**：完整前缀整句将 `options.emit` 限制在首页常留名额内（长句前缀 `>= 3` 音节且开启 `sentence_alternatives` 时最多 3 条，其余最多 1 条），避免挂着整句池（`sentence_pool = 32`）且表内存在 `answers_key == true` 的整段词条或延后纠错行时把大量前缀读法铺满候选表；两音节前缀已有精确词典命中时也不会插入多余同音整句。
- **束搜索模型与解码缓存复用**：挂着 `sentence_scorer` 时，若主读法满足 `retains_complete_prefix_sentence`，`beam_model_segments` 对齐到最长完整前缀，使未完成尾音节沿用上一步束搜索模型选出的整句。同时 `lookup_sentence_decode_cache` 在栈上拼接常规长度缓存键、`segments.len() < 3` 合并 `typo_eligible` 标记，且 `include_typos == false` 时允许复用上一步 `typo_eligible = true` 的缓存路径（丢弃 `typo` 字段），逐键输入未完成尾音节时直接命中解码缓存，零额外解码且不增加热路径堆分配。

不修改 `ordering.rs` 的首页整句保留数，不修改 `lattice_accepts_incomplete_segments` 的 `incomplete >= 2` 门槛，不修改任何用户偏好默认值。

## Related decisions

对活跃笔记检索的相关结果分类如下：

- [全拼不完整音节参与长句词网格](2026-11-10-quanpin-incomplete-lattice-sentence.md)：部分重叠。保留该笔记对 `incomplete >= 2` 整串词网格的准入规则，不放宽到 `incomplete == 1`；本篇补齐单尾音节未完成时的最长完整前缀整句保留。
- [双拼未完成尾音节保持较长候选优先](2026-10-22-shuangpin-incomplete-tail-candidate-order.md)：模式对齐。双拼在该笔记中为未完成尾音节保留最长完整前缀整句与按键范围；本篇在全拼落地同类语义。
- [全拼输入末音节未完成时优先保留完整前缀](2026-12-14-quanpin-complete-prefix-before-unfinished-tail.md)：互补。该笔记在切分层避免未完成尾音节拆坏完整前缀；本篇在词典系列查询层保住该完整前缀的整句候选。
- [合法全拼打到一半时纠错读法不抢首选、不上首页](2026-11-30-quanpin-defer-corrections-of-legal-input.md)：互补。该笔记将延后纠错读法挪至第二页；本篇让首页继续展示最长完整前缀整句，两者配合无冲突。
- [整句池保留其他切分读法](../bug-fix/2026-11-06-pooled-readings-of-other-segmentations.md)：无关。不改动 `ordering.rs` 整句池首页保留 3 条整句的契约。

## Alternatives considered

- **在 `ordering.rs` 把启用整句池时的首页整句保留数 `keep` 从 3 降到 1**：PR #12318 初版方案。没有解决 #11795 录屏里单未完成尾音节时整句整批消失的真根因，且未经授权推翻既有整句池首页契约并改写回归测试，已彻底回退。
- **把 `lattice_accepts_incomplete_segments` 放宽到 `incomplete >= 1`，直接用词网格猜测末尾单声母**：改动更少，但会在每按下一个声母时凭空猜出错误末字、破坏 `whole_sentence_insert_position` 对 `zhong'guo'r` 这类带精确词条输入的站位判断，且每次按键都要冷解含未完成尾段的整句图与模型打分。
- **对所有短前缀都递归解码整句**：覆盖所有长度前缀，但显著增加每次按键的解码与查询工作量；这里只补未完成尾音节之前的最长完整前缀。

## Consequences

收益：逐键输入全拼长句时，在声母或半个音节未完成阶段不再丢失长句候选、不再闪烁退回短词；命中整段词条时整段词条仍居首位；选中完整前缀整句后只提交前缀并保留尾段继续输入；逐键命中上一步解码缓存且热查找零堆分配。

代价：冷查询一个未缓存的「完整前缀 + 未完成尾音节」输入（如粘贴或光标中间编辑）会多一次完整前缀词网格解码；逐键顺序输入通常直接命中前一步缓存。

缺口：本次通过合成词库与引擎/会话单测及全量 golden 回归验证，未在 Windows 真机或报告者环境实测，合并前后的视觉确认仍需在含修复构建上复核。

## Verification

- `cargo test -p msime-engine`（远端 macOS `macmini`，`ulimit -n 4096`）：单元测试 3352 项通过、0 项失败、59 项忽略；`golden` 31 项、`scheme_data_sets` 3 项、`session_threads` 3 项全部通过。新增 `quanpin::dictionary::incomplete_tail_sentence_tests` 5 项回归，覆盖逐键未完成尾音节（单声母、双字母声母、半个带元音音节、冷/热缓存、手动分隔符、关闭词网格）、整段词条优先、整句池上限与束搜索模型解码复用、两音节前缀去噪及会话选词保留尾字母。原有分配回归 `typing_at_a_caret_reuses_the_editing_text_length` 保持 164 次分配，`cached_duplicate_sentences_do_not_copy_discarded_paths` 收紧至 0 次堆分配。
- `cargo clippy -p msime-engine --all-targets -- -D warnings`：通过。
- `cargo fmt -p msime-engine --check`：通过。
- `cargo test -p msime-input-runtime -- sentence_pool`：10 项通过。
- `pnpm run verify-notes`、`git diff --check`：通过。
- 未在 Windows 真机或报告者环境实测，属于引擎与会话级验证。
