# Agent Note: Android 拼音九键组字中 flick 退回点按

Status: implemented

## Problem

#11915 第 2 条：拼音九键字母层上，组字中手指在字母键上稍一滑动超过 flick 阈值，就把已打的数字和滑出的字母一起上屏，例如打 `ni`（6 4）时在 ABC 上一滑得到 `64a`。0.8.2 之前「九键滑动输入数字」默认关，同样的滑动只是一次点按；#11293 起三向 flick 常开且没有开关，组字中的手滑就变成了误上屏。

原因在 Android 的 `NineKeyFlickTouchListener`：flick 松手时调用为长按弹窗写的 `ImeLayoutRows.commitNineKeyHoldOption`，它先发 `CommitRaw` 再上屏字母；九键的 `CommitRaw` 上屏的是组字的原始数字。[三端九键四向 flick](../feature/2026-11-11-nine-key-four-way-flick.md) 定下的「超过阈值就接管本次触摸、不回退成点按」没有考虑组字。

## Decision

组字中（`hasEngineComposition()`）一次触摸在拼音九键字母层的 1–9 键上第一次超过 flick 阈值时，不按方向取字母，而是把这次触摸当作对按下那一键的点按：键保持按下态，松手时调用这一键的 `performClick()`，走与普通点按同一个点击监听（按键反馈、按键统计、把这一键交给引擎）。上、左、右、下四个方向一样处理；1 键组字时是「分词」，滑动同样等于点一下分词。

没有组字时的行为不变：上、左、右取字母，下滑、1 键和字母不足的方向接管触摸但不出字，阈值仍是共享偏好 `touch_nine_key_flick_threshold`。长按弹窗及其拖选不变：弹窗选中后仍先结束组字再上屏，那是用户明确选了一个字面字符。

是否组字在越过阈值的那一刻读取。按下到越过阈值之间组字状态不会变化，所以和按下时读取等价。

只改 Android。iOS（`KeyboardViewController.commitNineKeyHoldOption`）和 HarmonyOS（`KeyboardView.typeNineKeyFlickCharacter`）组字中 flick 同样会结束组字再上屏字母，只是它们发的是 `MSIME_FINISH_COMPOSITION`（上屏高亮候选），得到的是首选加字母而不是数字；是否同样退回点按，或者统一由 #11915 讨论中的 flick 开关处理，留给那两端各自决定。

设备验收在 `NineKeyFlickDeviceChecks` 里加一段：组字 MNO、GHI 后点 ABC 记下读音，再删掉一位，分别上滑和下滑 ABC，读音必须与点按相同；最后清空组字，编辑器文字不变。

## Alternatives considered

- 组字中 flick 吞掉、不出任何东西，与空闲时下滑相同：改动最小，组字也不会被破坏；但手指本来是要点这一键，吞掉后用户要再点一次，打字节奏被打断，0.8.2 之前的手感也不是这样。
- 先上屏首选再上屏字母：与 iOS、HarmonyOS 现在的结果一致，「滑出字母」的意图也保住了；但组字打到一半时一次手滑就会替用户选掉整句的首选，往往不是用户要的那句，撤销代价比多出一个数字还大。
- 加开关让用户关掉九键 flick（#11915 里报告者和维护者讨论的方向）：能彻底消除误触，但要在共享偏好、三端设置页和同步文档里加字段，不适合作为这个回归的最小修复；与本修复不冲突，开关打开时组字中仍按本笔记退回点按。

## Consequences

组字中手指稍有滑动也只是点按，不会再把数字或首选误上屏，回到 0.8.2 之前的手感；代价是组字中不能用 flick 直接上屏一个字母，需要时改用长按弹窗选字母，或先结束组字。空闲时的 flick、阈值和长按都不受影响。

三端在组字中的 flick 行为暂时不一致：Android 退回点按，iOS 和 HarmonyOS 仍上屏首选加字母，直到那两端跟进或开关方案落地。验证：模拟器 API 35 与 API 28 上回放上述设备检查；真机、iOS 和 HarmonyOS 未验证。
