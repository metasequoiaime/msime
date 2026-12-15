# Agent Note: Android 输入框内的语音临时稿

Status: implemented

## Problem

[#12491](https://github.com/metasequoiaime/msime/issues/12491) 反馈语音识别文字只显示在键盘的聆听面板里，套用某些皮肤后难以看清。识别途中能出字的系统识别、本机模型和豆包流式都有同一个回调入口，但一直等到结束才写编辑器。

## Decision

在 `ImeVoiceEntry` 接收临时结果时，由独立的 `ImeVoicePreview` 通过 `InputConnection` 把识别稿标记为当前输入框的组字。开始写之前，输入框的连接和上下文与原识别目标一致，光标折叠，编辑器可读且没有其他组字。后续替换、清除和最终上屏都检查原连接、稿件的绝对区间与两侧文字，读取到的选区按 `ExtractedText.startOffset` 转换成文档坐标。[Android 编辑器接口](https://developer.android.com/reference/android/view/inputmethod/InputConnection)

语音结果沿用[自动上屏](../bug-fix/2026-10-21-android-voice-auto-insert.md)的顺序，先处理润色与语音标点，再以一次正式上屏替换临时稿。取消与失败尝试去掉仍能核对的草稿。用户移开光标时把它恢复到去掉草稿后的对应位置，旧会话无法向新位置自动投递。焦点切换及输入连接重启时作废语音回调，只向仍可核对的旧连接清稿。系统可能在输入法收到焦点回调前撤销旧连接，旧编辑器可保留最后看见的草稿。此时不对新连接写入，迟到的最终结果也不补回旧编辑器。[Android 35 的输入连接实现](https://android.googlesource.com/platform/prebuilts/fullsdk/sources/%2B/refs/heads/androidx-constraintlayout-release/android-35/android/view/inputmethod/RemoteInputConnectionImpl.java)

锁定录音保留原来的编辑按键和点发送时重新选定位置的行为，进入锁定时清掉临时组字，面板继续显示识别稿。密码、已有选区、无法读取内容或无法写组字的编辑器，以及只有最终返回值的整句服务，沿用原来的面板和正式结果路径。临时稿在内存中处理，不进入语音贡献、输入日志或打字统计。

## Alternatives considered

- 逐段调用 `commitText` 写入临时结果，可以兼容不支持组字的编辑器。但流式识别会回头改写整句，临时正文会污染撤销历史、统计和应用的提交监听，取消后也难以可靠收回。
- 在输入框上方另画一个浮层，无须写编辑器。但应用的光标坐标可能缺失，浮层会覆盖正文或随候选窗移动，用户仍不能直接在输入框中读到语音稿。

## Consequences

支持可读组字的编辑器按自身字体和配色显示语音稿，键盘的聆听控件仍可以继续使用。编辑器替换连接后，无法验证的异步回调走已有的保守交接。临时稿的最小回归通过合成识别服务与原生编辑器验证替换、取消、错误、移动光标、切换编辑器和单次上屏。
