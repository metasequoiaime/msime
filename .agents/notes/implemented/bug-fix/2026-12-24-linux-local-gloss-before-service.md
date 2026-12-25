# Agent Note: Linux 本机词典释义不等停键和翻译服务

Status: implemented

## Problem

[本机词典释义不等翻译服务](2026-12-23-local-gloss-before-translation-service.md) 修了 Windows 上「英文释义比旧版慢很多」（#12550），Linux 两个宿主还是原来的做法：

- IBus 和 Fcitx5 都要等停键 500 ms 才查，只读本机词典的释义也一样。边打字边看候选时一直没有释义。
- 问翻译服务的请求同一时刻只有一个。上一页还没答完时，新的一页连本机词典也不查；IBus 等它答完后还要再等 500 ms。

## Decision

- 新的一页一出来就查本机词典并画出释义；要问的翻译服务照旧等停键 500 ms。
- 这一份另占一个任务，和问服务的那条互不等待。问服务的流程没有改。
- 查什么由 `local_gloss_query`（`CandidateTranslationScope.h`）决定，规则与 Windows 的 `offline_gloss_query` 相同：有 `gloss_query` 就是它，否则是去掉全部服务的查询。/fy 和译成别的语言的本地模型不查。
- 又打了字、换了会话或偏好时，查到的结果丢掉。问服务的那条开始查同一页之后也丢掉：它自己先查词典，晚到的释义不能盖掉服务的译文。
- Fcitx5 的结果靠轮询收取，这个任务在跑时改为 20 ms 看一次，平时仍是 250 ms。

## Alternatives considered

- **把 500 ms 整体改短或取消**：翻译服务的请求会随打字成倍增加。
- **在原来那条任务里分两步**：改动更集中，但它在等服务时占着唯一的位置，新的一页仍然查不了词典。

## Consequences

- 停键 500 ms 后，问服务的那条会再查一次同一页的词典，内容相同，多一次本机读取和重画。
- 连续打字时每个新页查一次本机词典。IBus 同一时刻只查一份，查完发现已经换页就查最新的一页。
- Fcitx5 的新页要等到下一拍轮询才开始查，最多 250 ms。

## Verification

- `candidate_translation_policy.cpp` 覆盖 `local_gloss_query` 的各种情况，`fcitx5_contract.py` 核对两个宿主的接线。
- 两个宿主的源文件用 Ubuntu 24.04 的 IBus、Fcitx5 开发包做过语法检查。没有链接，没有在真实桌面会话里验收。
