# Agent Note: 整句联想可优先稳定候选顺序

Status: implemented

## Problem

[macOS 的停顿重解](../bug-fix/2026-11-16-macos-keystroke-reranker-at-pause.md)让字母键避开模型推理，但用户准备选词时首选可能改变。[鸿蒙](2026-11-04-harmony-pause-rerank.md)和 Android 在模型超过设备逐键预算时也会延后评分。

## Decision

共享偏好 `sentence_association.prefer_stable_candidates` 默认关闭，关闭时省略该键。通过[配置文件或 CLI](../../../../docs/preferences-cli.md)启用，界面保持原样。

宿主仍声明是否支持停顿重解。开启偏好后，host-api 为增强模型选择现有的逐键路径。建会话、偏好更新和资源刷新使用同一规则。改变调度时复用后台加载机制，在输入空闲时切换，关闭后恢复宿主原有策略。

## Alternatives considered

- 只在 macOS 提供开关能限定影响范围，但另外两个宿主也有同样的换序问题。按宿主能力决定是否生效，避免新增平台分支。
- 菜单开关便于快速试用，但这项性能偏好通常只设置一次，已有配置工具能修改它。

## Consequences

开启后逐键推理可能增加输入延迟。模型一页自测超过逐键上限时不挂载，可能降低准确率。偏好随整句联想设置同步，在性能较低的设备上也会生效。独立的桌面落定模型与云候选仍能更新候选列表。
