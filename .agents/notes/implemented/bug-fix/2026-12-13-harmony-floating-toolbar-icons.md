# Agent Note: HarmonyOS 悬浮工具栏使用固定线条图标

Status: implemented

## Problem

HarmonyOS 0.4.0 的悬浮工具栏把屏幕键盘、语音和设置按钮交给 `Text` 绘制，按钮内容分别是 `⌨`、`🎙` 和 `⚙`。系统字体会把这些字符按 emoji 或平台字形渲染，导致图标出现键盘位图、彩色麦克风和灰色齿轮，和同一工具栏的文字按钮及触屏工具栏视觉不一致。

## Decision

`FloatingToolbar` 的三个动作按钮使用 `KeyboardIconPaths` 中的固定路径，通过 `KeyboardLineIcon` 以单色线条绘制。屏幕键盘使用 `FLOATING`，语音使用 `VOICE`，设置使用 `SETTINGS`。输入模式、标点、全半角和简繁按钮继续保留状态文字。图标颜色仍取当前工具栏皮肤，点击、悬停、字号和缩放由原有按钮容器继续控制。

## Alternatives considered

直接替换为另一组 Unicode 符号改动最小，但仍受 HarmonyOS 字体和 emoji 选择影响，不能保证不同设备显示一致。为三个按钮各放一张位图可以固定外观，但会增加资源、缩放和主题适配路径，且与已有的 Harmony 线条图标组件重复。

## Consequences

悬浮工具栏的三个动作图标在不同 HarmonyOS 字体环境下保持单色、统一的线条外观。新增图标策略测试覆盖三项路径映射和状态文字回退。当前机器没有 HarmonyOS SDK、HAP 签名设备或安装包，因此 ArkTS 编译、真机显示和报告者环境复验仍需在 Draft PR 中完成。
