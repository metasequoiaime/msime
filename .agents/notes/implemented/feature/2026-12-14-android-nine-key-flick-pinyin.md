# Agent Note: Android 九键滑动可选择拼音字母和方向

Status: implemented

## Problem

[#11773](https://github.com/metasequoiaime/msime/issues/11773) 需要在 Android 全拼九键上，滑出 `n`、`i` 就能组字得到「你」，并允许用 iOS 或 Gboard 的方向输入第四个字母。早先的[九键 flick](2026-11-11-nine-key-four-way-flick.md)默认上、左、右输入字面字符，[组字处理中](../bug-fix/2026-12-03-nine-key-flick-composing-tap.md)则按点按发整组键。两个默认值决定了既有手势，新增能力需要显式选择。

## Decision

Android 原生键盘设置增加「九键滑动拼音」和「九键滑动方向」。默认关闭拼音，方向仍为上、左、右。iOS 风格为左、上、右、下；Gboard 风格在四字母键为左、上、下、右，在三字母键为左、上、右。阈值、长按菜单、首次越过阈值锁定方向和取消行为共用现有实现。

借用[网格精确字母](2026-11-08-grid-exact-swipe.md)的 `grid_key` 路由。全拼九键的明确大写输入是精确字母标记，点按仍走原有数字路由，原始输入兜底转小写。保留「九键精确拼写」既有控制范围。

## Alternatives considered

- 只把字面字符换成对应的九键数字。宿主改动小，数字路由也无需调整，但无法区分同一个键的字母，不能兑现精确输入。
- Android 自行维护拼音字符串并调用 26 键组字。宿主可以直发字母，但是两条组字会话不能共用光标、锁定与混合输入，点按数字时会丢失整组的语义。

## Consequences

两项偏好以 `android_nine_key_flick_pinyin` 和 `android_nine_key_flick_layout` 保存在共享偏好文档，默认值省略。其他宿主保留字段，Android 读取它们。账号同步未增加跨平台手势映射。

九键读法、左列、锁定和兜底可以遇到数字和大写标记混合的组码。Rust 行为回归覆盖选词、同组词排除、编辑、点按数字混用和兜底；JVM 回归覆盖全部方向及四字母键。设备专项通过合成编辑器和系统输入法触摸回放实际组字与上屏路径。
