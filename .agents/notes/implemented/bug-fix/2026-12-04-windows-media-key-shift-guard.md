# Agent Note: Windows 媒体键残留不应阻断 Shift 单按

Status: implemented

## Problem

#12114 报告连接蓝牙耳机后，`GetAsyncKeyState` 持续返回 `VK_MEDIA_PLAY_PAUSE` 按下，单独发送释放事件后状态与 Shift 切换均恢复。现场观察到了注入事件，发送者仍未确定。`IsOtherKeyboardKeyDown` 把残留的媒体键状态当成普通组合键，导致两条 Shift 轻按切换路径都无法布防。

## Decision

Shift 单按的“其他按键按下”扫描忽略媒体控制和启动应用的虚拟键 `0xB0`–`0xB7`。这些键不参与普通输入组合，残留状态不能阻断 Shift。普通字母和其他键仍保持原有组合键保护。范围判断抽成共享的 constexpr 谓词，并在 Windows 输入策略测试中覆盖 `0xB3` 与普通字母。

## Alternatives considered

- 清除系统残留的媒体键状态：输入法不能安全替硬件或 AVRCP 驱动补发全局按键释放，且会影响其他应用。
- 完全移除 `IsOtherKeyboardKeyDown`：会让 Shift 与普通按键同时按下时误触发中英文切换，破坏现有组合键语义。

## Consequences

媒体键的状态留给 Windows 和应用处理。两条 Shift 轻按路径都继续由同一套按键扫描判断普通组合键。报告中的耳机连接流程仍需在实际环境复验。

## Testing

`scripts/test-windows-shift-chord.py` 运行实际线程钩子和 TSF 轻按判定，把 `GetAsyncKeyState` 设成持续报告 `0xB3` 按下。核对左右 Shift 在两条路径都能布防，另有普通字母同时按下时两条路径都拒绝切换。
