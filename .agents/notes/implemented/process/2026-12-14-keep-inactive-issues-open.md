# Agent Note: 无活动的 issue 保持开放

Status: implemented

## Problem

`stale.yml` 在 issue 无活动 60 天后发出提醒，14 天后可将其标为 `not_planned` 并关闭。报告者在 [#11788](https://github.com/metasequoiaime/msime/issues/11788) 描述了看到关闭后更新版本，问题仍然存在的经历。最后一次活动时间无法说明问题是否已经修复。

## Decision

`actions/stale` 的 issue 标记和关闭计时器都设为 `-1`，关闭 issue 更新后自动移除 `stale` 标签的行为，并删除 issue 的提醒和关闭文案。单独禁用关闭计时器可以保护已带 `stale` 标签的 issue。PR 仍在 30 天无活动后收到提醒，再过 14 天才可关闭，继续豁免草稿、已指派和带指定标签的 PR。

## Alternatives considered

- 只延长 issue 关闭期限。报告者可以有更多时间回复，但仍有可能在修复交付前因为沉默而被关闭。
- 只对确认修复的 issue 启用过期关闭。这样的自动化可以减少人工收尾；本仓库已有 [通过关联 PR 关闭 issue 的机制](2026-10-11-one-issue-one-pr.md)，增加另一套修复状态会增加标记和同步工作。

## Consequences

未解决的报告可以继续跟踪，积压由维护者或实际修复的关联 PR 收尾。此前已经关闭的 issue 仍需逐个根据证据判定是否重开。

## Verification

用 `actionlint` 检查工作流配置，并核对固定版本的 `actions/stale` 中 issue 和 PR 的计时器优先级及已标记 issue 的更新路径。验证无需调用仓库写 API。
