# Agent Note: 皮肤包作者指南

Status: implemented

## Problem

Issue #12315 同时询问 Android 正式版时间表、`skin.toml` 第三方规范、投稿入口、导入方式和 AI 皮肤导出。仓库已有候选窗口皮肤的共享解析器、桌面社区发布和 MCP 工具，但 Android 的触屏键盘皮肤使用另一种 JSON 设计格式；没有一份中文作者文档把这些边界说明清楚。

## Decision

新增 `docs/skin-packages.md`，只记录当前代码已经实现的候选窗口 `skin.toml` 包结构、schema v1/v2 的主要边界、桌面皮肤目录放置与沙箱宿主（iOS / HarmonyOS 2in1）文件夹导入、桌面社区发布限制、MCP 复用路径，以及 Android 候选窗口皮肤和触屏键盘皮肤的区别。文档明确指出 Android 0.9.0 没有 `skin.toml` 候选窗口皮肤的导入或发布入口，也不为 Android 正式版时间表、第三方审核 SLA 或未来开放渠道作承诺。

## Alternatives considered

- 只在 issue 中回答：无法给已有作者复用和导入路径，且容易继续把两种皮肤格式混为一谈。
- 把 `skin.toml` 宣布为跨平台稳定公共 API，并承诺 Android 投稿入口：现有 Android 宿主和服务端没有这些能力，提前作出承诺会把未审批的产品决定写进公开契约，因此不采用。

## Consequences

作者现在能从仓库文档找到可运行的目录结构、关键校验上限和桌面投稿路径，也能看到 Android 当前的明确限制。完整字段仍以共享解析器和 Windows 对齐文档为准；新增字段或开放 Android 入口时必须同步更新本指南，并重新评估是否需要新的产品决策和设备验收。文档不改变运行时代码、发布流程或默认值。
