# Agent Note: Android 拼音九键可选择上滑输入数字

Status: implemented

## Problem

[#12497](https://github.com/metasequoiaime/msime/issues/12497) 希望在 Android 全拼九键字母层直接上滑输入数字。现在上滑取该方向的字母，数字要长按选取或另开数字层。

## Decision

在「键盘 › 手势」加入「九键上滑输入数字」。共享偏好 `android_nine_key_flick_up_digit` 缺省为关，启用后九格上滑输入印着的数字，松手前使用和字母相同的预览及触摸阈值。横向、下滑和长按继续用原有路径。输入数字按九键数字层提交字面文字，遵循字符宽度，组字先按现有字面输入的方式结束。字母手势可以单独关闭。

## Alternatives considered

旧 `touch_nine_key_swipe_digits` 已有三端同步和迁移，复用可少写一个字段；它仍保存历史用户的方向，并支持下滑。恢复 Android 消费会影响升级后已有的字母手势，也会重新占用下滑。新增有明确作用域的开关，旧文档缺键保持现有行为。

## Verification

设备专项覆盖缺字段回退、设置保存、重启后 1–9 上滑输入、横向字母、取消、长按，以及关闭字母滑动后数字仍可输入。由于当前环境没有 Android SDK 和设备，尚未运行设备专项。

## Consequences

数字动作和可配置字母映射共享同一触摸，只在第一次超过阈值并且纵向朝上时选数字，避免一次触摸同时提交数字和字母。共享偏好新增一个仅 Android 消费的字段，macOS 偏好覆盖明确记录该平台边界。设备验收仍需在 API 35 系统输入法上完成。
