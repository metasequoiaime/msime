# Agent Note: Windows 普通最大化窗口保留打字音效

Status: implemented

## Problem

#12307 报告 Windows 分屏时按键音消失。隔离 Windows 上，半屏矩形没有命中全屏判定。另一个可复现的边界是任务栏没有占位时，普通最大化窗口也能覆盖整个显示器，导致输入会话按全屏状态关闭按键音、上屏音和背景音乐。

## Decision

Windows 在音效应静音的判断里检查覆盖整块屏幕的窗口。窗口样式同时有 `WS_CAPTION` 和 `WS_MAXIMIZE` 时按普通最大化处理。打字会话和统计里程碑沿用同一个判断。工具栏及打字特效的窗口分类继续使用原几何函数。安全字段和真实无标题栏全屏的音频规则沿用[桌面生命周期核心](../architecture/2026-10-11-desktop-lifecycle-core.md)。

## Alternatives considered

- 只用工作区几何判定。可以复用现有的两个矩形，但工作区和整块显示器重合时无法分辨有标题栏的最大化窗口。
- 排除全部最大化窗口。可以少读一个样式条件，但使用最大化样式的无标题栏全屏也会听到音效。

## Consequences

普通最大化窗口按用户的音效偏好处理，从窗口化切到无标题栏全屏时继续静音。隔离 Windows 的 WASAPI 没提供默认渲染端点，按键、交给应用的透传键及上屏响应该通过软件入口观察，输出声音仍需在有音频端点的桌面验收。半屏报告保留原 issue 跟进。

- [Windows 窗口样式](https://learn.microsoft.com/en-us/windows/win32/winmsg/window-styles)
