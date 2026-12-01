# Agent Note: 合法全拼打到一半时纠错读法不抢首选、不上首页

Status: implemented

## Problem

#11772：Windows 全拼、乱序 / 邻键 / 漏字纠错都开着，打「我在使用搜狗」，打到 `wozaishiyongsougo`（「狗」只打了 `go`）时首页整页变成带 `*` 的「我在使用高过」，分组被拆成 `yon|gso|ugo`，再打一个 `u` 又恢复。打「……能够被」时打到 `nenggoube`（「被」还差 `i`）同样被改读。

这两串都是正在打的合法全拼：前面是完整音节，末尾只有一个还没打完的音节（`go`、`be`）。`quanpin::series::resolve_series_query` 的两道门只认「整串全是完整音节」（`has_only_complete_pinyin_segments`）和「完整音节后跟一个辅音或 zh/ch/sh 尾巴」（`looks_like_syllable_with_jianpin_tail`）是没打错，末尾是 `go`、`be` 这种带元音的半个音节时两道门都不拦，`autocorrect_cut_kbest` 在整串上找到改读（wo'zai'shi'yong'gao'guo、neng'o'bu'e），`corrected_input` 为真，纠错读法成了查询主键，字面读法只作兜底接在后面。真实词库里纠错整句通常胜过字面前缀行，于是首页整页是纠错读法。

维护者在 issue 里定下这次只做纠错降位：输入存在合法全拼切分时，纠错展开出的切分不能拿首选，也不能上首页，可以出现在后面。增量锁定已确认前缀（不再每键重切整串）另行处理，这次不做。

## Decision

`pinyin::segment::reads_as_full_pinyin_while_typing` 判断整串是不是一段正在打的合法全拼：不含 `'`，前面全是完整音节（`is_complete_pinyin_input`），末尾至多跟一个是某个音节前缀的片段（最长五个字母），前段为空也算（单独的 `zho`、`sh`）。整串全是完整音节时同样为真。

`resolve_series_query` 照旧在原来的门后面跑 k-best 搜索（含去掉一两个字母简拼尾巴后的重试，抽成 `correction_cuts`）。搜到读法时：

- 输入不是合法全拼：和以前一样，`corrected_input` 为真，主读法当主键，同成本读法进 `alternative_corrected_cuts`，更贵的进 `costlier_corrected_cuts`。
- 输入是合法全拼：`corrected_input` 为假，主键和缓存键都是字面切分，全部读法按原来的先后记进新字段 `SeriesResolution::deferred_corrected_cuts`，不进按词频竞争的备选。

`QuanpinDictionary::query_exact_projected` 在不纠错的分支里查完字面读法和备选切分后，再逐条查 `deferred_corrected_cuts` 并用 `append_unique_words` 接在后面。这些读法也并进纠错标记用的切分表，候选照旧带 `corrected_from`；`alternative_segmentations` 把它们记成已见，避免同一条读法又进竞争层（已见表容量随之从 8 + 32 扩到 9 + 32）。

`QuanpinDictionary::query` 在纠错标记之后，如果这次查询有延后的纠错读法（`corrected_rows_deferred`），用 `defer_corrected_rows` 把带标记的行整组挪到第二页开头：首页行数取宿主的每页候选数（`first_page_rows`），字面行不够一页时接在全部字面行后面；两组内部先后不变。这一步放在标记之后、模糊音合并之后，因为开着模糊音时 `merge_series_by_coverage` 按匹配字母数重排，纠错读法的匹配码（wo'zai'shi'yong'gao'guo 十八个字母）比字面读法长，会被排回首位。

### 范围

- 改的是 `resolve_series_query` 改写整串读法这一条路。整串读不成合法全拼（`sahng`、`gau`、`hauzh`、`wiaini`、`iandu`、`wozaisihyong` 这类）时纠错照旧当主读法，带标记坐首位。
- 词网格的纠错整句（`quanpin::typo_edges`，[打错后仍是合法拼音的全拼输入出纠错整句](2026-11-13-quanpin-legal-typo-sentence.md) 和 [全拼字母级纠错与重排提升门槛](2026-11-14-quanpin-letter-edits-and-rerank-margin.md)）不动。它只在整串全是完整音节时出，按评测定的分差门槛坐首位或第二位；末尾还有半个音节时词网格不接受这种切分（`lattice_accepts_incomplete_segments` 要求至少两个不完整音节），本 issue 的两串不经过它。
- 切分别名层不动：`cut_pinyin_by_mode(CutMode::Correction)` 的别名表不看纠错开关，`dain` 的主切分是别名读法 `dian`（字面 `dai'n` 是合法全拼），打「带你」时打到 `dain` 首选是带标记的「点」。这同样是合法全拼被纠错读法拿走首选，但它在纠错开关之外、改的是方案层送来的切分（预编辑显示、辅助码基础读音都用它），没有放进这次。

## Alternatives considered

- **把门放宽，合法全拼输入完全不纠错**（在 `looks_like_syllable_with_jianpin_tail` 里把带元音的半个音节尾巴也算成没打错）：改动最小，和现有「完整音节后跟一个辅音」的门是同一个思路，`wozaishiyongsougo` 立刻干净。没有采用：维护者要求纠错读法留在后面；末尾半个音节前面真打错了的输入（字面读法读得通但不是用户要的）从此一条改正都看不到。
- **纠错读法接在全部字面候选后面，不挪到第二页开头**：规则最简单，字面行一条不让。没有采用：真实词库里字面读法的前缀行（`wo` 的单字、`wo'zai` 的词）有几十上百条，纠错读法排在它们后面等于看不到，和「可以出现在后面」的要求不符。第二页开头翻一页就能看到，首页和首选仍归字面读法。
- **增量锁定已确认前缀**：issue 里 triage 给的根治方案，新的输入等于旧输入加尾部字符时只重切最后一个音节。维护者决定这次不做，留到后面单独处理；它会改变 `fangan` 这类歧义串的切法，是另一项产品可见的变化。
- **纠错整句也按这条规则降位**：维护者的说法是「纠错展开出的切分」，纠错整句也是一种改读。没有采用：它只在整串全是完整音节时出，坐首位和第二位的门槛是 11-13、11-14 两篇笔记按合成打错集评测定的，降位等于推翻那两次决定，需要维护者另行确认；本 issue 的复现串也不走这条路。

## Consequences

收益：合法全拼打到一半时首选和首页都是字面读法，`wozaishiyongsougo` 不再被改读成「我在使用高过」、分组不再被拆开，`nenggoube` 不再被改读；纠错读法仍在第二页开头、带 `*` 标记，真打错了的用户翻一页能选到。整串读不成合法全拼时行为不变。

代价：末尾半个音节前面真的打错、字面读法又读得通的输入，改正从首页挪到了第二页，要多翻一页。字面候选不够一页时纠错读法仍会出现在首页（接在全部字面行后面），这是「不能空出座位」的必然结果。

缺口：

- 只在引擎词典层排序。词典之后的重排器：任何一行带纠错标记时 `ordering::any_corrected_key` 对全拼撤掉词典首选的豁免，重排器（默认关）在前几行里比模型分；延后的纠错行在第二页，不在它比较的范围里，但没有专门的测试钉住。
- 别名层（`dain` → `dian`）和纠错整句不在这次范围里，见上文「范围」。
- 增量锁定前缀没做，issue 里「新字起头导致前文被改读」（水杉 → 谁山）、「被 → 贝尔」之外的词网格重排、简拼片段被当成独立词等现象不由这次改动解决。

## Verification

- `cargo test -p msime-engine`（在远端编译机上跑）：新增 `pinyin::segment` 的 `full_pinyin_being_typed_allows_one_unfinished_last_syllable`，`quanpin::series` 的 `resolution_defers_corrections_of_full_pinyin_being_typed`，`quanpin::dictionary` 的 `corrections_of_full_pinyin_being_typed_stay_off_the_first_page`（报告者的 `wozaishiyongsougo`、`nenggoube`，模糊音开关两种情况下首页无纠错行、纠错整组在第二页开头并带标记；打完 `wozaishiyongsougou` 无纠错；纠错关掉时纠错读法不出现）和 `corrections_still_lead_input_that_is_not_full_pinyin`（`wozaisihyong` 仍由带标记的「我在使用」打头）。后两条 `series` 和 `dictionary` 的用例在去掉降位分支时失败。原有的纠错用例（`autocorrect_switch_matrix`、`autocorrect_marking`、`a_two_letter_typo_without_a_reading_is_corrected`、#9903 的简拼用例、纠错整句用例）全部照旧通过。
- `cargo test -p msime-input-runtime -p msime-engine-capi -p msime-engine-wasm`、`cargo clippy -p msime-engine --all-targets -- -D warnings`、`cargo fmt -p msime-engine --check`。
- 没有在 Windows 或其他平台的系统输入法里装包验收。

## 历史笔记检索

检索了「resolve_series_query」「looks_like_syllable_with_jianpin_tail」「纠错整句」「合法全拼」。[全辅音简拼排在全拼纠错前面](2026-10-29-quanpin-jianpin-over-autocorrect.md)持有纠错分支里字面简拼词排前、纠错保首页最后一个座位的规则，只作用于全辅音输入，与本篇的合法全拼输入不重叠，互链不改。[打错后仍是合法拼音的全拼输入出纠错整句](2026-11-13-quanpin-legal-typo-sentence.md)在备选里否掉了「放开 `resolve_series_query` 的门」，理由是那会把打对的输入改写；本篇没有放开门，反而把门后面合法全拼输入的改写降到第二页，与那条理由一致，部分重叠，互链。[全拼字母级纠错与重排提升门槛](2026-11-14-quanpin-letter-edits-and-rerank-margin.md)持有纠错整句的座位和重排规则，本篇不动，互链。[全拼纠错候选按原始按键推进](2026-10-12-quanpin-correction-consumption.md)管纠错候选上屏时推进几个按键，与排序无关。
