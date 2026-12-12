# Agent Note: Android 中文 26 键小写键帽开关

Status: implemented

## Problem

#12322 希望 Android 中文 26 键可以把字母键帽从默认的大写显示切换为小写。现有键面策略把中文方案的 26 个字母固定画成大写，但实际送给 Engine 的拼写仍是小写；用户缺少只改变键帽显示的选择。

## Decision

新增 Android 本地设置 `platform.android.letter_key_lowercase`，默认关闭，保留既有中文 26 键大写键帽。设置页在「键盘 → 布局」提供「中文 26 键显示小写字母」开关，键盘重读本地设置后就地更新键面。开关只作用于中文 26 键的键帽：英文、日语、14/18 键、九键、本地输入模式和其他语言不受影响；开启后按下 Shift 仍显示大写，因为那一键实际输入大写。无障碍描述继续按实际输入大小写播报，不按视觉键帽误报。

该开关只存在 Android 本地设置，不改变共享偏好或其他平台的出厂值；默认值与现状一致，避免升级后改变已有用户的键盘手感。

## Alternatives considered

- 修改现有中文键帽默认值：会改变所有 Android 用户的现有手感，超出 issue 的开关需求。
- 把选项加入跨平台共享偏好：本 issue 只针对 Android 键帽显示，iOS 与 HarmonyOS 有各自的键面策略，新增共享字段会扩大设置契约和多端 UI 范围。
- 让 Shift 也保持小写：与实际发送的大写字符不一致，会误导触屏用户和无障碍用户。

## Consequences

用户可以在 Android 设置页选择小写中文 26 键键帽；Engine 输入、键盘手势和辅助码行为不变。设置通过现有 Android 本地设置文件在设置应用和输入法进程间同步，默认关闭。

## Verification

- `ANDROID_SDK_ROOT="$HOME/Library/Android/sdk" bash platforms/android/check-host.sh`：通过，399 个 Android JVM 冒烟、216 个设备套件源码编译和 Android 服务契约检查通过。
- `pnpm run verify-notes`：通过。
- `git diff --check`：通过。
