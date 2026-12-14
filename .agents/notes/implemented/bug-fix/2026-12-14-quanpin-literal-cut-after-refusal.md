# Agent Note: 拒绝全拼纠错后保留完整字面切分

Status: implemented

## Problem

#12277 报告 `gongan` 显示为 `gon'gan` 并丢失「公安」。当前全拼在用户原样上屏、拒绝过 `gong'gan` 这一别名读法后，用最少音节数重新切分。两段读法同为最少时，这条路径取较短的首段，选出只有前缀的 `gon'gan`，合法的 `gong'an` 整词随之丢失。

## Decision

`CutMode::Greedy` 先使用现有最少音节算法寻找完整字面切分。输入还有未完成的音节时，回到原先允许前缀的算法。两次都按用户输入的撇号分段，并沿用等长路径的原排序。这个模式由全拼的纠错抑制路径使用。

## Alternatives considered

在词典里扩大[合法备选切分](2026-10-20-quanpin-alternative-series.md)的入口，可以让旧切分继续参与候选查询，也能补查「公安」。然而预编辑仍会显示 `gon'gan`，与用户已经输完的读音不符；词典的备选查询还会覆盖触发条件以外的输入。

## Consequences

拒绝 `gong'gan` 后，`gongan` 用 `gong'an` 查询和显示，手动输入 `gon'gan` 时边界仍由用户指定。没有完整读法的串会多一次完整性切分，再继续走原来的前缀回退。[合法全拼纠错候选的排序](2026-11-30-quanpin-defer-corrections-of-legal-input.md)由系列查询负责。

## Verification

切分回归覆盖完整读法、手动撇号、多条完整读法和无法完整切分的输入。会话回归用合成词库覆盖纠错候选、原样上屏、拒绝记录、再次输入和整词提交。
