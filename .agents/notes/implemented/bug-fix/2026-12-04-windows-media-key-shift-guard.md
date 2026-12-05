# Agent Note: Windows 媒体键残留不应阻断 Shift 单按

Status: implemented

## Problem

Windows 连接蓝牙耳机时，AVRCP 可能注入播放/暂停媒体键按下事件而缺少对应释放。`IsOtherKeyboardKeyDown` 扫描 `VK_BACK` 到 `0xFE`，把残留的 `VK_MEDIA_PLAY_PAUSE` 当成普通组合键，导致两条单按 Shift 中英文切换路径同时不再布防。

## Decision

Shift 单按的“其他按键按下”扫描忽略媒体控制和启动应用的虚拟键 `0xB0`–`0xB7`。这些键不参与普通输入组合，残留状态不能阻断 Shift。普通字母和其他键仍保持原有组合键保护。范围判断抽成共享的 constexpr 谓词，并在 Windows 输入策略测试中覆盖 `0xB3` 与普通字母。

## Alternatives considered

- 清除系统残留的媒体键状态：输入法不能安全替硬件或 AVRCP 驱动补发全局按键释放，且会影响其他应用。
- 完全移除 `IsOtherKeyboardKeyDown`：会让 Shift 与普通按键同时按下时误触发中英文切换，破坏现有组合键语义。

## Consequences

媒体键残留不再让左右 Shift 永久失效。普通按键仍阻止单按 Shift，避免把真实组合键当作切换操作。修复需要 Windows 原生测试和报告者蓝牙耳机复验，当前 macOS 主机只可完成交叉编译与策略测试。
