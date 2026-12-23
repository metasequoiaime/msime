# Agent Note: 读不通的输入在简拼尾巴前也纠邻键

Status: implemented

## Problem

#12277 报告 `dhis`、`sgis`（事实）、`xhif`（吃饭）、`vunz`（存在）一个候选也没有。整串先按完整音节纠错，末尾的 `s`、`f`、`z` 不是完整音节，搜不到；退到去掉尾巴的前段时，邻键纠错是故意关掉的，因为它误判面最宽。于是前段 `dhi`、`xhi`、`vun` 也纠不了。这几个串按字面又读不成任何拼音，结果是空的候选栏。

同一条报告里的多数其他例子在当前 main 上已经有候选，本次不涉及。

## Decision

- `series::correction_cuts` 先照旧用不含邻键的类型纠前段。搜不到，且整串按字面一种切法也没有（`unreadable`）、用户又开着邻键纠错时，前段再带邻键纠一次。
- `SeriesResolution::unreadable_input` 记下这种情况。`d` 同时挨着 `s` 和 `c`，`dhi` 的 `chi` 与 `shi` 成本相同；备选读法原来只按完整音节精确查词，带尾巴的 `shi's` 查不到行，只会出先找到的 `chi's`。这时用 `merge_alternative_tails` 按简拼级联查出各备选的行，再和主读法按词频合并。
- 合并到主读法那一段从 `merge_alternative_full` 拆成 `merge_into_primary_page`，两处共用，原有调用的行为不变。

## Alternatives considered

- **前段一律允许邻键** — 改动最小，但 `shng`、`hauzh` 这类读得通的输入会混进更多猜测，正是原来关掉它要防的。
- **备选的简拼尾巴对所有纠错输入都查** — 会改变 `hauzh` 等现有输入的候选顺序，每次多查几遍库，这条报告不需要。
- **把 `iq`、`au` 这类也猜出来** — 它们不是错一个相邻键能解释的，要放宽纠错距离，误判代价大，留给报告者确认期望。

## Consequences

- **收益**：按字面读不通、错一个相邻键、末尾带一两个字母简拼的输入有了候选，并带纠错标记。
- **代价**：这类输入在两次搜索都失败后多搜一次前段，备选读法各多查一次简拼级联。读得通的输入不进这条路。
- **未覆盖**：关掉邻键纠错时照旧没有候选；报告里错两处以上的例子不处理。

## Verification

- 单测 `an_unreadable_input_corrects_a_neighbor_typo_before_a_jianpin_tail`：四个串给出期望读法，不开邻键时不猜，`shng` 不受影响。
- 会话测试 `a_neighbor_typo_before_a_jianpin_tail_still_has_candidates`：期望词在首位，带纠错来源，选中后吃掉全部按键；`dhis` 同时有「吃上」竞争。
- 正式词库的前后对照见 PR。
