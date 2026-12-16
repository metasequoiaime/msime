# Agent Note: Linux IBus Firefox 提交后的过期前文

Status: implemented

## Problem

#12285 报告 Ubuntu 24.04、IBus 和 Firefox 页面中，中文模式输入中文后标点偶尔变成英文。现有 IBus 逻辑在 `set_surrounding_text` 到达时清掉输入法自己刚上屏的影子；Firefox 在提交后可能继续发布旧的 surrounding text，光标前的旧 ASCII 预编辑字符就会被智能标点误当成真实前文。

## Decision

保留最近一次由输入法自己上屏文本的末字节与提交前的 surrounding 快照，直到客户端发布有效的新 surrounding text，或出现下一次非智能标点按键、焦点变化、重置及隐私输入。客户端未刷新、重复发布与提交前完全一致的 surrounding 快照，或重发下述预编辑回声时，智能标点按最近一次上屏文本的末字节调用既有 `smart_punctuation_keeps_ascii_after` 规则，继续区分 `smart_punctuation_direct_digit` 与 `smart_punctuation_direct_letter`；一旦收到变化后的真实 surrounding text，立即清除末字节与快照并回归文档前文。`process_key` 清理临时状态时允许携带 `IBUS_SHIFT_MASK` 的智能标点键（如真实键盘的 `Shift+;` 输入 `:`），避免在判定前误清。已有的 IBus 直通 ASCII 字母数字临时值继续优先用于转发字母/数字后的场景。

Firefox 也会在上屏后短暂发回仍含旧标记拼音、但光标已经位于实际上屏结果末尾的前文。Linux IBus 只在普通字段记录真正画到编辑器里的预编辑。上屏时根据旧快照选区、该预编辑和实际上屏长度推导这份回声，只有全文、光标与锚点都吻合时才保留上屏末字节。Qt 通过 IBus 提供 UTF-16 偏移，沿用它原来的快照处理。

回退值与快照只在普通聚焦会话的进程内存中短暂存在，不写偏好、日志或用户数据；失焦、重置、禁用、受限或隐私输入框会同时清空末字节与快照文本。

## Alternatives considered

- **继续完全信任 Firefox 的 surrounding text**：实现最简单，但会把提交后的旧 ASCII 预编辑当成当前文档前文，复现 #12285。
- **无论 surrounding text 是否变化都使用最近一次 Engine 提交**：会把用户移动光标或编辑器更新文档后的真实前文误判成刚提交的文本（已在 Legacy Debian GTK surrounding 回归中暴露），因此只在两种可推导、带精确光标与锚点的旧快照上保留临时值。
- **按 Firefox 客户端名称绕过 surrounding text**：依赖应用名称且无法覆盖同一协议问题的其它客户端，保留输入法与客户端无关的前文一致性规则。

## Consequences

- Firefox 在提交中文候选后发布旧 ASCII surrounding 时，下一次 `,`、`.`、`:`（含携带 `IBUS_SHIFT_MASK` 的冒号）仍按中文前文输出全角标点。
- 真实 ASCII 字母或数字紧跟中文提交时仍由直通前文或有效 surrounding text 触发智能标点，既有数字后、字母后直出规则不变。
- 本次只改 IBus Linux 宿主的前文快照，Fcitx5、Windows 和其它平台不受影响。

## Verification

- IBus runtime smoke 新增合成回归：覆盖 `a尾`、`中1尾`、`A中尾`、`尾` 等真实 surrounding 刷新后回归文档前文的用例，以及先提交固定中文短语、再重复发布旧 ASCII surrounding 后携带 `IBUS_SHIFT_MASK` 输入冒号必须输出全角 `：` 的用例。
- 原有 IBus 直通数字、无 surrounding text 和过期光标回归保持在同一套测试中。
- Firefox ESR 153.9、Debian 12 ARM64、IBus 1.5.27 的真实 GTK/X11 文本框中，D-Bus 抓到提交「你好」后先报告 `anihao`、光标 3，再报告 `a你好`、光标 3。常规键速下原版仍能出全角标点；在原生宿主的回归中把观测到的旧前文置于标点之前，可稳定复现 ASCII 冒号。
- Ubuntu 24.04、IBus 1.5.29-rc2、GNOME Wayland 的报告者现场仍待复验。
