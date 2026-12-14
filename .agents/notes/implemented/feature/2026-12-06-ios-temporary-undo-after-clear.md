# Agent Note: iOS 上滑清空后的临时撤销入口

Status: implemented

## Problem

iOS 删除键上滑可以清空光标前的正文，并把批量删除保存到 `KeyboardUndoDeletion`。iOS 键盘工具栏目前没有固定撤销按钮（`TouchToolbarPreference.undo` 仅作为 Android 工具栏字段在共享偏好里保留），用户清空正文后候选栏没有紧贴这次删除的恢复入口。#12145 只处理删除键下滑撤销（#12141），没有覆盖这个入口。

## Decision

上滑清空成功后，候选栏在原候选内容区域加入固定宽度（56 pt）的「撤销」按钮，按钮配置、状态判定与失效逻辑放在 `KeyboardViewController+BackspaceSwipe.swift`，`KeyboardViewController.swift` 只保留最小接线。按钮只在键盘自己的 `KeyboardUndoDeletion` 记录有效、当前没有组字且未触发隐私门闩时出现；不读取仅用于 Android 同步的 `TouchToolbarPreference.undo`，避免从 Android 同步设置的用户在 iOS 看不到按钮。按钮点击复用 `performHistoryAction(redoing: false)`，先校验输入框身份及删除后的前后文再整段写回，校验失败时沿用宿主撤销栈和已有提示。

按钮是候选内容 `UIStackView` 的隐藏排列项。显示时仍保留 `candidateEmptySpacer` 吸收剩余宽度，避免固定宽度按钮在撑满整行的堆栈里触发 Auto Layout 约束冲突；隐藏时不参与布局，沿用现有顶栏固定高度契约。新输入、后续删除、撤销完成、切换输入框或外部改写（`textDidChange`）、隐私或凭据输入框、键盘收起都会立即清除状态并隐藏按钮。

## Alternatives considered

- 只显示诊断文字「可撤销」：不能直接完成恢复，用户仍需寻找撤销动作。
- 为上滑清空新增一套文本快照：会和 `KeyboardUndoDeletion` 的输入框及上下文校验分叉，本次直接复用现有记录。
- 按共享偏好 `TouchToolbarPreference.undo` 隐藏按钮：iOS 工具栏并不渲染该开关对应的按钮，从 Android 同步开启该项的用户在 iOS 会既无固定按钮也无临时入口。
- 让按钮替换候选数组：会破坏候选代次、分页和主题装饰，因此把按钮作为候选内容旁的独立控件。

## Consequences

候选栏能在上滑清空后立即恢复整段正文，且不改变已有工具栏开关和宿主撤销边界。横滑删除与剪切仍沿用原有撤销记录，不会误显示这个临时按钮。

`BackspaceSwipeGestureTests` 新增 3 条 UIKit 行为测试覆盖清空后显示与 56 pt 宽度、点击整段恢复、再次删除/切换输入框/键盘收起后立即隐藏，以及忽略 Android 专属 `touch_toolbar.undo` 字段，替代原先的源码字符串检查脚本，由 `iOS CI/iOS Simulator` 直接编译运行。本机因磁盘限制未运行 Xcode 模拟器构建，改前/改后真实截图仍需补齐后再解除草稿合并。
