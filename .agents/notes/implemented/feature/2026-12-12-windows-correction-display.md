# Agent Note: Windows 纠错候选标注显示

Status: implemented

## 问题

Issue #12068 反馈 Windows 横排候选把纠错星号和原始拼写附在每个候选后面，重复占用候选栏空间，并希望提供显示选择。

## 决定

共享偏好新增 `candidate_correction_display`，取值为 `full`、`marker`、`hidden`。缺字段按 `full` 读取，默认值保持现有 Windows 外观。该字段进入设置同步，便于同一账号的 Windows 设置保持一致。现代 WinUI 与 Win7 设置均提供同一选择。

本次只接线 Windows 候选窗。`full` 同时显示星号和纠错原始拼写，`marker` 只显示星号，`hidden` 两者都隐藏。候选的选择身份、上屏文字和非纠错辅助码不变。候选窗仅在注释与当前原始输入完全相同，或与按引擎 `fold_reading` 规则（去隔音符 `'` 且 ASCII 大写转小写）折叠后的输入一致时把它视作纠错原始拼写，避免把辅助码误删；过滤统一在 `CandidateWindow::read_presentation()` 中经 `apply_correction_display` 执行，使定位测量与绘制始终读取同一份过滤后的帧。

## 后果与边界

鸿蒙候选栏、二合一候选窗和展开面板也读取该字段，见 [HarmonyOS 纠错标记](2026-10-29-harmony-shuangpin-correction-mark.md)。macOS 在原生「输入」页提供三档选择。普通候选窗、展开网格、布局测量及悬停提示共用过滤后的展示行，按原始候选的快照身份和文本执行选词。展开网格的布局缓存检查标注档位，以便续排时使用当前设置。鸿蒙原生设置入口、Linux、Android、iOS 和共享网页候选宿主仍由 #12068 跟踪。

## 验证

- `cargo fmt --all -- --check`
- `git diff --check`
- `cargo test -p msime-client-core candidate_correction_display_defaults_to_full_and_round_trips --lib`
- Windows 原生与 Win7 回归测试已补充候选布局偏好解析、原子发布三档值，以及纠错原始拼写与辅助码共存的投影字段。Windows 构建与设备验收留给 CI 和 Windows 环境。

## Alternatives considered

无
