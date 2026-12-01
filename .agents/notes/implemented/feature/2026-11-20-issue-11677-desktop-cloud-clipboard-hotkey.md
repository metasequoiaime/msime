# Agent Note: 桌面三端按快捷键打开云剪贴板

Status: implemented

## Problem

`#11677` 希望在 macOS、Windows、Linux 上按快捷键一键打开云剪贴板。三端都已有不经快捷键的入口：macOS 输入法菜单的 `showCloudClipboard:`（`platforms/macos/src/input/InputController.mm`），Linux 的桌面面板动作 `cloud-clipboard`（IBus `ClientEngine.cpp`、Fcitx5 `FcitxEngine.cpp` 的 `launchDesktopPanel`），Windows 托盘的 `TrayMenuCommand::OpenCloudClipboard`（`server_main.cpp` 的 `tray_command`）。缺的是可配置的快捷键、冲突规则和每个宿主的按键接线。

维护者在 issue 评论里回答了四个问题：不设默认快捷键，用户在设置里录了才生效；用户可以改；录下的组合键与系统快捷键、其他应用或输入法自己的快捷键冲突、且平台查得出来时拒绝保存并说明冲突；只在水杉是当前输入法时生效，走输入法的按键路径，不注册系统全局热键。

## Decision

共享偏好增加 `keybindings.open_cloud_clipboard`，缺字段和空串都是不绑定，空串不写进文档。它是 `ToggleHotkeySlot::CloudClipboard`（字段名 `open_cloud_clipboard`），沿用 `KeyChord` 的写法、归一化和冲突表：与其他切换热键、随开关占用的组合键、macOS 维护键双向互斥；和快捷短语附加键一样必须带 Ctrl、Option/Alt 或 Command/Win，不带的会把打字键吃掉，`check_toggle_hotkey` 和 `Preferences::validate` 都拒绝。`msime_client_toggle_hotkey_chords` 多回一项 `cloud_clipboard`，宿主只按规范主键名和修饰键认键，不自己解析写法。`keybindings` 在设置同步里是 `Local`，这个快捷键不随账号或 WebDAV 同步。

录键试写（`check_toggle_hotkey`）对所有切换热键另外拒绝一张录键保留表 `recording_reserved_chords`：应用里通用的编辑快捷键 `Ctrl`/`Meta` + `C`、`V`、`X`、`Z`、`A`（占用者 `editing_shortcut`，界面说明这是复制、粘贴、剪切、撤销或全选的快捷键），以及 macOS 候选窗口删除第 1–8 个候选的 `Ctrl+Alt+Shift+Digit1`–`Digit8`（`InputController.mm` 的 `MSIMECandidateDeletionSlot`，占用者 `macos_candidate_deletion`）。这张表不并进 `occupied_toggle_chords`：那张表也约束读文档，已经存了这类绑定的旧文档会整份读不出来。读文档时只有这一版新增、没有旧文档的 `open_cloud_clipboard` 和同一版里 #11949 加的 `add_selected_word`（同样还没发布过）也查这张表，已发布的字段（包括快捷短语附加键）只在录新键时拦。

Linux 没有录键界面，只能手改偏好文档，读文档就是它唯一的关口。写法是 `keybindings.open_cloud_clipboard` 的一个字符串：修饰键按 `Ctrl`、`Alt`、`Shift`、`Meta` 用 `+` 连接、主键在最后，主键是 `KeyA`–`KeyZ`、`Digit0`–`Digit9`、`F1`–`F12` 或 `Period` 这类规范名（`Control`、`Option`、`Cmd`、`Super` 等别名和大小写读入时归一），例如 `"Ctrl+Alt+KeyV"`；空串或缺字段是不绑定。必须带 `Ctrl`、`Alt` 或 `Meta`。写法非法、不带这几个修饰键、与另一个切换热键或随开关占用的组合键相同（例如开着简繁切换时的 `Ctrl+Shift+KeyF`、默认的 `Ctrl+Period`、`Ctrl+Shift+KeyE`、`Ctrl+Shift+Space`），或者落在上面的录键保留表里时，`Preferences::validate` 拒绝整份文档，这个字段不单独回退。这条共享校验的契约这次不改。

### 各宿主的按键路径

- **macOS**：`AppearancePreferences` 解码出 `cloudClipboardToggleChord`；`InputControllerCloudClipboardHotkey.inc` 的 `handleCloudClipboardHotkey:` 接在 `handleKeyEvent:` 里快捷短语入口之后，中英文模式都认。命中时先像长按左 Option 开表情面板那样把组字上屏，再调菜单同一个 `showCloudClipboard:`；重复事件只吞不重开；安全输入期间返回 NO，组合键交给应用。
- **Windows**：TSF 在 `OnTestKeyDown` 和 `_DispatchKeyDown` 用同一条规则（`_MatchCloudClipboardHotkey`，判定在 `tsf/Global/CloudClipboardHotkeyPolicy.h`）认键：先看有没有 Ctrl、Alt、Win，再读缓存的偏好快照解码 chord；键盘停用（密码框、空上下文）和安全桌面不认。组合键带 Ctrl+Alt、不带 Win 时，命中后再用 `ToUnicode`（`0x4` 标志，不动死键状态）问当前键盘布局：按出可打印字符或死键就是 AltGr 打字（`tsf/Global/AltGrKeyPolicy.h` 的同一条规则，判定在 `CloudClipboardChordTypesCharacter`），组合键交给应用，例如匈牙利布局的 AltGr+V（@）、波兰布局的 AltGr+A、AltGr+E（ą、ę）。Windows 10 1607 之前没有这个标志，问一次会吃掉死键，所以那些系统上 Ctrl+Alt 组合键一律交给应用。认出后吃掉按下，非自动重复时发一个没有载荷、没有回复的 Main 事件 `FanyImePipeEventType::OpenCloudClipboard = 18`。这个事件由新的可选协商位 `FanyImeProtocol::CloudClipboardShortcut = 1u << 15`（`1u << 14` 已是中日英循环的 `TrilingualCycle`） 门控，不放进 `Capabilities` 和 `RequiredCapabilities`：新 TIP 配旧 Server 时不吃这个组合键，旧 Server 也不会收到不认识的帧。Server 只在找得到面板宿主（`preview_shell`，托盘里有「云剪贴板」那一行）时宣告这一位，没有面板时 TIP 不吃组合键。Server 的 `SessionPump` 只接受协商过这一位、当前持有焦点的客户端发来的这条事件，不交给事件处理器也不认领焦点；`server_main.cpp` 记下请求、叫醒界面线程，界面线程执行托盘同一个 `tray_command(OpenCloudClipboard)`，密码框照旧响一声拒绝。Win7 构建的 Server 和 TSF 同样生效。

  Windows 与另外两端有两处不同。一是密码框：TIP 只知道键盘停用（`GUID_COMPARTMENT_KEYBOARD_DISABLED`、空上下文）和安全桌面，读不到字段用途（InputScope），所以 UI Automation 报告为密码框、但键盘没停用的字段里，TIP 照样吃下组合键，由 Server 查出密码框后响一声拒绝；macOS、Linux 在密码框里把组合键交给应用。二是组字：macOS 和 Linux 先把组字上屏再开面板，Windows 不动组字。Windows 的组字在 Server 的会话里，上屏要走按键的回复写回文档，而这个快捷键是一条没有回复的独立事件；要上屏就得给它一条新的按键功能和 Server 回复，和 TIP 的延后按键队列、TIP 自己宿主会话组字的方案（韩文、注音、越南文、藏文）都要对齐，这次不做。面板不抢焦点，用户选的条目由面板注入到编辑器，那时组字照常由输入法处理。
- **Linux**：IBus 的 `cloud_clipboard_hotkey` 与 Fcitx5 的同名判断都照自定义语音键的认法：真实事件按 evdev 位置认 DOM code，合成事件回退到规范化 keysym，修饰键精确相等；命中时和 macOS 一样，正在输入（`editing_text` 或 `phrase_prefix` 非空）就先发 `MSIME_FINISH_COMPOSITION` 上屏，再调菜单同一个 `launch_desktop_panel("cloud-clipboard")`。整次按键（自动重复和松开）记在 `host_shortcut_strokes` / `cloud_clipboard_held_` 里，面板只开一次；密码框（IBus `blocked`、Fcitx5 `restricted()` / `privateInput()`）里交给应用。

### 录键界面与平台冲突检测

- **macOS**：原生设置窗口（`shared/settings-ui`）「按键」组加一行「打开云剪贴板」，由 `controls.rs` 的 `OPEN_CLOUD_CLIPBOARD` 规定只在 macOS 出现。`ShortcutRecorderRow` 点按钮后用本窗口的按键监视器录一次按键，Esc 取消、Delete 清除；`ShortcutChord` 把按键拼成规范写法，可打印主键按当前布局的无修饰字符认，与输入法认键一致。保存前经新的函数表入口 `check_toggle_hotkey`（`msime_client_check_toggle_hotkey`，追加在 `msime_rust_client` 表尾）试写；macOS 宿主在 Rust 通过之后再查 `CopySymbolicHotKeys` 里开着的系统快捷键，并以 `kEventHotKeyExclusive` 试注册一次查其他应用注册的全局快捷键（`MacSystemShortcutProbe.swift`），占用时回 `kind: "system_conflict"`，界面显示原因、原绑定不变。
- **Windows**：原生设置「剪贴板」页的「云剪贴板」组加一行「打开云剪贴板快捷键」，复用语音页的录键控件（泛化成 `toggle_hotkey_recorder`，语音那一行的行为、自动化 id 和提示不变）。冲突提示点名占用者；保存前以 `RegisterHotKey` / `UnregisterHotKey` 试注册一次，别的程序已占用或 Windows 保留的组合键拒绝保存（`settings/ToggleHotkeyRecorderModel.h`）。Ctrl+Alt、不带 Win 的组合键还用 `ToUnicodeEx` 问一遍每个已安装的键盘布局，任一布局上会按出字符或死键（AltGr 打字）就不让保存：输入法在那个布局下不会认它。Win7 的 Win32 设置窗口没有录键控件，这次不加。
- **Linux**：没有原生设置界面，设置页是共享 React（`packages/ui`），按 `AGENTS.md`「`packages/ui` 只修缺陷，不加新设置」不在那里加录键；Linux 宿主已经认这个偏好，录键界面随 Linux 原生设置迁移（[全部界面改为原生](../../proposed/architecture/2026-11-03-all-native-ui.md)）补上。在那之前只能在别的平台录（不会同步过来）或手改偏好文档。`packages/ui` 的冲突提示表补了 `open_cloud_clipboard` 的名字，免得在 React 页上给别的快捷键录到同一个组合键时显示原始标识，这属于缺陷修复。

## Historical audit

- [可重绑切换热键](./2026-10-21-rebindable-toggle-hotkeys.md)：部分重叠，沿用 `KeyChord`、槽位、冲突表和归一化，本篇只加一个槽位。
- [自定义语音切换键](./2026-10-24-custom-voice-toggle-hotkey.md)：部分重叠，Linux 认键方式、Windows 录键控件和 C ABI 解码都复用它；Windows 的语音键是 Server 的低级键盘钩子，本篇按维护者要求改走 TSF 按键路径，没有沿用钩子。
- [快捷短语附加快捷键](./2026-11-13-quick-phrase-extra-hotkey.md)：部分重叠，沿用「必须带非 Shift 修饰键」和 macOS 的认键入口位置；那篇的录键放在冻结的 AppKit 回退设置里，本篇放进 `shared/settings-ui`。
- [macOS 原生设置迁移](../../proposed/architecture/2026-11-29-macos-native-settings-migration.md)：部分重叠，新行按它的约定放在 `shared/settings-ui`，规则在 `controls.rs`。
- [macOS 字母快捷键跟随布局](../bug-fix/2026-10-09-macos-letter-shortcuts-follow-keyboard-layout.md)、[切换键布局身份](../bug-fix/2026-10-23-toggle-hotkey-layout-identity.md)：独立决定，录键和认键都照它们按布局字符（macOS）或物理位置（Linux、Windows 虚拟键）认。
- 原 `proposed` 跟踪笔记就是本篇，落地后移到 `implemented`。

## Alternatives considered

- **Windows 复用语音键的 Server 低级键盘钩子（`WH_KEYBOARD_LL`，以 `mode_view()` 判断水杉是否持有焦点）**：最强理由是改动只在 Server 一侧，不动 TSF 与 Server 的协议，语音键已经这样做并有测试。不用它，因为维护者明确要求走输入法的按键路径、不做系统级注册；低级钩子在所有进程的按键上运行，焦点判断只是事后过滤，和要求相反。
- **Windows 让 Server 按 KeyEvent 的键码和修饰键自己认 chord（照 Ctrl+Shift+J 的做法）**：最强理由是不必新增事件类型。不用它，因为 TSF 和 Server 各读一份偏好快照，改绑瞬间两边可能不一致，TIP 吃下的键会被 Server 当普通按键送进组字；独立事件让判断只在 TIP 一侧发生一次。
- **把录键加进 `packages/ui` 的共享快捷键页，Linux 和 macOS 立刻都有界面**：最强理由是 Linux 现在就能录。不用它，因为 `AGENTS.md` 规定 `packages/ui` 只修缺陷、不加新设置，界面正在全部迁到原生。
- **在宿主里另写一套组合键解析或冲突表**：能少一次 C ABI 调用，但会让写法和冲突规则在四个宿主间漂移，和既有决定相反。

## Testing

- `client-core` 集成测试 `cloud_clipboard_hotkey`：缺省不绑定且不写进文档、规范化往返、解绑、拒绝打字键、与切换热键和开关占用键双向冲突、开关关掉后可绑；每个槽位录键时拒绝编辑快捷键和 macOS 删除候选的组合键并点名占用者，多一个修饰键或换一个数字照常可绑；读文档时只对 `open_cloud_clipboard` 和 `add_selected_word` 拒绝这些组合键，已发布字段里存过的旧文档照常能读。`controls.rs` 单测和 `host-api` 的 `settings_controls` 测试覆盖新行只在 macOS 出现。`host-api` 集成测试 `cloud_clipboard_hotkey` 经 C ABI 验证解码不影响其他槽位、试写归一化和冲突点名。
- macOS：`shortcut-test --cloud-clipboard-hotkey`（ctest `cloud-clipboard-hotkey`）用合成会话验证缺省不认、修饰键精确匹配、中英文模式都打开面板、重复只吞不重开、有组字时先上屏、安全输入交还应用、解绑后交还应用。`native-settings-ui` 验证试写请求的字段、写入与清除、冲突和系统占用的提示，以及函数表入口和系统占用替身只对通过的非空写法查。
- Windows：`msime-tsf-cloud-clipboard-hotkey-policy`（含 AltGr 字符、死键、控制字符和带 Win 的判定）、`windows-toggle-hotkey-recorder-model`（含编辑快捷键的提示、删除候选的占用者名、哪些组合键要问布局）、`windows_ipc_contract`、`main_frame` 和 `session_pump`（协商位、焦点前忽略、焦点后打开一次）。
- Linux：`ibus-cloud-clipboard-hotkey` 走真实 IBus D-Bus 入口和替身启动器，覆盖修饰键、重复、松键、密码框和组字中先上屏；`fcitx5-cloud-clipboard-hotkey` 走真实 Fcitx 输入上下文，额外覆盖非美式布局的物理键和组字中先上屏。两项都纳入资源宿主门禁。

## Consequences

默认不增加任何绑定，老用户的按键行为不变；录了组合键的用户在水杉输入时一键打开云剪贴板，切到别的输入法后组合键回到应用。规则只在共享 Rust 写一份，四个宿主只做认键和打开同一个已有入口。

代价是 Windows 多了一个 TSF 与 Server 之间的可选协议位和事件类型，以后改这条路径要两侧一起改。平台冲突检测只覆盖系统登记过的快捷键：macOS 的系统快捷键表和 `RegisterEventHotKey` 注册，Windows 的 `RegisterHotKey` 注册和系统保留键；应用菜单里的快捷键、只在某个应用里监听的按键查不出来，用户录到这类组合键时，水杉是当前输入法的期间输入法先拿到它。Windows 上 AltGr 布局里会按出字符的 Ctrl+Alt 组合键不当快捷键，录键时也不让保存；Windows 10 1607 之前的系统上 Ctrl+Alt 组合键都不当快捷键。录键保留表让 Ctrl/Cmd + C、V、X、Z、A 和 macOS 的删除候选组合键不能再录给任何切换热键，但已经存在旧文档里的这类绑定照旧生效。Linux 暂时没有录键界面。

没有在真实 macOS、Windows、Linux 桌面上安装验收：TIP 在真实应用里吃键、Server 开面板、各平台密码框拒绝、两种系统占用探测和 Windows WinUI 新行都只由单测、合成会话和 CI 编译覆盖，WinUI 设置的改动只在 Windows CI 上编译。macOS 设置行的前后图来自基线和当前 `shared/settings-ui` 源码在离屏窗口里画出的真实 SwiftUI 视图，偏好是合成值，不是安装后的设置应用截图。
