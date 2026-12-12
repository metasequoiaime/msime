# Agent Note: Windows 候选组字中的小键盘数字输入

Status: implemented

## Problem

Windows 候选组字时，小键盘 `VK_NUMPAD1` 到 `VK_NUMPAD9` 与主键盘数字共用选词路径。用户在输入验证码或其他数字串时按小键盘数字，会消耗候选槽位，数字没有进入当前组字。

## Decision

候选组字中的小键盘数字保留为普通字符输入，主键盘 `1` 到 `9` 继续按候选序号选词。Server 的数字选词分支识别物理虚拟键，跳过小键盘数字；候选仍在显示时先原样结束当前拼写，再把数字接到提交文本后，避免 Engine 把未处理的数字再次回退成候选选择。TSF 的候选键分类和 `CandidateActive` 标记同步采用相同边界，确保本地分类、IPC 元数据和 Server 不会把同一颗小键盘数字分到不同路径。候选组字以外的算术键、分页键、Unicode 和本地模式沿用原有规则。

## Alternatives considered

- **只在 Server 跳过小键盘数字。** 这样 TSF 仍会先把小键盘数字分类成候选键，Server 收到的事件和本地候选状态不一致，候选窗口与宿主会话可能分叉，因此同时修正 TSF 分类。
- **把主键盘和小键盘都改成数字输入。** 这会破坏已有的主键盘数字选词操作，且超出 issue 要求，所以保留主键盘行为。

## Consequences

- 候选组字中按小键盘数字会输入 ASCII 数字，主键盘数字仍选择对应候选。
- 小键盘数字不再携带候选激活标记，释义列和候选页快捷键不会误接管它。
- 真实 Windows 宿主和设备验收尚未在本机运行，需由 PR 的 Windows job 或报告者环境复验。

## Verification

- `input_key_policy.cpp`、`candidate_active_key_policy.cpp`、`altgr_key_policy.cpp` 已在本机用 `c++ -std=c++17 -Wall -Wextra -Werror` 编译并运行通过。
- `git diff --check` 通过。
