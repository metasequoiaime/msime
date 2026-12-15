# Agent Note: Android 输入页双拼键盘布局入口

Status: implemented

## Problem

Android 已支持普通双拼的 26、14、18 键排法，但用户必须先在「输入」页选择普通双拼方案，再离开当前页进入「键盘」页的「中文键盘」行。输入页没有说明或入口，用户容易误以为没有 14/18 键双拼。

## Decision

当前已应用的输入方案（`applied`）为普通双拼方案时，「输入」页的「语言与方案」卡片增加「双拼键盘布局」导航行；仅在启用列表里勾选过双拼、而当前实际方案是全拼或五笔时不显示该行，避免跳到「键盘 → 中文键盘」后误改全拼排法或落不到五笔页面的同名行。行尾显示 `touch_shuangpin_layout` 的 26、14 或 18 键值，帮助说明收在「?」中解释选择顺序和可选排法。点击后通过既有 `SettingsNavigator` 打开 `KEYBOARD_OPTIONS`，并携带 `HostDeepLink.ARG_ROW` 的「中文键盘」锚点，使页面停在已有的双拼布局行。九键双拼继续使用独立的「九键双拼方案与自定义」入口，不显示这条普通双拼布局入口。

入口只读取现有偏好，不写入默认值，不改变双拼方案、键盘排法或九键双拼表的存储语义。行标题加入 `PageId.TYPING` 搜索索引，确保设置首页能找到入口。

## Alternatives considered

- 只在输入页增加一段常驻说明。它能解释操作顺序，却不能直接带用户到目标设置，仍要求用户自行寻找「键盘」页，因此不采用。
- 把 14/18 键选项复制到输入页。这样会产生两个修改入口和两份布局状态，容易让两个页面的文案、默认值或写入规则分叉，因此复用键盘页现有选择器。
- 对九键双拼复用这条入口。九键双拼没有普通双拼的 `touch_shuangpin_layout`，并且已有独立方案与自定义页，因此继续分开。

## Consequences

普通双拼用户可以从选择方案的位置直达键盘排法，入口值也能立即反映当前布局。点击入口增加一次页面导航和搜索定位参数，但不引入新的偏好字段。入口显示条件和布局文案集中在 `ShuangpinLayoutEntryPolicy`，由 JVM smoke 覆盖普通双拼、九键双拼、空方案和未知布局回退。

## Verification

- `ShuangpinLayoutEntryPolicySmoke`
- `SettingsSearchIndexSmoke`
- `git diff --check`
- `pnpm run verify-notes`

真实 Android 设备截图与点按验收需在 PR 的 Android 设备 job 中完成，重点确认入口只在普通双拼启用时出现，并能定位到「键盘 → 中文键盘」。
