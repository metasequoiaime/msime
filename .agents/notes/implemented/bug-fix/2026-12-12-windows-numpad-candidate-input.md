# Agent Note: Windows 候选组字中的小键盘数字输入

Status: implemented

## Problem

Windows 候选组字时，小键盘 `VK_NUMPAD1` 到 `VK_NUMPAD9` 与主键盘数字共用选词路径。用户在输入验证码或其他数字串时按小键盘数字，会消耗候选槽位，数字没有进入当前组字。

## Decision

普通中文组字中的小键盘数字保留为半角数字，主键盘 `1` 到 `9` 继续按候选序号选词。TIP 在编辑会话里把物理虚拟键传给宿主适配器，两条宿主路径共用 `panel_character` 的原文提交。它调用 `MSIME_COMMIT_RAW_WITHOUT_LEARNING` 结束拼写，再接上数字。此时 TIP 写入文档，Server 的 `ReplyPath::HostCharacter` 只更新视图和统计。候选组字以外的算术键、分页键、Unicode、韩文汉字及其他局部模式沿用原有规则。

Windows 成对会话验收发现初版在 Server 用的 `MSIME_FINISH_COMPOSITION` 会提交高亮候选，在 TIP 则因为物理键码没有传到宿主适配器，仍会选中小键盘数字对应的候选。因此必须同时保留键的来源和原文提交语义。

## Alternatives considered

- **只在 Server 跳过小键盘数字。** 这样 TSF 仍会先把小键盘数字分类成候选键，Server 收到的事件和本地候选状态不一致，候选窗口与宿主会话可能分叉，因此同时修正 TSF 分类。
- **把主键盘和小键盘都改成数字输入。** 这会破坏已有的主键盘数字选词操作，且超出 issue 要求，所以保留主键盘行为。

## Consequences

- 候选组字中按小键盘数字会输入 ASCII 数字，主键盘数字仍选择对应候选。
- 小键盘数字不再携带候选激活标记，释义列和候选页快捷键不会误接管它；AltGr 组合键仍保留对小键盘数字的保护，避免非美式布局把 AltGr+小键盘产生的符号误判成选词。
- TSF 普通路径（`KeyCompositionState::ordinaryComposition`）与延迟队列分类/投影（`DeferredShadowState::ordinaryComposition` / `ApplyDeferredKeyState`）与 Server 的 `numpad_digit_commits_raw` 保持同一边界：拆字、符号、临时日语、超级简拼等全部非 `"none"` 局部模式、专用英文、联想、18 键面板及 NumLock 关闭时不误触发原文提交；空闲态可能进入局部模式的大写前缀及双拼组字中的 `/` 会挂起后续分类屏障等待宿主状态；原文提交后立即清空延迟投影，保证连按小键盘数字（如 `sj58`）时后续按键看到空闲状态。
- `IsVirtualKeyNeed` 在 U 模式和 `IsKeystrokeRange` 入口同样核对 `is_numpad_digit_character` 与 Shift 状态，避免未译出 ASCII 数字的合成小键盘键或 Shift+小键盘键改写 `*pwch` 或落入候选范围选词。
- 双拼分页行为测试覆盖同一组字里主键盘 9 无候选时的回执，以及小键盘 9 在两个真实宿主会话里上屏原文加数字。
- 交互编辑器里的物理 NumLock 切换仍需验收。

## Verification

- `input_key_policy.cpp`、`candidate_active_key_policy.cpp`、`altgr_key_policy.cpp`、`gloss_column_wiring.cpp`、`punctuation_mode_policy.cpp` 已用 `c++ -std=c++17 -Wall -Wextra -Werror` 编译并运行通过。
- `scripts/test-windows-numpad-virtual-key.py`、`scripts/test-windows-deferred-classification.py`、`scripts/test-windows-deferred-recovery.py`、`scripts/test-windows-application-key-replay.py`、`scripts/test-windows-wubi-commit-lifecycle.py`、`scripts/test-windows-empty-candidate-enter.py`、全部 `scripts/test-windows-*.py` 契约脚本、`pnpm run verify-notes` 和 `git diff --check` 通过。
