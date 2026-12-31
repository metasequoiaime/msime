# Agent Note: Android 剪贴板面板显示并粘贴敏感条目

Status: implemented

## Problem

Bitwarden 等密码管理器在自动填充后会把动态验证码和密码复制到系统剪贴板，并带 Android 13 起的 `EXTRA_IS_SENSITIVE` 标记。水杉按隐私规则从不把敏感剪贴板写入历史，剪贴板面板因此看不到刚复制的验证码；验证码框又没有密码框自动填充行的「粘贴」键，用户只能绕到文本编辑面板或长按输入框粘贴。

## Decision

本机剪贴板面板在本机视图（非密码框、非云端、非多选、非确认清空）顶部显示一张掩码卡片：文本固定为「••••••」，说明为「当前剪贴板 · 不保存」（`SensitiveClipboardCard`）。只有 `readPrimaryClip()` 返回的当前系统剪贴板带敏感标记时才画；`readPrimaryClip()` 的规则不变，敏感内容仍不进入历史、不写身份摘要、不走云同步。

点卡片时重新读一次系统剪贴板：内容已变就提示「当前剪贴板已变化」并重画；仍是敏感内容就调用现有的 `insertClipboardText`，经 `commitText` 插入当前输入框并收起面板。掩码不暴露明文与长度。

## 历史决策审计

- [Android 键盘内联自动填充](2026-10-21-android-inline-autofill.md) 部分重叠：密码框自动填充行的「粘贴」键只出现在密码框；本改动补的是没有内联填充行的验证码等普通输入框，以及剪贴板面板里看不到当前敏感条目的问题。沿用其「输入法不落盘凭据」的边界。
- [删除撤销与分类](2026-10-29-android-clipboard-undo-floating.md) 无冲突：敏感条目仍不进入历史、分类、撤销和导出。
- 密码框的主动粘贴（#12294、#12339、#12378）不变。

## Alternatives considered

- 把敏感内容像普通条目一样写进剪贴板历史：能直接复用列表，但会让密码管理器的敏感内容落盘，违背现有「从不记录敏感剪贴板」的隐私规则与 `EXTRA_IS_SENSITIVE` 的语义，放弃。
- 只在验证码、密码框放一个「粘贴当前剪贴板」按钮：改动小，但位置依赖输入框类型，且面板里仍看不到有一条可粘贴的敏感内容；本改动直接放进面板，普通与密码框（已有「粘贴」）都覆盖，放弃单独按钮。
- 自己画出明文或长度：方便辨认，但会在键盘里暴露验证码或密码；只显示固定掩码。

## Consequences

- 收益：Bitwarden 复制的 TOTP 在验证码框打开剪贴板面板即可看到并一次点按插入；内容不落盘、不进历史、不参与云同步。
- 代价：卡片只描述「当前」系统剪贴板，剪贴板变化后面板重开才更新；`insertClipboardText` 走 `commitText`，依赖输入框接受文本提交。
- `clipboard_history` 默认关时剪贴板面板在普通输入框本来就打不开（面板可用性仍由现有策略决定），需要开启历史后才能看到卡片。

## Testing

- JVM 冒烟 `platforms/android/tests/keyboard/SensitiveClipboardCardSmoke.java` 覆盖空内容、普通内容、敏感内容与掩码不含明文。
- 真机 Xiaomi 15、Android 17、Bitwarden 2026.12.0：GitHub 6 位验证码页，剪贴板面板出现「•••••• / 当前剪贴板 · 不保存」卡片，历史计数 0/50，点按后验证码填入输入框。
- `javac --release 17 -Xlint:all -Werror` 对 android-35 编译通过；JVM 冒烟 101/110 通过，其余 9 个为本地 Windows 上依赖 Android Keystore、Bootstrap 桩的环境问题。

## References

- [Android IME 自动填充](https://developer.android.com/identity/autofill/ime-autofill)
