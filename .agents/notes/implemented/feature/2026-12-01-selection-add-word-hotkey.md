# Agent Note: 桌面选中文字按快捷键造词

Status: implemented

## Problem

#11949 的报告者是 Windows 五笔用户，想像搜狗那样在任意应用里选中一段文字、按一个快捷键就把它加进词库。编码可能有歧义（多音字、五笔全码分叉、码表缺字），直接静默写入会写出错码，所以维护者定下只做前半段：按快捷键后打开已有的添加词条界面，预填选中的文字和建议编码，由用户确认；后半段「打开词库管理器并粘贴选区」不做。三个桌面平台（Windows、macOS、Linux）都要有，Windows 加五笔是第一优先。

## Decision

共享偏好新增 `keybindings.add_selected_word`，写法、规范化和冲突检查与 `toggle_voice_input`、`enter_quick_phrase` 同一套（`ToggleHotkeySlot::AddSelectedWord`），出厂不绑定，缺字段与空串都读成不绑定；和快捷短语入口一样必须带 Ctrl、Alt 或 Meta，因为它在没有组字时生效，不带这几个修饰键的写法会吃掉普通打字。`msime_client_toggle_hotkey_chords` 多回一个 `add_selected_word` 槽，`msime_client_check_toggle_hotkey` 接受同名槽位做录键试写。

建议编码归共享 Rust：`msime_client_dictionary`（以及 `msime_client_personal_dictionary_request`）新增只读动作 `selection_entry {text, scheme?}`，回答 `{kind, key, value}`。`value` 是去掉两端空白的选区；全是英文字母（可带 `-`、`'`）时加成英文词，其余按宿主报来的当前方案定种类，五笔按 `wubi_profile` 分 86、98、新世纪，粤语方案加成粤拼词（粤语方案只读粤拼个人词库，加成拼音词它查不到），其他方案一律拼音。粤拼词没有可靠的逐字粤拼来源，`key` 总是空串，由用户填；Linux 添加窗口和 macOS 词典窗口的种类列表为此补上「粤拼」，Windows 原本就有。拼音编码用主词库的 `hanzi_to_pinyin`；五笔编码用引擎新增的 `host::wubi_suggested_code`：单字取单字全码，词按新词学习已经在用的词组取码规则（`wubi::code::phrase_code`，取字根前缀的 `character_prefix` 从 `wubi_learning` 挪到 `wubi::code` 共用），码表读五笔查码那一份。缺字、全码前缀有分歧或码表里没有这一版时 `key` 为空串，由用户填。选区收不成一个词（空、跨行、带控制字符、超过 32 个字）时也不报错，`value` 和 `key` 为空、`kind` 照样按方案给，宿主打开空白的添加窗口，让按下快捷键总有回应；只有 `text` 超过 4096 字节才报 `selection unsupported`。这个动作不拿维护租约、不写任何东西。

三个宿主只做「认快捷键 → 读选区 → 打开已有的添加界面」：

- **Windows**：TSF 在 `ITfKeyEventSink` 里认这个组合键（`Key/SelectionWordShortcut.cpp`，规则在 `SelectionWordShortcutPolicy.h`），条件是没有组字、没有候选、没有排队按键、键盘没被禁用；AltGr 在 Windows 上读作 Ctrl+Alt，所以组合带 Ctrl+Alt 时先查当前布局按出的字符，是可打印字符就按仓库的 AltGr 规则（`tsf/Global/AltGrKeyPolicy.h` 的 `IsAltGrCharacter`）当作打字放行，不认成快捷键，WinUI 录键时也拒收这种组合并说明原因；`OnTestKeyDown` 只认领，`OnKeyDown` 发起只读编辑会话，用 `ITfContext::GetSelection` 加 `ITfRange::GetText` 读最多 64 个 UTF-16 单元，经 Aux 管道发 `AddSelectedWord|<方案>|<文字>` 给 Server；按住的自动重复只吞掉。Server 的 Aux 回调只核对、一秒内只受理一次、把请求写进状态目录的 `selection-word.json`，再把「打开新增词条」交给界面线程，由界面线程以 `--route=settings:add-word` 拉起原生设置，和托盘、工具栏打开设置一样。拉起窗口要 `CreateProcessW` 加最多 1.5 秒的 `WaitForInputIdle`，Aux 是单实例管道、回调同步执行，放在回调里会让这段时间里 TIP 发来的激活、键数统计和终端停用应答全部落空。窗口没拉起来时 Server 当场删掉请求文件，选中的原文不留在状态目录里。路由参数只收 64 个小写字符，带不了文字，所以文字走状态目录里的文件，设置窗口取走就删，超过一分钟的不认（`common/SelectionWordRequest.h`）。设置窗口把 `add-word` 落到「词库」页（不进共享路由词汇表的 `route_aliases`），调 `selection_entry` 后把词库种类切过去，弹出原来的「新增词条」对话框并预填编码和词条。录键行在「快捷键 › 按键设置」新加的「造词」组，复用语音切换键的录键控件（抽成 `toggle_hotkey_recorder`）。Win7 设置把 `add-word` 打开到「词库」页，不预填，也没有录键行；Win7 包的 Server 因此不写请求文件。
- **macOS**：输入控制器在没有组字、不在安全输入时认快捷键，经 `IMKTextInput` 的 `selectedRange` 和 `attributedSubstringFromRange:` 读选区，调 `selection_entry` 后打开 `DictionaryWindowController` 的添加词条表单，按返回的种类选好词库并预填。录键行在输入菜单「更多设置…」打开的原生设置窗口（`shared/settings-ui`）的「按键」组，由 `settings_controls` 的 `keybindings.add_selected_word` 一行决定显示；冻结的 AppKit 回退设置不加。
- **Linux**：IBus 和 Fcitx5 在同样的条件下认快捷键，从 surrounding text 取光标与锚点之间的文字（Qt 客户端按 UTF-16 单元换算），拉起新的 GTK4 小窗口 `msime-*-add-word`（仿照 `quick-phrase-clear` 的打包和启动方式），文字经环境变量 `MSIME_ADD_WORD_TEXT` 交过去，不进命令行参数。客户端没发布 surrounding text，或报来的光标等于锚点时，不设这个变量，窗口改读 PRIMARY 选区，那是应用自己公开的选中文字，保存前仍由用户确认。光标等于锚点不能当作「没有选中」：GTK3 的 `gtk_im_context_set_surrounding` 没有锚点参数，IBus 与 fcitx5-gtk 的 GTK3 客户端（Firefox、gedit、LibreOffice 等）总把锚点报成光标，当成空选区的话这些应用里选区永远到不了窗口。代价是真没选中时窗口可能预填 PRIMARY 里残留的上一次选区，用户可以清掉；三个平台都不读剪贴板，也不替应用按复制键。Linux 没有原生设置界面，`packages/ui` 又只修缺陷，快捷键暂时只能经偏好文档或 MCP 设置。

保存一律走各宿主原来的添加路径：Windows 是 `msime_client_settings_dictionary` 的 `edit`，macOS 是 `DictionaryWindowController` 原有的保存，Linux 窗口同样发 `msime_client_settings_dictionary` 的 `edit`，都由共享层先让输入会话放开词库。

## Alternatives considered

- **按快捷键直接写进词库，不弹窗口。** 一步到位，最接近搜狗的「快捷键 1」。没有采用：编码是猜的，多音字和五笔全码分叉时写进去的是错码，用户在打字时才发现，还得进词库管理删；维护者明确要求先给编辑界面。
- **出厂绑定一个组合键（例如 Ctrl+Alt+W 或搜狗用的 Ctrl+=）。** 装上就能用。没有采用：这几个组合键在编辑器、浏览器、终端里都有人用，新增的全局快捷键按仓库惯例（语音切换键、快捷短语入口）出厂不占用，由用户在设置里录。
- **由 Windows Server 的低级键盘钩子认快捷键、用 UI Automation 读选区。** Server 已有钩子和 UIA 探测，不用碰 TSF。没有采用：UIA 在很多应用里拿不到选区文字，焦点上的 TSF 文本存储才是输入法读选区的正路；钩子还会在水杉没激活时抢走组合键。
- **读不到选区时替应用按 Ctrl+C 再读剪贴板。** 覆盖面最大。没有采用：合成按键会触发应用里的复制副作用、覆盖用户的剪贴板，维护者明确不允许。
- **把文字塞进设置窗口的启动路由或环境变量。** Windows 的路由参数只收 64 个小写字符，设置窗口已开着时第二次启动只转发路由，环境变量到不了已有的窗口，所以改用状态目录里的一次性文件。
- **Linux 往 React 设置页加词条编辑和录键。** 改动最小。没有采用：`packages/ui` 只修缺陷、不加新设置；添加窗口按原生迁移方向做成 GTK4。

## Consequences

三个桌面宿主有了同一套「选中 → 快捷键 → 确认添加」的入口，种类判断和建议编码只在共享 Rust 写一份，五笔取码与新词学习共用同一条规则；拼音和五笔的建议都只是预填，最终写入仍经各宿主原有的校验和保存。代价是多了一个 Aux 动词、一个状态目录里的交接文件和一个 Linux 小窗口；Windows 的 Alt 单修饰组合（如 Alt+W）依赖 TSF 把带 Alt 的系统键交给 `ITfKeyEventSink`，代码里无法确认，和 Alt+Shift+H 一样待真机验证，录键时暂不拒绝；Win7 只打开词库页、不预填，也没有录键行；Linux 暂时没有录键界面。

Windows 的规则、交接文件（含拉起失败时删除）和路由有行为测试（`windows-selection-word-request`、`windows-settings-navigation`），在本机用 MinGW 编译通过，但没有 Wine，未在本机运行，CI 的 MinGW 作业也只编译不运行；TSF、Server 和 WinUI 设置的接线只经 CI 编译，未在 Windows 真机、报告者的五笔环境或任何真实编辑器里验收。Linux 的选区截取和环境变量交接有单测，IBus 冒烟用例覆盖认键、选区、光标等于锚点时交给 PRIMARY 和组字时不触发，GTK4 窗口与 Fcitx5 接线只经 CI 编译。macOS 的认键路由、录键行和解码有原生测试。共享层的偏好、冲突、C ABI 和 `selection_entry` 的种类与编码有 Rust 测试。

## Existing notes audit

[可重绑的切换热键](2026-10-21-rebindable-toggle-hotkeys.md)、[自定义语音切换键](2026-10-24-custom-voice-toggle-hotkey.md)和[macOS 快捷短语附加入口](2026-11-13-quick-phrase-extra-hotkey.md)部分重叠：沿用它们的 KeyChord 契约、冲突表和「出厂不绑定」惯例，本篇只加一个槽位。[全部界面改为原生](../../proposed/architecture/2026-11-03-all-native-ui.md)部分重叠：Linux 窗口和 macOS 录键行按它放在原生界面。[快捷短语清空](2026-11-12-quick-phrase-clear.md)部分重叠：Linux 小窗口照它的打包与启动方式。检索命中的五笔码提示、个人词库零权重行和词库维护等笔记不持有这项决定，不改。
