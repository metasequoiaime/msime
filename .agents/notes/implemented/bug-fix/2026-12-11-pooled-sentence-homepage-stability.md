# Agent Note: 整句池只在首页保留首条长句读法

Status: implemented

## Problem

Windows issue #11795 报告逐键整句模型和神经网络生成的长句在候选窗中持续闪烁。逐键打分器启用整句池后，引擎会把多条同一整句的读法放在候选前部，运行时随后把长句的前三条连续安放到首页。每个按键都会重新生成和重排这组近重复的长句，词库词也会被挤出首页。

## Decision

`runner_up_order_pinned` 在全拼或五笔混输且整句池超过默认路径数时，只在首页保留首条整句读法。其余读法仍保留在候选列表中，并在候选表尾按原顺序提供翻页选择。没有整句池时继续保留长句前三条的既有规则，双拼和键位网格不改变。

## Alternatives considered

- **继续保留三条读法。** 这是现状，模型的备选更早可见，但重复长句会持续占据首页并造成报告中的候选窗闪烁。
- **从候选列表删除多余读法。** 这样可以完全稳定首页，但会丢失模型未选中的候选，用户无法翻页选择，因此只调整座位，不删除行。
- **让所有整句读法都沉到列表末尾。** 这会把首条模型读法也移出首页，降低长句模型的可达性，因此保留首条在原位置。

## Consequences

整句池启用时首页只展示一条长句读法，给词库词和其他候选留下稳定座位，降低逐键重排造成的整句列表闪动。额外读法仍在完整候选列表中可选。没有整句池的默认候选顺序和其他输入方案保持不变。

## Verification

- `cargo test -p msime-engine ordering::tests::long_sentences_keep_three_readings_after_the_first`。
- `cargo test -p msime-engine ordering::tests::pooled_long_sentences_keep_only_the_first_reading`。
- `cargo test -p msime-input-runtime sentence_pool`。
- `cargo test -p msime-engine` 的 3402 项测试中有 1 项已有失败 `session::tests::quanpin_all_autocorrect_off_does_not_use_truncated_final_aliases`，与本次候选排序改动无关；其余测试通过。
