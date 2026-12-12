# Agent Note: Android 中文 26 键提供小写键面开关

Status: implemented

## Problem

Android 中文 26 键默认把字母键画成大写。部分从 iOS 转来的用户习惯小写键面，希望只改变键面显示，不改变拼音、辅助码、Shift 或其他方案的输入语义。

## Decision

在 Android 本地设置中增加 `platform.android.chinese_letter_lowercase`，默认关闭以保持现有外观。Android 键盘设置页提供「中文字母显示小写」开关。打开后，中文 26 键在未输入大写时画小写字母，实际会通过 Shift 输入大写时仍画大写。设置只保存在本机，不进入账号同步。

键面策略继续与输入值分离。`LetterKeyFacePolicy` 增加带开关参数的重载，`ImeLetterRows` 在建立或就地刷新字母键时读取本地设置。日文、韩文、越南语、藏文、本地输入模式以及 14/18 键等现有分支保持原规则。默认参数重载保留给统计和其他不需要 Android 本地设置的调用方。

## Alternatives considered

- **改变默认值直接显示小写**：会改变现有 Android 用户的键盘外观，本 issue 只请求开关，因此保留默认大写。
- **把开关放进共享偏好并同步到账号**：该选择只影响 Android 的视觉习惯，其他平台没有对应控件，放入 Android 本地设置可以避免跨设备同步后在没有实现控件的平台产生隐式行为。
- **按开关重建整组键行**：大小写只改变字母文本，继续使用已有的 `refreshLetterCase` 就地更新路径，避免快速按键期间丢失触摸。

## Consequences

设置页增加一项可搜索的本地开关。开启后中文 26 键静态键面变为小写，Shift 和辅助码键面仍反映实际将送出的大小写。当前环境磁盘空间不足 50 GiB，未启动完整 Android 构建或模拟器验收，需由 CI 的 Android host 与 device job 以及维护者设备复验。
