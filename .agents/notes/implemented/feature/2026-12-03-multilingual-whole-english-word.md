# Agent Note: 混输里英文整词跨音节边界，以及混合行领先时的英文段候选

Status: implemented

## Problem

两个从真机反馈里来的现象，根因都在混输的英文段：

1. **`docker容器` 出不来 `docker`。** 英文边的旧规则要求两端都落在拼音音节边界上（`multilingual/dictionaries.rs`，注释原话「`aim` 不许吃掉 `mo` 的 `m`，`dock` 不许吃掉 `er`」）。`dockerrongqi` 的音节切分在 `dock|er` 之间，`er` 是合法拼音，于是英文边最长只到 `dock`，混合行是「dock而容器」，词典里明明有 `docker`（`sources/english/google-word-counts.txt`、`rime-ice-en.txt`）整词一次也出不来。旧规则挡住的是「半截词」，但代价是把整词也一起挡了。
2. **`GitHub的流水线又失败了` 的候选里没有 `GitHub`。** 混合行已经领先时（`english_leads`），`insert_multilingual_row` 跳过「开头英文段单独成行」那一段：因为那一行本来就以同一个词开头，再给一行被当成重复。结果是候选里只有整句「GitHub的流水线又失败了」，想只上屏 `GitHub` 的人没有入口。

## Decision

**英文边的边界判定放宽为两种之一**：两端都在音节边界上，或者这一段正好是英文词典从它开头起能匹配到的**最长**词（`english_edge_accepted`）。`docker` 是 `docker` 开头的最长命中，放行；`do`、`doc` 后面还有更长的命中，不是最长，仍旧被挡——挡住了「多出一串半截前缀」这种噪音。整串切不出音节时照旧不加限制。

最长判断只看后面 `MAX_ENGLISH_WORD_BYTES`（24 字节）以内还有没有更长的命中，不扫到整串末尾：英文词最长二十多个字母，再往后只可能是中文部分的编码。调用点先查 `query_exact`，命中之后才做这个判断，所以多出来的查询只发生在「英文词典命中但不在边界」的跨度上，数量很少。

**混合行领先时也补一条英文段候选，排在混合行后面**（`candidates.rs` 的 `insert_multilingual_row`）。整句仍是首选、空格上屏的行为不变；想只上屏这个英文词的人往下点一格。混合行本来就在列表里时，英文行紧跟在它后面（`mixed_index + 1`），不插到列表最前面顶掉首选。中文段在左的英文段仍然不单独成行：上屏只能从当前串开头消耗。

## Alternatives considered

- **无条件去掉边界限制**：`do`、`doc`、`docke` 这些所有能查到的半截前缀都会变成候选，`docker容器` 的第一页会被半截词占满；试过一次，`session_multilingual_selection_finishes_without_writing_a_cross_language_phrase` 因为候选索引位移、整句首选被英文词挤掉而变红。
- **只放宽「整串切不出音节」那一种**（已有行为）：对 `dockerrongqi` 这种能切出音节的串没用，正是这次要修的情况。
- **在词库里把 `docker` 这类词加进 `custom/english.txt`**：只解决个别词，下一次换个技术词又会复现；而且 `docker` 本来就在英文词库里，问题不在数据。
- **混合行领先时不补英文段，改成把混合行拆成两段让用户分段点选**：要改选择语义和上屏规则，牵连比这个需求大得多。
- **英文段候选排在混合行前面**：等于把首选换成英文词，空格上屏从整句退化成单个词，是明确的行为倒退。

## Consequences

- `docker容器`、`AI模式` 这类「英文整词 + 中文」的输入，混合行里的英文段是完整词；`docker容器` 的候选里另有 `docker` 一条，点它只上屏这个词。
- `GitHub的流水线又失败了` 的候选里，整句之后多一条 `GitHub`。
- 半截前缀（`do`、`doc`）仍然不会出现；`dock的` 这种「后面接不上英文词」的输入里 `dock` 仍是整段，行为不变。
- 混输解码每个输入变化多出少量词典查询：只在英文词典命中、且该跨度不在音节边界上时，向后再看最多 24 字节。
- 整句首选、空格上屏、候选序号的含义都不变，只是候选列表里多一行。

## Verification

- `crates/engine/src/multilingual/dictionary_tests.rs` 新增 `session_multilingual_keeps_a_whole_english_word_that_crosses_a_syllable_boundary`：`aimo`（切分 `ai|mo`，`aim` 越过 `m`）在英文词典里有 `aim` 时组成混合路径 `aim哦`，英文段是 `aim`。
- 既有的 `english_edges_stop_at_syllable_boundaries`（`aimoshideshurufa` 的英文段仍是 `ai`，`AI` 不是最长前缀的替身）、`unsegmentable_input_still_lets_english_cross_syllables`（`dockershang` 仍是 `docker`）、`session_multilingual_selection_finishes_without_writing_a_cross_language_phrase`（整句首选与索引不变）、`session_multilingual_keeps_a_complete_chinese_candidate_before_the_mixed_alternative` 全部通过。
- 本机跑 `CARGO_NET_GIT_FETCH_WITH_CLI=true cargo test -p msime-engine --lib`；iOS 上的效果（候选条里出现 `docker`、`GitHub`）靠 fork CI 出的 IPA 真机确认。
