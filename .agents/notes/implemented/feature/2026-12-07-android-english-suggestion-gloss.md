# Agent Note: Android 独立英文建议显示中文释义

Status: implemented

## Problem

Android 独立英文模式的建议候选由 `EnglishSuggestionModel` 单独查询和绘制。它没有经过普通候选的 `candidateTranslation` 渲染路径，因此用户打开「离线释义」后，中文九键能显示英文释义，独立英文模式的 `have`、`home` 等建议却只有英文词和可选音标。

## Decision

独立英文建议复用已有 `candidate_english_gloss` 开关和 `CandidateGlossLookup`，按 Engine 的英文词典来源编号查询随包英文释义。查询结果只存在于当前建议列表，候选按钮的第二行先画中文释义，再接已有音标。没有资源、没有释义或查询失败时保留原来的英文建议，不阻塞输入，也不改变默认值或在线翻译设置。

## Alternatives considered

- 把独立英文建议重新接入 Engine 普通候选渲染。这样会改变独立英文模式现有的纠错、补全和选择路径，无法复用当前 `EnglishSuggestionModel` 的边界，因此不采用。
- 增加独立英文释义开关。现有「离线释义」已经表达这项能力，新增开关会制造两套偏好和跨平台语义，因此不采用。

## Consequences

英文建议在本地英文释义词库命中时多显示一行中文释义，开启音标时与音标共用第二行。查询沿用现有释义缓存和来源过滤，候选点击仍只上屏英文词。建议释义查询发生在英文建议结果回主线程时，词库不可用时静默回退到原来的候选显示。

验证覆盖纯 Java 的候选来源和释义排版 smoke。Android host 编译、模拟器和截图验收交由 PR 的 Android 检查，当前环境未执行设备验收。
