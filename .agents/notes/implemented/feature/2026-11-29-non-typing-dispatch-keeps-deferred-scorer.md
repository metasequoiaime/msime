# Agent Note: 停顿重解解完后，不改输入串的派发留着模型

Status: implemented

## Problem

#11819 的第二条。跑不进逐键预算的设备上，逐键模型延后到停顿（`Runtime::set_deferred_scorer`）：按键时不挂，停顿时 `settle_deferred_scorer` 挂上它重解，解完后留在按键的位置上，等「下一次派发」再摘（`unmount_deferred_scorer`）。原来的「下一次派发」是 `Runtime::dispatch` 一进门就摘，不看是什么动作。

摘下模型会换掉引擎的整句打分器，全拼词典随之清掉按模型解出的整句缓存（`series_cache`、`sentence_decode_cache`），运行时的逐键重排也没了。于是在停顿之后做的、并不改输入串的操作，都把候选退回没有模型的顺序：

- 九键、14 键在读音行选读音（`ChooseNineKeySpelling`）：选完重解时已经没有模型，首选从模型挑的词换回词频最高的那个，下一次停顿才又换回来，用户看到首选和次选来回换。
- 移动高亮、翻页之后，晚到的云、AI 回包找不到模型排好的那一张列表（缓存已清），`apply_online_candidate` 插不进去，在线行丢掉。

## Decision

摘不摘由动作本身决定（`runtime.rs` 的 `keeps_settled_deferred_scorer`），判断放在 `dispatch_action` 里快捷键换算之后，所以横排首选上的 → 按「下一候选」算，Home 按回到首选还是移光标算。

- **留着模型**：`ChooseNineKeySpelling`、`SetNineKeyFilter`、`NextPage`、`PreviousPage`、`NextCandidate`、`PreviousCandidate`、`FirstCandidate`、`LastCandidate`、`PinCandidate`、`RemoveCandidate`、`FixCandidatePosition`、`ClearCandidatePosition`。它们不改输入串、不上屏：要么不重解（移动高亮），要么重解的还是同一串输入（选读音、筛选、维护候选），打过的分在引擎的备忘里（`beam_model_memo` 只在换成另一个模型时清），模型时间花得很少。
- **摘下模型**：其余全部，包括打字、退格、移动光标、滑行、网格辅助码、选词上屏、结束组字和标点。按键上不跑模型是挂延后模型的原因；上屏后剩下的组字和下一段输入一样要重新打分，交给下一次停顿。
- 留着模型时再停顿，`settle_deferred_scorer` 见 `reranker` 已挂着，直接回 `Done { moved: false }`，不换代：候选已经是模型排的。
- 代价上限：九键的模型顺序来自运行时的逐键重排（九键引擎不走全拼束搜索，不用整句打分器），选读音后重排一次首页，与停顿重解最后那一步相同；26 键的维护动作重解同一串输入，打分都命中备忘。

## Alternatives considered

- **只放过 `ChooseNineKeySpelling`。** issue 只点了它，改动最小。不用：移动高亮、翻页之后摘模型同样清掉整句缓存，晚到的在线行插不进去（回归测试复现了这一条），而这类动作比选读音更常见；置顶、删词、固定位置重解同一串输入，与选读音同理。按「改不改输入串、上不上屏」分界，而不是逐个点名症状。
- **摘下模型，但在选读音之后同步做完一次停顿重解。** 能保证模型顺序，但把整段组字的模型计算搬到这次点击上；九键的顺序来自逐键重排，留着模型就够了，重解反而多做。
- **选词上屏也留着模型。** 上屏后剩下的组字（整句里只选了前一段）要按新上文重新打分，备忘大多不命中，在慢设备上等于在按键上跑模型，正是延后要避免的。所以上屏照旧摘下。

## Consequences

- 停顿之后选读音、移动高亮、翻页、置顶删词，候选都保持模型的顺序，晚到的云、AI 行照旧插进模型排好的列表。
- 留着模型的派发如果重解，模型时间花在这次派发上；对选读音和维护动作是一次逐键重排或命中备忘的重解，没有在慢设备上单独测过耗时。
- 宿主接口不变：派发的回复照旧带 `view`，宿主不需要改。
- 回归：`crates/input-runtime/src/tests/deferred_scorer.rs` 的 `choosing_a_nine_key_spelling_after_the_pause_keeps_the_model_order`（九键停顿后首选是模型挑的 `她说`，选读音 `ta` 后仍是它，再停顿不换代，退格后模型回到延后的位置）和 `moving_the_highlight_after_the_pause_keeps_the_model_order`（停顿后移动高亮、翻页，晚到的云行插进模型排好的列表，首选仍是 `它朔`，打字后模型不再被调用）。撤掉修复时两条都失败：前者选完首选是 `他说`，后者 `apply_online_candidate` 返回假。
- 部分取代[鸿蒙与安卓的停顿重解](2026-11-04-harmony-pause-rerank.md)里「到下一次派发才摘下」的说法，那篇已就地改成按动作区分。#11819 其余几条见[候选身份与晚到结果规则](../../proposed/feature/2026-11-27-candidate-identity-late-results.md)。
