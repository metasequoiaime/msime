# Agent Note: Windows 转发按键保留智能标点前文

Status: implemented

## Problem

Windows 浏览器等 TSF 宿主有时不给输入法可读的光标前文；输入法把未吃掉的数字或字母交回应用后，若 `wch` 也为空，下一次输入 `,`、`.` 或 `:` 就无法判断它是在 ASCII 数字或字母之后，设置中的「数字后直出」和「字母后直出」会退回中文标点。这个问题与 Linux IBus 无 surrounding text 的已修复路径相同，Windows 还要覆盖延迟键屏障和键盘布局字符缺失的 TSF 路径。`wch` 为空最常见的情形是英文模式：键盘关闭时 `_IsKeyEaten` 提前返回，不填字符，只留下虚拟键码。

第一版在 `wch` 为空时只按虚拟键码补回字符，没有看修饰键，也没有看这颗键实际打出什么。Win11 实机验收（记事本、Edge、Chrome、VS Code）查出两条回归，基线上都正常：

- 英文模式下 Shift+数字打出的符号被记成数字前文。英文模式输入 `100%`，切回中文按逗号，得到 `100%,`，应为 `100%，`。
- Ctrl+数字和英文模式下的 Ctrl+字母被记成数字或字母前文。上屏「你好」后按 Ctrl+1 再按句号，得到 `你好.`，应为 `你好。`；英文模式 Ctrl+V 粘贴「测试」后切中文按逗号，得到 `测试,`。

影子优先于文档回读（`_GetPrecedingCharForSmartPunctuation` 先看影子，影子无效才读文档），切换中英文的 Shift 也不清影子，所以记错一次，下一个标点就一定走错。

## Decision

Windows TSF 的智能标点影子只记录确认的 ASCII 字母和数字，并且按这颗键真正打出的字符归类，规则集中在 `Global::ForwardedSmartPunctuationContext(code, character, modifiers, windowsKeyDown)`：

- 键盘布局给了字符就以它为准。ASCII 字母数字记下（AltGr 打出的也算）；其他字符一律让影子失效，包括 Shift+数字的符号、Ctrl+字母的控制字符，以及 AZERTY 这类布局上数字行不按 Shift 打出的符号。
- 布局没给字符时，虚拟键码只筛出值得查询布局的字母、数字和数字小键盘，不作为上屏字符。带 Ctrl、Alt 或 Win 的组合键、Shift+数字行直接让影子失效；布局查询没有结果时同样失效，不能把死键、查询失败或未知映射猜成 ASCII。
- `_UpdateSmartPunctuationShadow` 经 `ResolveForwardedSmartPunctuationContext` 使用布局结果。`SmartPunctuationLayoutQuery.h` 复用 `compat/WindowsVersion.h` 的真实内核版本，只在 Windows 10 build 14393（1607）及以上调用带 `0x4` 的 `ToUnicode`。微软文档明确旧版本不支持该非破坏性标志；旧系统和版本查询失败时完全不调用额外转换，缺少 `wch` 就回读文档。修饰键仍读 `_IsKeyEaten` 使用的物理状态。

其它转发字符、被输入法吃掉的键和编辑键继续清除影子。影子有效时优先于文档回读，影子失效后由文档回答。

版本边界依据：[微软 ToUnicode 文档](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-tounicode)。相关的内核版本策略见 [Win7 Server 边界](2026-10-24-windows7-server-startup.md)。

### 延迟队列中的英文直通标点（#12292）

普通英文直通可能没有字符值，但延迟分类会先用 `ConvertVKey` 填好字符。旧代码一见 `,.:` 就保留前文，等输入法决议后更新。直通给应用的标点没有这个决议，切换中文后读到的仍是更早的字母。例如英文输入 `a.` 后切中文输入冒号，如果句点直通时有字符值，过去得到 `a.:`。

现在只为输入法认领的智能标点保留前文。转交应用的标点照其他符号一样使前文失效。紧跟字母切中文时仍尊重「字母后直出」选择，不改变默认值。`scripts/test-windows-smart-punctuation-revert.py` 在可读和不可读文档中分别重放三种直通标点，并验证没有间隔字符时开关两种状态的输出。

## Alternatives considered

- **继续依赖 TSF 文档前文**：不采用。浏览器、终端和代理文本存储并不保证提供 surrounding text，设置在这些宿主里会永久失效。
- **把所有未吃掉的字符都记入影子**：不采用。标点、快捷键或布局产生的非 ASCII 字符会让影子脱离文档，后续标点可能错误地走 ASCII 路径；只保留能确认的 ASCII 字母和数字。
- **把所有虚拟键码都转换成字符**：不采用。键盘布局、修饰键和输入法状态会使一般虚拟键码的字符含义不确定；只恢复字母、数字和数字小键盘这几类稳定映射。
- **只按虚拟键码补回，不看修饰键（第一版）**：已撤回。Shift+5、Ctrl+1、Ctrl+V 的虚拟键码都落在字母数字范围内，实机上把符号和快捷键记成了前文，就是上面两条回归。
- **只加修饰键判断，不问键盘布局**：不采用。能修掉美式布局上的两条回归，但 AZERTY 等布局的数字行不按 Shift 打出的是符号，英文模式下仍会被记成数字。
- **让 `_IsKeyEaten` 在键盘关闭时也填字符**：不采用。直通统计把 `_IsKeyEaten` 交回的非空字符当作「键盘可用」的证明（`_NotePassthroughStatistics` 的 `keyboardKnownEnabled`），为了影子改这条契约会波及它。
- **旧系统照样传 `0x4` 查询、失败再猜虚拟键码**：实现更少，但旧系统仍会改变死键状态，未知映射还可能把 AZERTY 符号记成数字。改为不调用、不猜测；代价是旧系统无法回读文档且缺 `wch` 时仍沿用原中文标点行为。
- **粘贴等快捷键之后把影子记成字母**：不采用。快捷键改了什么无从得知，只能让影子失效、由文档回答。

## Consequences

- 无法回读前文的 Windows 宿主在转发 ASCII 数字或字母后仍能按对应设置输出 ASCII 智能标点，英文模式下输入的字母数字也算。
- 标点、符号、快捷键、编辑键和其它非 ASCII 转发键会使旧上下文失效，不会把过期或错认的数字、字母带到下一次标点。读不回文档的宿主（例如经典记事本）在这些键之后出中文标点，与改动前一致。
- 英文模式下 Shift+数字行一律不记，即使布局此时打出的是数字（AZERTY）；这时退回文档回读，行为与改动前一致。
- `SmartPunctuationForwardedKey.h` 不再依赖 `<windows.h>`，`scripts/test-windows-native-run.py` 在任何主机上都会编译并执行这项测试；此前它在非 Windows 主机上被跳过，交叉编译的 CI 也只编译不执行。
- 策略测试覆盖带字符值、数字小键盘、非 ASCII、Shift+数字、Ctrl/Alt/Win 组合键和 AltGr；布局查询行为测试覆盖 Win7、Win8.1、1607 前后、Win11、未来与未知版本，并用调用计数断言旧系统不执行查询，验证未知字符不会从虚拟键码复活。移除原有源码字符串接线断言。`ToUnicode` 与真实死键的集成仍需 Windows 实机验证，便携测试不代替报告者环境。
