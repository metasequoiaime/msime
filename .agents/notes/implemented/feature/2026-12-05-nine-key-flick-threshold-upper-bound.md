# Agent Note: 九键 flick 阈值扩大可选上限

Status: implemented

## Problem

Android 用户反馈快速输入时手指轻微带动就会超过九键 flick 阈值。现有 `touch_nine_key_flick_threshold` 滑块虽然允许用户调高阈值，但最高只有 48 dp，仍可能不足以避开误触。默认值 24 dp 已由[三端九键四向 flick](2026-11-11-nine-key-four-way-flick.md)确定，不能借本次需求静默改变。

## Decision

九键 flick 阈值的共享范围从 14–48 扩大到 14–64，步进仍为 2，默认值仍为 24。Android 设置页因此提供最高 64 dp，Android、iOS 和 HarmonyOS 的共享偏好校验、镜像和原生策略接受同一上限。已有 14–48 的设置继续保持原值，缺字段仍按 24 读取，旧 Android 本地距离迁移规则不变。

设备输入判定仍要求位移严格超过阈值。提高上限只增加用户可选的防误触档位，不改变已有用户的手感或方向映射。

## Alternatives considered

- 增加独立的“关闭 flick”开关：能够完全避免误触，但会增加设置状态和跨端同步契约，也无法满足仍希望使用 flick 的用户。扩大已有滑块范围更局部。
- 把默认值改成 64：能直接减少误触，但会改变所有现有用户的操作手感，没有独立的默认值授权，因此不采用。
- 只扩大 Android 的本机上限：改动较小，但共享字段和 iOS、HarmonyOS 的校验会拒绝新值，账号同步后各端行为不一致，因此不采用。

## Consequences

用户可以在 Android 设置中选择 50–64 dp 的阈值，并通过共享偏好同步到其他移动端。共享校验、原生控件提示、README 和行为测试都使用新范围。真实 Android API 28/35 设备验收和改前改后截图仍需在设备可用时补做。
