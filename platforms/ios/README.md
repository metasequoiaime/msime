# iOS App 与键盘扩展

命名词库的导入、多选管理与同步边界见[词库分组](../../docs/dictionary-groups.md)。

## 目录结构

App 业务位于 `App/Sources/<feature>/`，键盘扩展位于 `KeyboardExtension/Sources/<feature>/`，共享 SwiftUI/UIKit 位于 `SharedUI/<feature>/`；`KeyboardTests/`、`ServiceTests/`、`TransportTests/` 和 `UITests/` 分别覆盖键盘、服务、桥接和界面边界。

Xcode 工程由 XcodeGen 从 `project.yml` 生成，`project.yml` 是唯一权威来源；构建前先跑一次 `xcodegen generate`。生成的工程包含设置 App、`UIInputViewController` 键盘扩展和共享 Swift 适配层。输入算法与组合状态由 Rust Engine（`crates/engine`）管理；扩展只负责宿主事件、候选展示和文本提交。键盘扩展不直接使用桌面音频采集桥接。构建前需要先按下面的步骤把词库暂存到 `target/ios/EngineResources`。

**iOS 的产品宿主是 `platforms/ios` 的原生 App（`MSIMEApp`）**，它承载应用生命周期、图标与设置界面，并嵌入 `MSIMEKeyboardExtension`。设置界面是 `App/Sources/` 下的原生 SwiftUI 页面，App、`SharedUI` 和键盘扩展里都没有 WebView，共享 React 设置页到不了 iOS 用户（归属见[设置界面按平台归属](../../docs/ARCHITECTURE.md#设置界面按平台归属)）。扩展继续从 `platforms/ios` 编译唯一一份原生键盘、共享 UI、宿主桥接与平台服务源码，不依赖常驻桌面服务；App 与扩展各自打包已校验词库，并通过 App Group 共享状态。真机 target 使用锁定的 ML Kit Digital Ink 8.0.0，arm64 模拟器使用明确的无识别 fallback。

设置同步以 MSIME-Apple 远端 `develop@81e79abec7b53e7243fb8cbe82a42a4dde1e528f` 为固定来源，上传和应用输入方案、双拼方案、简繁、九键、按键音、触感及强度、词库学习、键盘皮肤、当前自定义皮肤，以及共享输入偏好中的调频方式、触发次数和线性步长（`input.frequency_mode`、`input.frequency_trigger_count`、`input.frequency_linear_step`）。iOS 平台适配器在 App Group UserDefaults 与共享 `PreferencesStore` 间同步键盘可直接修改的状态，应用前完整校验，Rust 偏好保存失败时恢复原生快照；未知平台字段原样保留在云端。iOS 英文建议开关属于键盘扩展直接读取的 App Group 原生偏好，由移动键盘反馈接口维护，不作为账号云同步字段，避免下载旧云值覆盖设备上的原生选择。凭据、联网授权、输入内容、词库和打字统计不进入设置同步。

键盘的剪贴板面板在本机历史旁边多了「云端」一栏，手机上在别的设备发到云剪贴板的内容可以直接上屏。键盘可见且有完全访问权限时每三秒轮询一次云端新条目，并用本地剪贴板的 `changeCount` 保护用户刚复制的内容；面板打开和点刷新仍会立即取列表，面板关掉后才回来的结果直接丢弃。自动接收成功后把文本写入 `UIPasteboard.general`，用户仍通过正常粘贴决定插入位置。可见键盘观察到的新复制会在云剪贴板开启且设备获批准后自动上传，正文读取服从 iOS 的粘贴授权，拒绝或失败后不反复重试同一次复制。初始未知时间的本机内容和刚换账号／中继前的内容不自动补传，收起键盘后不保证继续监听。本机历史菜单仍提供「发到云剪贴板」。手动发送要等面板确认已登录才可点，发送前先读一次服务端的开关，关着时什么都不发（「云剪贴板未开启」）。没有完全访问时显示开启提示、不发任何请求；未登录显示「登录水杉账号后可在设备间同步剪贴板」。密码、新密码和验证码输入框（与按键统计同一条判断）里没有「云端」这一栏，轮询和面板都会停止。键盘能读到登录态，是因为 App 把账号会话存在 App Group 的钥匙串访问组 `group.app.msime.ios` 里，这个组 App 与扩展原本就有权限，不新增 entitlement，token 也不落到 App Group 文件里。服务端每次刷新都轮换 refresh token、并在旧 token 被再次使用时吊销整个会话，所以 App 与键盘对这份会话的每一次写入（登录、刷新、更新资料、退出）都经 App Group 里 `backend-account-refresh.lock` 的 `flock` 串行，持锁后先重读钥匙串：另一个进程已轮换过就直接采用，不再拿用过的 token 去刷新；刷新回来写入前再读一次，钥匙串已被清空或换成别的账号时丢弃这次结果，不会把已退出或已切换的会话写回去。共享的钥匙串是登录态的唯一依据，每次都重新读取，被另一个进程清空就按未登录处理。拿不到共享目录时不刷新。Tauri 公共组件的 iOS 工程把会话存在 App 默认访问组，它带的键盘因此显示未登录，这是已知限制。

云剪贴板是端到端加密的（协议见 `docs/cloud-clipboard-e2e.md`）：App 的云剪贴板页经 Rust 的 `msime_client_account_cloud_clipboard`（驱动和令牌都在 Rust 里），键盘仍经 `SharedUI/core/CloudClipboardDriver.swift` 调用同一个 Rust 驱动 `msime_client_cloud_clipboard_e2e`，文字在本机加密和解密，服务端只保存密文，搜索也在解密后于本机进行。设备身份和剪贴板密钥（密钥串）存在钥匙串里与账号会话同服务名、同访问组的通用密码项 `cloud-clipboard-keystore`，App 与键盘共用一份，所以算一台设备；退出登录清除会话时一起删除。新设备要由已获批准的设备在 App 的「云剪贴板」页核对 16 位核对码后点「允许」；本机等待批准时键盘的「云端」一栏只显示一行带核对码的提示，不显示内容、不上传。App 的云剪贴板页还能拒绝、移除设备和重置云剪贴板，移除和重置会换钥并清空云端条目，其他设备都要重新批准。

云剪贴板也可以不经水杉账号，改走用户自建的中继（`docs/cloud-clipboard-relay.md`）或 WebDAV 网盘（`docs/cloud-clipboard-webdav.md`）：「我的 → 云剪贴板」页（没有登录也能进）顶部的「云剪贴板同步方式」可以选水杉账号、自建中继或 WebDAV，地址和凭据在填写页里填好才保存（`App/Sources/keyboard/CloudClipboardSyncModeView.swift`），网盘先「测试连接」、通过才写偏好的 `cloud_clipboard_webdav`；令牌和应用密码不回显，留空沿用。App 和键盘都先问 `msime_client_cloud_clipboard_source`，选了中继或网盘就只走 `SharedUI/core/CloudClipboardRelay.swift`，出错也不退回账号：端到端加密的操作由 Swift 跑与账号路径同一个驱动循环，每个请求经 `msime_client_relay_cloud_clipboard_exchange` 发出，开关、置顶、保留、删除和清空经 `msime_client_relay_cloud_clipboard`。中继的密钥串是钥匙串里同服务名、同访问组的另一项 `cloud-clipboard-relay-keystore`（带着中继的绑定，退出账号不删），App 与键盘共用；第一次同时使用时写入在一把 flock 里比较设备身份，同一台设备只登记一次。网盘日志的本机缓存放在 App Group 容器的 `cloud-clipboard-relay/`，不进设备备份。

本地剪贴板历史的搜索对应 Windows 剪贴板页上方的“搜索剪贴板”，同样是不分大小写的子串匹配，保持原有顺序。两处都能搜。键盘扩展没法往自己的搜索框里打字，所以键盘剪贴板页右上角的放大镜会换出一块自带的键盘（数字行加 26 个字母），剪贴板里常见的链接、验证码、电话和英文都能搜。搜索时「保存剪贴板」按钮和状态行收起、标题显示搜索词，好让手机高度的面板在字母键上方还能放下记录；「返回」先退出搜索，再关闭面板。要按中文搜，用 App 的“输入设置 → 剪贴板历史”：它和键盘通过同一个共享 ABI 读写 App Group 里的同一份历史，在这里固定、删除、清空或保存的记录，键盘下次打开剪贴板页时就能看到，反过来也一样。App 用 `PasteButton` 保存系统剪贴板，不会弹出粘贴授权提示；点一条即复制。iPhone 上右滑固定、左滑删除，每条显示三行；iPad 的宽度下每条显示六行和完整日期，固定和删除也可以用指针右键菜单。

“关于水杉 → 诊断日志”对应共享偏好中的 `diagnostic_log.server`，与 macOS、Linux 的宿主日志同一个字段，随设置同步。开启后，键盘扩展在 App Group 的偏好目录写入仅所有者可读的 `diagnostic.log`，记录键盘加载（是否有完全访问、手机还是 iPad）、出现与收起、共享设置是否应用、运行时初始化或词库恢复失败，以及系统内存警告——iOS 会结束占用内存过多的键盘扩展，“键盘突然消失”的反馈最需要这一行。键盘加载（`keyboard_loaded`）、建好键盘界面（`keyboard_built`）、画出第一帧（`keyboard_shown`）、出现（`focus_in`）、共享设置应用（`preferences_applied`）以及内存警告前后（`memory_warning`、`memory_released`）这几行带进程的内存读数：`mem=` 是 `phys_footprint`，即系统判断扩展是否超限时用的数，`avail=` 是 `os_proc_available_memory()` 给出的离上限的余量，都向下取整到 MiB。按 SDK 头文件，进程「不是 App」或已经超限时这个函数返回 0，模拟器上也是 0，日志把这种 0 写成 `avail=-`，表示系统没给出余量，不表示没有上限；余量不足 1 MiB 时写的是数字 `avail=0`。键盘扩展在真机上能不能拿到余量还没有实测。`keyboard_loaded` 另带建引擎会话之前的 `base=` 和会话刚建好时的 `session=`，两者之差只有引擎会话，再与相邻几行相减就能分出界面和第一帧各占多少。`memory_released` 带 `engine_cache=reset`（没有组字，当场清了引擎缓存）或 `engine_cache=deferred`（正在组字，留到这次组字结束再清），留到组字结束的那次清完后写一行 `engine_cache_reset`，同样带读数。host-api 自己报告的行经 `msime_client_set_diagnostic_sink` 转进同一个文件，只记类别、不记细节（细节里可能有包名、路径和错误原文），写成 `host_api: <类别>`，例如音效包载入失败，以及整句联想「增强」挂上的是哪一档逐键重排：`host_api: keyboard reranker onnx large`（8x448）、`onnx small`（6x256，自测时大的超过 10 ms）、`onnx small (low memory)`（进程可用内存不到 120 MiB，没加载大的）、`bundled model`（没有 ONNX 模型，退回随包的 sentence-model.safetensors）或 `missing`。键盘进程的第一个会话在日志配置之前建立，那一次的行看不到；之后的会话和「增强」开关切换都会写。除这些数字外每条记录只有事件名，截到 192 字节的可打印 ASCII，不含按键、输入文字、候选、凭据、路径或服务响应；文件超过 1 MiB 时保留一个 `.1` 副本。键盘没有完全访问时无法写入 App Group，此时静默不写，不影响输入。App 的这一页可以开关、分享和清空日志；iPad 在同一页直接显示最近的记录，iPhone 另开一页查看。Windows 专用的 `diagnostic_log.tsf` 不在 iOS 显示，原值保留以便跨平台同步。反馈页同样链到这一页，并和 Windows、macOS 的反馈页一样列出 QQ 交流群（点一下复制群号）和 Telegram 群组。日志行里不写峰值；双击品牌键的气泡另给峰值（`task_vm_info.ledger_phys_footprint_peak`，启动以来的高水位），键盘进程一活好几天，内存警告前后的高水位比当前值更能说明问题。

“输入设置”页的「默认中英文」读写共享文档的 `default_ime_mode`，与桌面端同一个字段。新打开的键盘从这个模式开始；按中/英键切换后，这次打开的键盘一直保持用户的选择，设置页的修改也不会在输入途中翻转模式。以前桥接层在建立会话时把它强制覆盖成 `chinese`，现在不再覆盖。桌面端用 `ime_mode_scope` 按应用记住中英文，但 iOS 不告诉键盘扩展正在哪个应用里输入，没有可以作为键的应用标识，所以 iOS 不使用这个字段（共享层的 `HostCapabilities::ime_mode_scope` 也把 iOS 排除在外）。网址、邮箱等字段带来的临时英文仍按原来的规则处理，离开字段后恢复。同一节的「沿用上次的中英文」是 iOS 上唯一能做的记忆：它对应桌面端 `ime_mode_scope` 的全局记忆，按应用的那一种在 iOS 上没有可用的键。打开后，新键盘从用户上次按中/英键（或 Shift）选的模式开始，还没切换过时仍从「默认中英文」开始；网址、邮箱字段临时切到的英文不记录。键盘进程在两次出现之间会被销毁，所以记录放在 App Group（`ImeModeMemoryPreference`），不进共享文档，也不随设置同步到其它设备；开关变化时清掉旧记录。同一页五笔组的三个开关——五笔混拼（`wubi_mixed_pinyin`）、候选显示剩余编码（`wubi_code_hint`）、四码唯一候选自动上屏（`wubi_auto_commit_unique`）——都直接读写共享文档，没有 App Group 兼容键：页面写文档，键盘把同一份文档交给 host-api，候选的剩余编码、引擎的混拼回退和四码上屏都从它读。四码上屏关闭后，四码唯一的词留在候选列表里等空格或数字键选它。

键盘扩展与原生统计页（`App/Sources/settings/TypingStatisticsView.swift`）都从 App Group 的 `MSIME/typing-statistics.json` 读取聚合计数，所有读写都经 `msime_client_typing_statistics` 交给 `client-services` 的共享统计存储，与 macOS 同一条路径，并以同一锁文件串行更新。键盘为每次上屏带上本地日期和小时，共享存储据此记下每日活跃时长（两次上屏间隔不超过 10 秒计入）和每小时字数；原生统计页新增「节奏」标签，显示今日与平均速度、今日活跃、连续天数、日均、最多与最快的一天和今日时段分布，算法与共享统计页的 `activityMetrics` 一致，iPad 宽窗口一行放四格，手机两列。「趋势」标签下的「按日明细」对应 Windows 统计页的同名表格，列最近 30 个有记录的日子（日期、字数、中文、英文、数字、标点、其他、活跃、速度，「其他」收下其他文字、表情、符号和旧记录里未分类的部分，各列相加等于字数）；iPad 宽窗口照原样画九列，手机每天一行字数加一行分类小字。右上角可把全部保留的日子导出为带 BOM 的 UTF-8 CSV（活跃时长以分钟计），交给分享面板。与共享存储一致，新装时统计默认关闭，需在统计页右上角菜单里打开；已有统计文件里写着的开关状态保持不变。统计只包含分类计数，不保存实际输入文本。统计打开且有完全访问权限时，键盘还为每个软键记按下次数：26 键字母记作 `KeyA`…`KeyZ`，九键格位按格上的数字记作 `Nine0`…`Nine9`（日文假名格同样按手机键位映射），符号层的键记到产生该字符的 ANSI 键（如「！」记 `Digit1`），123、符、中/英、地球、表情、语音记作 `Soft*`，没有对应键位的键不计；按住删除连删只算一次，密码框不计，统计关闭时连内存里也不攒。计数在内存里按本地日期攒批，满 256 次、跨日（先写旧日期）、每 30 秒、键盘收起或宿主转入后台时经 `record_keys` 在统计队列里写入共享存储的 `dailyKeys`，只保存每个键每天被按下的次数，不保存顺序、时间和内容；清空统计会一并删除，保留期也同样裁剪。统计页的「按键」标签按选中的日期或累计画出 26 键键盘热力图，有九键记录时加画九宫格，另列最常按的五个键和键盘图上没有位置的「其他键」。键盘扩展收不到硬件键盘的按键事件，所以 iOS 只统计软键。

键盘扩展通过共享宿主策略执行智能标点的三条规则。**重复标点转中文**：刚以 ASCII 上屏逗号、句点或冒号后两秒内再按同一个键，把它换成中文标点并结束这次手势；只在文档里确实还是第一次按下留下的那个字符时才触发，组字中、有候选、换了编辑器都不算。**空格转英文**：刚上屏一个中文标点后按空格，把它改回 ASCII 并吞掉空格——人是在改刚打出来的那个标点，不是打了标点再打空格；这一条默认关闭，因为它改写的是用户已经看着落下去的字符。两者的快照由键盘持有而不是放进会话：它们属于宿主的编辑器，而键盘收起时会话会被销毁重建，一个跨过那道缝还活着的手势是错的。editor generation 取 `documentIdentifier` 的前八个字节，不用 `hashValue`（Swift 的哈希按进程加种子）。第三条是**直出**：中文跟随模式且 Engine 空闲时，逗号、句点或冒号紧跟 ASCII 字母或数字**且共享偏好中对应的 `smart_punctuation_direct_letter` / `smart_punctuation_direct_digit` 已开启**时保留 ASCII——这两个开关默认关闭，未开启时仍走 Engine 的中文标点；锁定中文或英文优先；已有组合、日语、英文和本地模式仍交给 Engine。扩展只从 `UITextDocumentProxy.documentContextBeforeInput` 提取紧邻光标的一个 Unicode 标量，不保存或记录宿主文字；中文/日文键帽显示值会先映射回 Engine 的 ASCII 标点输入，缺失上下文安全回退到 Engine 标点。

App 的“输入设置 → 标点”页直接读写共享 `PreferencesStore`：引号样式与方头括号样式（`quote_style`、`bracket_style`，页首两个选择器；直角引号下 `'` 出「」、`"` 出『』，空心括号下 `[` `]` 出〖〗，「繁体输出时用直角引号」随繁体输出开关变化）、智能标点及其四条子规则（重复转中文、空格转英文、数字后直出、字母后直出，总开关关闭时置灰）、成对标点自动补全、固定标点和「中英文之间加空格」（`chinese_english_spacing`，默认关：一次上屏的文字里汉字与英文字母、数字相邻处加一个半角空格，由 host-api 在全角转换之后处理，两次上屏之间不加；键盘自己直接写入的常用语、剪贴板、语音结果和符号不经过它）。这些开关没有 App Group 兼容键，页面通过 `MetasequoiaInputSessionBridge.loadSharedPreferences` / `updateSharedPreferences` 访问，不创建输入会话、不加载 Engine；写入与键盘共用同一份带 revision 的比较交换，写入失败时页面回读实际值并提示重试。键盘出现时 `reloadSharedPreferences` 只把这组标点开关（以及下面「候选与纠错」「辅助码」「本地输入模式」三页的 `quanpin`、`mixed_input`、`quanpin_helpcode`、`shuangpin_helpcode`、`local_modes` 五个对象，由下面「云候选」开关决定的 `cloud_candidates`，以及辅助码页选导入码表时写的 `plugins`）交给正在运行的会话（会话在组字中会排队到输入结束），输入方案等其他字段仍等下一个会话，避免键盘可见时方案被换掉。

成对标点自动补全打开时，Engine 上屏左半边（“ ‘ （ 《 〈 【）后键盘写入右半边并把光标放回中间；引号键每次都开一对新的，与 Windows 一致。右半边已经在光标右边，所以之后按它的键（`"` `'` `)` `]` `>`）只把光标移过去、不再写第二个，对应 Windows 的 `_TryStepOverPairedPunctuation`：否则（内容 再按 ） 会变成（内容）），而右引号根本打不出来。直角引号和空心括号（「」『』〖〗）的补全、改回前引号和跨过与此相同，键盘的符号键面和 123 层的两个引号键按快照里的 `punctuation_marks` 画。键盘记着自己补过的对（最内层在上，最多 16 层），只在没有组字时、在开这一对的同一个编辑器里、且光标右边确实还是那个右半边时才跨过去；宿主不报告光标后文字时以记录为准，这也和 Windows 相同。删除文档文字、拖动空格移动光标、换行都会清空记录；组字中按右括号照常连同候选一起上屏。

“输入设置 → 候选与纠错”页不显示全拼纠错开关；字母错位和相邻键误触均由 Engine 默认开启，已有明确保存的 `false` 仍生效。候选混输（`mixed_input` 的英文单词及触发字母数、符号、emoji、颜文字）仍在此页设置。符号混输（`mixed_input.symbols`，打出符号的名称时在候选里接着那个词给出符号，如「正负」后面是 ±）默认开，共享文档只在关掉时写这个键，页面读到缺键时按开显示。这些字段是嵌套对象，每次写入只合并一个子字段，其余子字段保持存储值。同一页的「以词定字」对应 `word_character.enabled`：桌面用 [ ] 或 - = 键只上屏候选的首字或末字，键盘扩展收不到硬件键（iPad 外接键盘也一样），所以 iOS 把它放进候选的长按菜单（候选栏和展开的候选面板都有），只对两个汉字以上的候选出现，`word_character.keys` 在 iOS 上不用。

正在拼写的内容缺省以「拼音分词」写进输入框（marked text），和 Apple 自带中文键盘、Gboard 一样，九键写的是拼音读音而不是数字；候选栏因此不再画读音，那一段收成零宽，候选从行首开始，不会随拼写变长被推着左右移动，顶栏高度也不变，这是「设置 → 候选栏 → 预编辑 → 编码显示」的内嵌模式。同一项在打字时还有三个入口：工具栏的「嵌 / 栏」按钮（本机开关 `keyboard.toolbar.preedit` 决定它排不排在工具栏上，缺省不排：九键的工具栏是定宽的等宽网格，多一个按钮会把收起键压到 14pt，26 键也排得很满，想要时在「键盘工具栏」里打开）、功能菜单的「编码栏」图块、字母键和底行键上下滑的「切换编码显示」动作，四处改的都是同一个值。选「编码栏模式」（App Group 键 `candidate.preeditDisplay`，缺省内嵌）时，编码改画在候选行上面单独一行，与全拼 14 键、18 键相同，输入框里不再写标记文本，顶栏因此高一行；14 键、18 键本来就有这一行，这一项对它们没有分别。日语假名和笔画字形同样写在输入框里，内嵌模式下也不再在候选栏左边重复画一次；韩语、注音、越南语、藏文写进输入框的就是正文，那一段读音照旧画在候选行左边。共享设置里的 `candidate_preedit_style` 和 Windows 的 `tsf_preedit_style` 在 iOS 上仍不读。候选栏仍显示两样东西：已选定的半个词（`phrase_prefix`），否则用户选过的字既不在文档里也不在屏幕上；本地输入模式的名称，因为它说明当前在哪个模式。日语写假名读音，韩语标记它的音节。全拼 14 键的组字是组码字母（`buguo`），写进输入框没有意义，所以它不写输入框，读音照旧单独一行画在候选上面。同一页「预编辑」里剩下的「双拼显示原始按键」对应共享设置 `shuangpin_preedit_uses_raw`，它开着时下面还有「原始按键按音节分隔」，对应 `shuangpin_preedit_separated`（共享设置页「双拼预编辑」的「双拼分隔」一档，#10717）：按键原样保留，只在音节之间加 `'`，例如自然码 `nimf` 显示为 `ni'mf`。「双拼显示原始按键」由 Engine 消费，关掉后双拼组字显示按键展开的拼音，例如 `ui` 显示为 `shi`，粤语双拼显示展开的粤拼，例如 `vodanz` 显示为 `ngo daa nei`（读音取首选候选用的那一个），编辑和回车上屏仍按原始按键；这两项和标点字段一样列在桥接层交给运行中会话的字段里，键盘进程不必重启，下次出现、空闲时就生效。

候选栏的配色是全局主题的一部分（`global_theme`，自定义主题是 `custom_theme`，App Group 镜像 `globalTheme`），在「设置 → 主题」里选，与电脑版同步；那一页的「外部皮肤与候选颜色」对应 `custom_theme.candidate_skin`（浅色模式皮肤）、`custom_theme.candidate_skin_dark`（深色模式皮肤）、`custom_theme.candidate_colors` 和共享的 `candidate_theme`，以前在「候选栏」页，现在按全平台信息架构并入主题页的自定义主题。iOS 的候选栏是键盘的一部分，默认和按键一起用键盘主题的颜色（首选候选用强调色、不填底；跟随系统的季节配色和经典兜底在浅色下改用同一色相加深到 WCAG AA 的首选字色 `KeyboardTheme.candidateAccent`，来自 Rust 的 `candidate_accent`，回车键和开启态仍是强调色）；只有打开 iOS 独有的“候选栏使用主题配色”开关（App Group `candidate_palette_follows_desktop`，不参与同步）后，候选栏才换成 client-services 为当前主题解析出的候选配色，也就是桌面候选窗画的那一套：首选候选用主题的高亮色，背景、文字、编号和描边取自主题；`system` 没有候选配色，开关打开也仍画原生候选栏。“明暗”选跟随系统时先看共享的 `theme`，再看系统外观。选外部皮肤或改颜色会切换到「自定义」主题，并以当前主题（或外部皮肤声明的底）为底。外部皮肤在桌面放进皮肤文件夹即可，iOS 的皮肤目录在 App Group 里，“文件”看不到，所以同一处有“导入皮肤”：从“文件”选一个含 `skin.toml` 的皮肤文件夹，经与 Tauri 壳相同的 Rust 导入（`msime_client_skin_import`，先校验文件夹名和清单，同名皮肤整个替换，最多 4096 个文件、256 MB）复制进去；浅色模式和深色模式各有一个皮肤选择器：皮肤只在它清单 `base` 所属的明暗下绘制，`light`、`paper` 底的列在浅色模式，`shuishan`、`night`、`ink` 底的列在深色模式，`system` 底的两边都列、选它同时写两个槽位。选用一款时只写它所属的槽位，与共享设置页的 `applyCandidateSkin` 同一条规则（`GlobalThemePreference.applyingPackage`）：写深色槽位时清掉旧文档放在 `candidate_skin` 里的深色皮肤，写浅色槽位时若深色槽位空着、原来的 `candidate_skin` 是已装的深色或跟随系统的皮肤，先把它挪到深色槽位（已经不在的皮肤直接覆盖）；深色槽位没设时深色模式仍取 `candidate_skin`，只设过一款皮肤的旧文档照旧。取消或删除一款皮肤只清放着它的槽位。列表只列支持横排的外部皮肤，只声明一种明暗的会标出来，两个槽位里的外部皮肤都可以删除。App 用系统颜色选择器编辑文字、背景、首选高亮和首选文字（`selected_text`，#10740，首选候选的字色，压过主题推出的强调色）四种颜色，也能一键恢复皮肤颜色，恢复时这四种一并清掉；iPad 并排预览浅色和深色，iPhone 只预览当前外观。主题、候选栏和输入三页顶部都有同一张候选预览卡，按当前主题、开关、候选字号和英文释义设置画出候选栏的样子。键盘下次出现时应用这些改动，不重建 Engine 会话。

开启“候选栏使用主题配色”后，`base = "canvas"` 的候选皮肤在普通条与展开网格（含九键三栏）绘制九宫格、前后层挂件与 APNG/GIF/WebP 帧动画。共享 Rust 校验资源，后台解码，按键复用；面板成功解码才启用贴图配色，失败使用可读回退。普通条固定高度不变，大留白与装饰等比缩小以保留文字空间；隐藏、切后台和系统减少动态效果时停动画。App 外部皮肤选择器的三词预览复用同一画布，按实际候选明暗加载，替换同名资源后随页面刷新重载；通用六词预览卡仍使用安全配色。预览专项为 `MSIMEKeyboardTests/CandidateSkinPreviewTests`，键盘专项测试为 `MSIMEKeyboardTests/CandidateCanvasTests`；其中上游实图验收从测试模拟器 App Group 的 `MSIME/skins/{green_leaf,sakura-night}` 读取固定上游包，未暂存时明确跳过，并将 16 张真实控制器栅格图写到 `MSIME/canvas-acceptance/`，不把这些图片提交进仓库。

传统装饰带及 `candidate_overlay_*` 同样由这份资源快照绘制，`candidate_overlay_index = 0` 跟随当前页实际高亮，其他序号从 1 开始；展开网格仍取普通当前页，云／AI 标注由 `candidate_overlay_strip_badge` 独立控制。图片、声明框、字号和偏移一起按候选条可用空间缩小，超宽文字实测缩字，达到最小字号后保留完整单行。坏图、越界与关闭皮肤清掉旧词，不增加键盘高度；尚未接入桌面装饰待机变换。

同一页顶部「字号与字体」一节的两个字号直接写共享文档的 `candidate_font_size` 和 `candidate_preedit_font_size`（默认 18 和 15，与桌面候选窗同一对字段）。iOS 候选用 Dynamic Type 绘制，所以默认值就是原来的 `.body` 和 `.subheadline`，其他值按同一比例放大或缩小，系统文字大小仍在其上生效。手机候选栏宽度有限，候选字号限制在 12–24、编码字号 12–20；停靠的 iPad 键盘是 12–32 和 12–24，浮动的小键盘按手机处理。桌面同步来的更大字号会被夹到当前表面的上限，不改写文档。候选行和编码行随字号变高、键盘整体随之加高，字号变小时行高不低于默认值，触摸目标不缩小。这两个字段只影响键盘自己绘制，不交给会话；键盘每次出现重新读取共享文档后即生效，候选面板同样按这个字号绘制。

同一节的「中文字体」和「英文字体」写 `candidate_font_family` 与 `candidate_english_font`，与桌面候选窗同一组字段；补充字体 `candidate_fallback_fonts` 没有编辑界面（各端设置页都不提供），由桌面的字体预设写入并随文档同步。键盘按桌面的顺序拼出字体链：英文字体在前，负责拉丁字母；其后是中文字体与后备字体，按 `UIFontDescriptor` 的 cascade list 补齐前者缺的字形；链里都没有的字形交给系统字体。链中只保留本机装有的字体：桌面同步来的 Microsoft YaHei、共享默认值 Noto Sans SC 在 iPhone 上都不存在，因此没人改过的文档照旧用系统字体（苹方）。字体按字号与 Dynamic Type 缩放，只用于候选文字，编码行与注释仍用系统字体。选择列表列出本机字体、每一项用自身字体绘制；文档里本机没有的名字保留在列表顶端并标明「未安装」，而不是悄悄换成别的。`candidate_font_controls` 与 `candidate_english_font` 两个宿主能力位因此对 iOS 打开。

同一页的「云候选」是 iOS 自己的开关，存在 App Group（`candidate.cloudCandidates`），默认关闭：共享文档的 `cloud_candidates` 默认开，Windows 和 Android 照此联网，但 iOS 键盘对外承诺默认离线，所以桥接层在建立会话和每次重新读取共享文档时都用这个开关覆盖会话里的 `cloud_candidates`，覆盖值从不写回共享文档，桌面同步来的开启值也不会让 iPhone 自行联网。开启并允许完全访问后，键盘在组字停顿 0.35 秒时向会话取 `online_query`，按会话给出的 HTTPS 地址查询 Google 输入法服务（连接和总时长各 2 秒、回复上限 256 KiB、拒绝重定向、不带 Cookie 和缓存），把原始回复交回 `apply_cloud_response`，由共享层解析、判断组字是否仍是当时那一个，再渲染它返回的视图。共享文档启用了 AI 助手候选（`ai_assistant`）时沿用同一流程，它不受「云候选」开关控制、只看 AI 助手自己的开关，同样需要完全访问：云候选之后按会话生成的请求描述 POST，回复交给共享解析器，再以 source 1 应用；凭据只在描述里经过，不记录。

完整 iPad 键盘开启数字行时，切到数字九宫格或扩展符号页保留第五排（#8210）：数字九宫格补括号、货币和上标（英文下是 ASCII 括号），#+= 页补 1–0。补充行与字母数字行同高，分体和行距跟随原键盘；iPhone、窄窗口、关闭完整按键和源九键等布局不增加排数。原生布局回归见 `KeyboardFormFactorTests`。

「每页候选数」对应桌面端的 `candidate_page_size`，同样是 iOS 自己的设置，存在 App Group（`candidate.pageSize`），范围 1–9，默认 9：共享文档的默认值 6 是按桌面候选窗口定的，而且分不清用户选的 6 和默认的 6，直接沿用会把现有 iPhone 的候选栏悄悄改短。桥接层像云候选一样把它覆盖进会话，并随每次重新读取共享文档交给正在运行的会话（组字进行中则等空闲再换）；候选栏的编号读的是会话实际拿到的值，所以符号键盘和 iPad 数字行的数字键与编号始终一致，其余候选在展开面板里。组字时按下超出本页编号的数字什么也不做，不会把数字写进输入框。宿主能力 `fixed_candidate_page_size` 仍报告 iOS 不使用共享文档里的页大小，共享设置页因此不显示那一项。

「AI 服务」页在「在键盘中启用 AI」打开后多出「候选栏 AI 候选」开关和候选数量（1–10，默认 3），对应桌面端 `[ai_assistant]` 的 `enabled` 和 `candidate_limit`。开启时页面把已经发布给键盘的那份配置（服务商、接口地址、模型）写进共享文档的 `ai_assistant`，密钥不写：桌面端把密钥放在 `ai_assistant.tokens` 里，iOS 的密钥只在与键盘共享的钥匙串里，写进可同步的共享文档就等于把它发到别的设备。键盘出现和重新读取共享文档时（`AICandidatePreference.credentialEndpoint`），只有共享文档的接口地址与键盘已保存配置的地址相同，才从钥匙串取出密钥，经 `msime_client_set_ai_credential` 只放进本次会话的内存，由它为当前服务商签名请求；地址不同、开关关闭或配置被删除时收回。共享文档里没有自定义提示词时，请求使用与 Windows 默认 `[ai_assistant].prompt` 相同的联想提示词（`DEFAULT_CANDIDATE_PROMPT`）。关闭「在键盘中启用 AI」或删除密钥会同时关闭候选栏 AI 候选。

同一处的「提示词」页对应桌面 AI 设置里的「自定义一 / 二 / 三」：分段选择器决定用哪一个（`ai_assistant.prompt_id`），编辑器写入对应的 `prompt_custom_1`…`prompt_custom_3`，点「保存」、切换槽位或离开页面时写入共享文档。留空（包括只有空白）时共享层发送内置提示词。编辑器放在单独一页，是为了手机上有整屏的编辑空间。

「AI 服务」和「语音服务」页的「测试连接」对应桌面端的凭据测试（`api_credential_test.cpp`），检查的是页面上正在填写、尚未保存的地址、模型和密钥（密钥留空时用已保存的那个）：AI 发一条只要求回复 OK 的请求，文件转写服务上传一秒静音的 16 kHz WAV，只看 HTTP 状态是否为 2xx，不管返回内容；豆包实时语音走同一条 WebSocket 握手，静音得到空转写也算通过，因为能拿到转写结果就说明鉴权已被接受。联网识别服务的默认地址、六种 HTTP 服务的模型列表与文档链接，以及豆包流式接口顺序与标题，由 `VoiceProviderCatalog` 经 `msime_client_voice_provider_catalog` 读取共享 Rust 目录；iOS 的服务名称、顺序和模型列表首项默认值保持，已保存的地址与自定义模型照旧恢复。豆包的「流式接口」与 Windows 设置页相同：整句流式（`bigmodel_nostream`，说完返回整句，官方推荐用于输入法）或双向流式（`bigmodel_async`，默认，返回增量结果）；两种接口的 `result` 一个是对象、一个是分段列表，iOS 和 Windows 一样两种都读。「边说边识别」对应 Windows 的 `stream_inline_preedit`（共享偏好 `voice_input.stream_inline_preedit`，默认开）：打开时 App 用 `AVAudioEngine` 采集 16 kHz PCM16，每攒够 200 ms 就发出一帧，豆包返回的中间结果实时显示在录音按钮下方，停止录音后发出末帧并等最终结果。Windows 把中间结果直接写进光标处的组字区；iOS 上豆包在 App 里录音识别，所以中间结果显示在页面上，最终文本照旧经语音交接送回键盘。实时识别失败时整段录音仍然保留，可以改为按原方式发送。文件转写服务没有中间结果，不显示这个开关。

「语音服务」页的「识别语言」「录音提示音」和「识别后润色」读写共享偏好的 `voice_input`，与桌面同一组字段：`language`、`sound_enabled`、`start_sound`/`end_sound`（总开关打开时，下面分出「开始录音时」「结束录音时」两个开关，对应桌面的开始、结束录音提示音；总开关关着时两声都不响，两个分开关也就收起）、`polish_text`/`polish_enabled`、`polish_prompt_id` 和 `polish_prompt_custom_1..3`。内置方案的名称和 id 读取共享 Rust 目录生成的 `VoicePolishPresetCatalog.swift`，由 `export_polish_prompt_catalog --write` 同步更新并用 `--check` 校验；Swift 只追加三个自定义槽位。预设提示词和自定义槽的回落规则不在 Swift 里另抄一份，App 经 `VoicePolishPrompt.cpp` 直接调用 macOS 与 Windows 共用的 `shared/voice/PolishPrompt.h`；识别文本同样包进 `<asr_text>` 发给模型。桌面单独配置润色服务和密钥（文本润色 API），iOS 默认复用「AI 服务」页已保存的服务与钥匙串密钥，免得同一把密钥填两遍；「润色服务」页可以改成单独设置，服务商预设与 AI 服务页同一份（含 Groq），接口、模型存在本机，密钥另存一份钥匙串条目，即使与 AI 服务同一主机也互不覆盖，都不写进可同步的共享偏好。关掉「单独设置」立即回到 AI 服务，已填的单独服务保留下次再用。内置的几种润色方式只能查看提示词，要用别的提示词就写进一个自定义槽；自定义槽留空时发送内置的「精炼整理」。没有可用服务或润色失败时保留识别原文，结果区也可以随时改用原文。识别语言按共享规则只发语言部分（`zh-CN` 发 `zh`），「自动识别」、SiliconFlow 和豆包不发。录音时按钮下方有一条实时音量波形，对应 Windows 语音浮窗的输入电平：普通录音读 `AVAudioRecorder` 的电平，边说边识别读每段 PCM 的 RMS，每秒采样 20 次。录音会话会压住系统提示音，所以开始提示音放完才开始录音，结束提示音在停止录音之后播放，两者都伴随一次触感反馈。「录音时暂停其他声音」读写共享偏好的 `voice_input.mute_system_audio`：iOS 不能把其他 App 静音，能做的是让录音会话独占音频（`.record`），正在播放的音乐和视频因此停下，录完再由系统通知它们恢复；关着时改用 `.playAndRecord` 加 `.mixWithOthers`，其他声音照常播放，输出仍走扬声器而不是听筒。共享默认值在 iOS 上是关，与 HarmonyOS 相同：抢走别人的音频不该是默认行为。

「语音输入」页的「语音标点」读写共享偏好的 `voice_input.punctuation_mode`，四个取值和名称与 Android 相同（智能添加 `auto`、省略句末标点 `omit_trailing`、省略所有标点 `omit_all`、空格代替标点 `space`），出厂是 `auto`，识别结果原样上屏。规则只在共享层的 `msime_client_voice_punctuation`，Swift 侧 `SharedUI/voice/VoicePunctuation.swift` 只认取值、调用它。它只处理最终文本，在所有识别服务和润色之后处理一次：键盘听写在开始聆听时读取取值，结果上屏或存进语音交接前处理；App 语音页在显示识别原文和润色结果前处理，发送到键盘的就是处理后的文字；键盘领取「语音结果」时不再处理。处理后只剩标点时，键盘和语音页都提示「没有识别到文字」。同一组里的「自动添加标点」仍然只决定豆包请求要不要标点。

键盘里直接录音（`KeyboardDirectDictation`）：「语音服务」选的是说完整段上传的联网服务（EveryAPI、OpenAI、硅基流动、Groq、Mistral、阿里云百炼和自定义），并且没开「识别后润色」时，App 在回到前台、保存语音服务、删除密钥和改语音设置后，把服务地址、模型、请求格式、换算好的识别语言和提示音发布给键盘（`KeyboardVoicePublisher` → `KeyboardVoiceService`），密钥放进以 App Group 为访问组的钥匙串，与键盘 AI 的 `KeyboardAIService` 同一做法。长按空格时后台语音会话没开，键盘就自己录音：隐藏的 `WKWebView` 跑 `getUserMedia`（`KeyboardMicrophone`，只采集声音，不显示界面），按主 App 的麦克风权限采集 16 kHz 单声道 PCM16，松开后把整段录音按 App 的请求格式发给服务，结果照常经 `insertVoiceResult` 上屏，不打开 App。后台会话开着时仍交给 App；本地模型、系统识别、豆包和打开了识别后润色时撤下发布，照旧打开 App。键盘里打不开麦克风（主 App 还没拿到过麦克风权限等）时退回打开 App 的老路，由 App 请求权限。

“词库”页的「输入习惯」一节直接读写共享文档的 `learning`、`frequency`（调频方式、触发频次、线性步长）、`candidate_english_gloss`、`candidate_translations`、`translation_target_language`、`translation_secondary_language` 和 `candidate_translation_scope`，与 Windows 同一组字段和取值范围：调频方式多了「不调频」，触发频次和步长为 1 到 10，释义语言多了俄语。「翻译范围」（`candidate_translation_scope`，缺键或不认识的值按 `highlighted`）在「候选词翻译」正下方，候选词翻译关着时置灰：选「仅当前高亮」时键盘的在线、账号和 AI 翻译只为视图里高亮的候选请求、只画在那一个候选下面，高亮换了候选就取消旧请求、保留已到的译文；离线英文释义和已装的其他语言离线词典照旧整页查，交给会话时每条带 `"gloss": true`，所以每个候选下面照常有。键盘每次出现都会用共享文档覆盖这些字段在 App Group 里的兼容副本，所以页面先写文档，写成功后再把结果镜像到 App Group，供键盘在下一次读取文档之前使用；只写 App Group 的旧做法会在键盘下次出现时被文档的值改回去。设置同步里的「词库学习」也改为写共享文档，并且在其他本机设置之前写入，写入失败时整次应用不改动任何本机设置。「候选与纠错」页的「英文单词提示」是 App Group 里的 `english.suggestions`，键盘在英文输入时直接读取，不在共享文档中。同一组在启用了五笔方案且「学习常用词」开着时多一行「自造词位置」（共享文档的 `wubi_phrase_placement`，#11863），选项与 Windows 相同：「同码词后」（`bottom`，默认）和「同码词前」（`top`），决定五笔新造的词入库时排在同码已有词之后还是之前；缺键或不认识的值按 `bottom` 读，选回 `bottom` 时删掉这个键而不写默认值。它和输入页的五笔开关一样在会话空闲时交给活着的键盘，下一次造词就按新位置入库。

“词库 → 翻译服务”页选择候选释义联网补充时用哪个服务，对应 Windows 的腾讯云机器翻译、小牛翻译和自定义接口（DeepLX 兼容服务，或用自己密钥的 DeepL 官方 API），写入共享文档的 `tencent_tmt`、`niutrans`、`custom_translation`、`translation_account` 和 `translation_ai`，与其他宿主同一组字段。默认是「不使用在线翻译」，键盘不联网翻译。选择顺序与共享层一致：小牛翻译开着就用它，否则看自定义接口，否则腾讯云的两个密钥都可用时用腾讯云；这些都不适用时，只有用户在这一页显式选了「水杉账号」（`translation_account` 为 true）才把当前页的中文候选词发到 `api.msime.app`，带的是应用首次启动时注册的本机匿名账号（`MetasequoiaImeApp.init`，存于 App Group，键盘共用；键盘先于应用运行时在首次翻译时注册），账号不会作为兜底。选「AI 辅助」（`translation_ai` 为 true）时复用「AI 润色与回复」页发布给键盘的服务商、接口地址、模型和钥匙串里的 API Key，要求那一页打开「在键盘中启用 AI」并保存过配置，但不要求打开「候选栏 AI 候选」（`ai_assistant.enabled`）；它排在水杉账号和三个自有服务之后，腾讯启用而没有密钥时同样轮不到它，与共享层相同。以前候选栏 AI 候选开着、又没选别的服务时键盘会隐式用 AI 翻译；共享层读旧偏好时，若这一页从没存过（腾讯仍是默认的开着、没有密钥）、服务商、接口地址和模型都已填写，把这种情形一次性写成选中「AI 辅助」（`Preferences::settle_translation_ai_selection`），升级后照旧有译文。在这一页存过「不使用在线翻译」等非腾讯选择的文档里腾讯已被写成关，不迁移：那是明确不要在线翻译，旧版却照样把候选发给 AI，升级后不再发。页面显示「AI 辅助」是否就绪与键盘取令牌用同一个判断（`KeyboardAIService.translationToken`）：已发布的配置要指向文档里的接口地址，钥匙串里也要取得到令牌。旧版本在没有配置任何服务时默认走水杉账号，升级后这个字段缺省即为未选择：主释义语言或第二释义语言不是英语时，那一行释义会收起，英文释义只剩离线词库；已登录水杉账号的用户同样如此，要恢复需在这一页重新选「水杉账号」。腾讯云在共享默认值里是开着的，所以页面选别的服务（包括水杉账号和不使用在线翻译）时会显式写入关闭。用户选了某个服务但凭据不完整（空值、`<占位符>`、`FAKESECRET_` 示例值）时键盘不联网翻译，不会悄悄把文字发给没选的服务。请求由共享层构造和签名（`msime_client_{tencent,niutrans,custom}_translation_http_request`），回复也交回共享层解析；键盘只负责收发字节，腾讯云签过名的正文按原样发送、不重新序列化。腾讯云每批最多九个词，小牛翻译和自定义接口逐词请求，单词限 256 字，源语言固定中文。iOS 只允许 HTTPS，自定义接口填 HTTP 地址时不会被调用。键盘出现时重新读取这组设置，切换服务或凭据会清空已缓存的释义，包括还在路上的回复。页面的「测试翻译」用当前表单（未保存也可）翻译「你好」。iPhone 与 iPad 使用同一张表单，iPad 显示在设置分栏的详情区。

「输入 › 翻译」的「显示读音」写共享文档的 `candidate_pronunciation`（默认关，App Group 镜像 `candidate.pronunciation`）。音标表是共享资源包 `pronunciations`（ECDICT 生成的 `en-phonetic.db`，约 5.7 MB，锁在 `resources/pronunciations.lock.json`），不随 App 分发：开关打开而表没装时这一组多出「离线英文音标词典」下载行，点「下载」才联网，`IOSResourcePacks` 校验后装到 App Group 状态目录的 `resource-packs/pronunciations/`。键盘只读本机文件：开关打开、表在、方案走释义时顶栏为音标多留一行，英文候选读它本身，中文候选读英语释义的第一行，在释义工作队列上调 `msime_client_pronunciation_request`（`supplementary_resources` 指向 `resource-packs`），按文字缓存；音标画在释义下面单独一行，展开网格在音标到了之后多一行，读屏在释义后念「音标 …」。见 `.agents/notes/implemented/feature/2026-11-01-mobile-candidate-pronunciation.md`。

法、日、西、俄、德、韩语目标的释义行读另一个资源包 `target-pronunciations`（维基词典生成，CC BY-SA 4.0，约 3.6 MB，锁在 `resources/target-pronunciations.lock.json`），主目标语言是这六种之一而它没装时设置页多一行「离线外语读音词典」；键盘只画主目标语言一行释义，读音也只读这一行，下载那一行和键盘按同一种语言判断，日语给罗马字。见 `.agents/notes/implemented/feature/2026-11-01-target-language-gloss-readings.md`。

设置里不提供「自定义候选释义」编辑入口。键盘 Engine 仍会在建会话时读取其用户目录（`MSIME/user`）里的 `custom_translations.txt`（每行「源词 Tab 译文」，`#` 开头为注释，同一源词以最后一次为准，优先于内置词库、学到的释义和在线翻译），但 App 不再提供编辑或从“文件”导入的界面。

“输入设置 → 辅助码”页分别设置双拼和全拼的辅助码：开关、方案（蓝天小雨点、自然码、首右2.0、首右plus、小鹤、加加、五笔 86）以及是否在候选栏显示辅助码，默认值与 Windows 相同（双拼蓝天小雨点并显示，全拼自然码不显示）。全拼或双拼组字时点一下 Shift，下一个字母作为辅助码交给 Engine，用于缩小候选；五笔、九宫格、日语和本地模式不使用辅助码。全拼 26 键组字时默认保留 ⇧，点一下再输字母即臂辅助码；「键盘 → 布局 → 组字时保留 Shift」（共享偏好 `touch_quanpin_shift`，默认开）关闭后改为「分词」（送 `'` 断开音节，见 `.agents/notes/implemented/feature/2026-10-15-quanpin-touch-separator.md`）。九键、14 键和 18 键的分词键不受它影响。辅助码表不在词库发布里，由仓库自带在 `resources/helpcodes/`：`stage-resources.sh` 把七个方案的表按 Engine 读取的文件名（`crates/engine/src/assets.rs`）复制到 `EngineResources/helpcodes/`，资源校验只放行这一个目录，钉住的词库文件仍逐个校验。缺了这些表，Shift 字母会被当作辅助码吃掉却不缩小任何候选。候选栏显示的辅助码来自 Engine 给每个候选的注释，桌面版把它加括号接在词后，iOS 放在候选下方，与五笔编码提示一致，不带括号。

同一页可以导入自己的辅助码表（#7176）：双拼、全拼两组各有「导入辅助码表…」，用系统文件选择器选一个 UTF-8 的 `.txt`（不超过 1 MiB，先按字节限长、再严格解码，GBK 等编码直接提示改存）。正文经 `msime_client_plugins` 的 `import_helpcode_table` 装成 `kind = "helpcode"` 的插件包，放进 App Group 共享状态目录下的 `plugins/helpcode/<id>`，也就是键盘 `preferences_directory` 下的那一份；成功后写 `plugins.helpcode_pack_quanpin` 或 `helpcode_pack_shuangpin` 选中它。方案列表在七个内置方案之后列出导入的码表（「名称（插件）」，选中的包不在了显示「id（插件，未找到）」）；选内置方案写 `schema` 并把包的选择清空，「已导入的码表」里左滑删除，删的是正在用的码表时退回内置方案。选择规则在 `HelpcodeChoicePolicy`，与共享设置页 `helpcode-page.tsx` 和 Android 相同；码表按辅助码表包的严格规则校验，桌面 `helpcodes/custom/` 能用的宽松表在这里可能被拒，提示里写明文件名、原因和行号。「输入」页的「辅助码方案」同样列出导入的码表。键盘重读设置时把 `plugins` 交给活着的会话，会话空闲时用新选择重建 Engine，下一次聚焦时 host-api 再按插件目录的戳换表，所以重新导入同名文件后下一次聚焦就跟上。

全拼和双拼组字时可以按音节编辑拼写，对应 Windows 组字里的 Ctrl+Backspace 和 Ctrl+←/→（共享 C ABI 的 `SegmentBackspace` / `SegmentMoveLeft` / `SegmentMoveRight` 三个命令，macOS 用的是同一组）。手机上没有 Ctrl，所以按住删除键时每一下退掉光标前的一个音节，拼到一半发现哪个音节错了，可以退回那里重拼，而不是整串丢掉；拼写删空后连按随即停止，不会继续删进文档。拖动空格移动组字光标时，慢拖仍按字母移动，快速一甩（横向速度不低于每秒 900 点）按音节跳。九键的数字串在选出拼音前还没有确定的音节，五笔编码不由音节组成，所以九键、五笔和其他方案保持原来的行为：按住删除键清空整个组字，拖动空格只按字符移动。组字时轻点候选栏左侧的读音，会在候选栏下面打开放大拼写编辑条（#10591，与 Android 同一个界面）：一行 22pt 的拼写和强调色光标，右边是「完成」，键盘为它高出一行，候选照旧可点。在拼写上点哪个字母，光标就移到它前面；左右拖动按手指的位移移动光标，拖到两端时持续移动并滚动长拼写；删除和插入照旧用键盘本身。九键画的是拼音读音，光标按九键键位对到数字上（`CompositionCaretPolicy`，与 Android 同一套换算）。「完成」把光标移回末尾（共享 C ABI 的 `MoveEnd`）并收起；组字结束或变得不可编辑时自动收起，再点一次读音保持打开。26 键和九键的拼写写进输入框、候选栏不再画它时，读音那一段画一支笔做入口，不再收成零宽。读音单独一行（14/18 键）时，它和候选行之间的皮肤行距也点得到读音。空闲时同一个位置仍是本地输入模式菜单；日语读音、五笔 14 键和本地输入模式不能编辑。VoiceOver 把入口读作按钮「编辑拼写」，放大拼写可用上下轻扫逐个按键移动光标。原来的「编辑拼写」系统菜单（光标移到开头、移到末尾、删除光标后的字母）随之去掉。

滑行输入（#5347）：在「键盘 → 手势 → 滑行输入」打开（App Group `keyboard.gesture.glide`，默认关，只存本机、不随设置同步）后，全拼 26 键的字母层上一根手指可以不停地划过字母键，抬起后由 Engine 把这一笔解码成全拼字母，像依次轻点那些键一样进入组字（共享 C ABI 的 `msime_client_glide`）。判定由键盘做（`GlideTyping`、`GlideTypingGestureRecognizer`）：手指从按下的字母键移到另一个字母键、且横向离开按下点至少 0.4 个键宽才算滑行，这时取消原来那个键的触摸，它不上屏、放大预览一起收起，键区上画一条强调色的轨迹，抬手淡出；在此之前一切照常，轻点不会被推迟。滑行开始前第二根手指落下就放弃判定、照常打字，滑行中落下的手指不输入任何东西。请求是 a..z 的键中心、一个字母键的大小和至多 1024 个 `[x, y, 毫秒]` 采样，都在键区坐标里；Engine 不处理（方案不是全拼、英文或本地模式、解不出音节）时整笔丢掉，系统打断时什么都不发送。双拼、九键、五笔、手写、笔画、注音、韩语、符号层、英文和本地输入模式下不滑行，Shift 把下一个字母变成辅助码时也不滑行。滑行不另加按键音或振动。

双拼触点纠错（#10018）：26 键双拼（小鹤、自然码、微软、首道，不含 14/18 键和本地模式）下，字母键和微软双拼的 `;` 在按下时记下手指在键区（`KeyAreaStackView`）坐标里的位置（`KeyboardKeyButton.touchDownLocation`，取按下点不取抬起点，落在键距里被归给这个键的触摸也是真实位置），松手输入时连同字母经共享 C ABI 的 `msime_client_touch_character` 交给 Engine，Engine 按落点给按错邻键的纠错整句计价；宿主不算距离。字母键的几何（a..z 二十六个键和显示时的 `;` 的布局矩形，不受按下缩放影响）经 `msime_client_set_key_geometry` 注册，只在布局矩形变了（旋转、单手、分离、键距行距、`;` 显隐）或会话重建后才换一个代次重新注册，在按下一键之前核对，不是每键都发（`TouchPointPolicy`）。触摸取消、滑出按键松开、改输角标时按下点都清掉；`sendActions`、开着 VoiceOver 时的激活、辅助码的大写和其他方案照常走 `msime_client_character`。落点只在会话内存里，不落盘、不进统计。调试导出：「诊断日志」开着时，键盘每次注册成功就把注册给引擎的那份 JSON 原样写到 App Group 的 `MSIME/debug/key-geometry.json`（与 Android 的 `debug/key-geometry.json` 同名，内容没变不重写，刚打开日志时补写已注册的那份；没有完全访问时写不进 App Group，只记一行 `key_geometry_export_failed`），评测拿它替换参考布局。模拟器上用 `xcrun simctl get_app_container <设备> app.msime.ios groups` 找到 `group.app.msime.ios` 的目录，真机用 `xcrun devicectl device copy from --domain-type appGroupDataContainer --domain-identifier group.app.msime.ios --source MSIME/debug/key-geometry.json`。用例在 `KeyboardTests/input/TouchPointTests.swift`；设了 `TEST_RUNNER_MSIME_KEY_GEOMETRY_EXPORT=<目录>` 跑它时，会把 iPhone 竖屏（小鹤、微软）和 iPad 横屏分离式键盘的几何写成 `ios-iphone-portrait.json`、`ios-iphone-portrait-microsoft.json`、`ios-ipad-split.json`；这几份是测试宿主里按屏宽和模拟的 iPad 特征排出来的，不是键盘扩展在系统里真正注册的，只作对照，定参以上面的调试导出为准。

“输入设置 → 本地输入模式”页对应 Windows 的“实用功能”：快捷短语、日期与时间、Unicode 码点、表情、颜文字、超级简拼、英文补全、临时日语和拆字逐项开关，写入共享文档的 `local_modes`，默认全开。拆字（Engine 的 C 模式）按部件的全拼找不会读的字，例如 `huohuohuo` 得「焱」、`nvzi` 得「好」，部件之间可以加 `'`，ü 写 `v`；候选后面画 Engine 给的带调读音（焱 yàn），不论全拼、双拼还是九键都画，VoiceOver 读作「读音」。共享文档缺 `chaizi` 键时 host-api 在触屏平台上按开处理，和这里缺键读作开一致；桌面平台缺键是关。Windows 靠 Shift 加大写字母进入这些模式，iOS 26 键支持按住 Shift 再点对应字母（如 C 拆字、E 表情、K 快捷短语），其他键面仍从候选栏名称或工具面板的“本地输入”进入（全拼 14 键的读音单独一行，空闲而候选栏还开着时也可以点读音行上的名称）；关掉的模式 Engine 不再打开，所以键盘也把它从两处列表里去掉，全部关掉时入口置灰。

表情浏览器以远端默认分支固定来源 `MSIME-Apple@7de60fb5c5590f33e7f515db7e595a1d7e848ad1` 为交互基线，在键盘工具栏和功能菜单提供入口，按 Unicode 固定顺序显示最近、笑脸、人物、动物、食物、旅行、活动、物品、符号和旗帜，每行八项，支持删除和返回。为适配共享客户端架构，iOS 不复制 Apple 扩展内的 SQLite 读取器，而是在串行后台队列通过共享 C ABI 分页读取已验证 `msime-others.db`；每页、游标、文本和注释均有边界校验，过期分类结果不会覆盖当前页。选择后通过正常 `UITextDocumentProxy` 路径插入并记录最多 24 项的去重最近使用；打开面板前先由 Engine 完成已有组合，不保存或记录编辑器上下文。

符号面板（符号键）左侧先是手机上常用的常用、中文、英文、数字、网络五组，随后接上 Engine `msime-others.db` 符号目录的全部大类（标点、数学、货币、箭头、形状、爱心、字母、游戏、文化、自然、人物、更多），与 Windows、macOS 和鸿蒙的符号面板是同一份目录；分类栏可以上下滚动。目录大类在打开面板时一次列出，某一类的符号在点到它时才在后台队列按游标分页读取，同一符号挂在该类多个子组下只显示一次，切换分类后迟到的结果会被丢弃。目录以后新增的大类按原名显示；资源未就绪或目录读取失败时只剩那五组，面板照常可用。用过的符号按最近使用的顺序排在最前面的“最近”里，最多 30 个（五列六行），对应 Windows 表情面板打开时先显示的最近使用；它和表情的“最近”分开记录，因为一个符号可能是 `@gmail.com` 这样的一串文字，放不进八列表情网格。没用过符号时不显示这一栏。

符号面板底栏的放大镜打开符号搜索，对应 Windows 符号面板的搜索框。和表情搜索一样，键盘扩展里没有文本框，所以分类栏换成面板自带的字母键盘，已输入的字母显示在放大镜按钮上；`msime-others.db` 符号目录的每个大类都带英文、全拼和拼音首字母关键词，于是 `arrow`、`jiantou` 和 `jt` 都能找到箭头。结果跨所有大类、去重后在网格里显示，最多 255 个，由后台队列经共享 C ABI 查询，迟到的旧结果会被丢弃。点结果和浏览时点符号一样：插入、记入“最近”，面板没锁定时随即关闭。没有结果、或目录读取失败时网格上方会给出提示；返回键先退出搜索回到分类，再按一次才关闭面板。目录资源未就绪时不显示放大镜。

面板最后一个标签是“颜文字”，对应 Windows 的颜文字目录：同一个共享 C ABI 以 `kaomoji` 目录分页读取 `msime-others.db`，1400 条共一个分组。颜文字是一行文字而不是一个图形，最长 59 个字符，塞不进表情的八列网格，所以这个标签按可用宽度排列：iPhone 两列，停靠的 iPad 键盘按每列约 170 点放到五六列；长度校验也只对颜文字放宽到 96 个标量。插入颜文字不写入“最近”，因为“最近”沿用八列表情网格。文字颜色跟随键盘皮肤，深色皮肤下仍然清晰。

表情面板标题栏的放大镜打开搜索，对应 Windows 表情面板的搜索框。键盘扩展里没有可以输入的文本框，而 Engine 按每个表情的拼音和英文关键词匹配，两者都只用字母，所以搜索时分类栏换成面板自带的字母键盘，输入的字母显示在标题位置，结果跨所有分类显示在上方网格里，点返回回到之前的分类。分类栏的位置换成“表情 / 颜文字”两个范围，对应 Windows 搜索结果里分开列出的 Emoji 和颜文字两组；从颜文字页打开搜索时先查颜文字，从其他分类打开先查表情，切换范围保留已输入的字母。颜文字的结果按颜文字页的宽列排版。Windows 面板把用过的表情、颜文字和符号记在同一份“最近”里；iOS 的“最近”是八列表情网格，放不下一行颜文字，所以用过的颜文字另记在“最近颜文字”里（最多 16 个，手机上两列八行），这一栏排在“颜文字”前面、按颜文字的宽列排版，没用过颜文字时不显示；表情结果照常写入“最近”。符号在键盘的符号面板里，不在这里搜索。

App「词库」里的个人词典对应 Windows 的用户词编辑：编辑器除编码和词条外还有权重（1 到 100,000,000，新词默认 100,000），列表每行显示当前权重；只改权重时仍以原词条为匹配依据排队，键盘在下次激活时交给 Engine 替换。导入除 JSON 外还有“纯中文”模式，对应 Windows 的 `importHans`：粘贴或选一个文本文件，每行一个汉字词，`#` 开头的行和空行跳过。拼音由共享 C ABI `msime_client_dictionary_hans_entries` 用随键盘扩展打包的 `msime-pinyin.db` 只读标注，不写任何用户数据，所以 App 可以先预览再入队，不必在 App 里启动 Engine 会话；含非汉字的行整批拒绝，与 Windows 一致，重复词只保留一次，单次最多 128 条（与 JSON 导入同一上限）。

iOS 的原生 App 在「导入个人词库」里有“词库文件”来源。桌面走 Engine 直接写入，需要维护锁，而键盘打字时持有这把锁，所以 iOS 不直接写入：共享 C ABI `msime_client_dictionary_import_entries` 用打包词库只读解析文件，返回可入队的词条和导入报告，App 再把词条放进键盘下次激活时应用的 App Group 队列。Engine 不接受的行（例如简拼，或音节数与字数不符）按行号计入“跳过”，重复词只入队一次，超出队列 128 条的部分记为“文件过长”，不会因为一行有问题就整批拒绝。Android 的队列导入走同一套解析和报告。使用时选词库类型（拼音、五笔、英文、快捷短语）和文件格式（标准、Windows、Rime），从“文件”选一个 UTF-8 文本文件，由同一个 C ABI 在后台解析，预览里列出将入队的词条，并用与桌面相同的措辞说明跳过的行、被截断的部分和两列顺序相反的文件，确认后入队。文件格式里还有「搜狗细胞词库（.scel）」：选它时词库类型锁定为拼音，文件选择器接受 `.scel`，读出的字节（同样不超过 1 MB）先经共享 C ABI `msime_client_dictionary_scel_text` 转成标准文本，再按标准格式交给同一个解析器；只取词和拼音，权重统一为默认值 10000，读不出读音或词的词条按词序计入“跳过”。受队列上限所限，一次只能导入一个细胞词库的前 128 个词，所以 iOS 上这个来源只够试用，不算完整支持。送进解析器的只是转出文本开头的整行，最多 1001 行、不超过解析器一次收的 64 KiB：词长的词库（诗词、俗语）不到 1001 行就到 64 KiB，按字节截掉的部分同样报告为“文件过长”。

个人词典页的搜索框带“我的词条 / 拼音 / 五笔 / 快捷短语 / 英文”几个范围，对应 Windows 词库管理器按词库查找并调整内置词。“我的词条”只查用户自己的词；选某个词库再输入编码时，键盘在那一整个词库里按编码前缀查找，内置词条也会列出，并标“内置”。内置词条的编码和词随词库安装，不能修改：点开只能调权重，滑动可以删除。这些改动和其他编辑走同一个 App Group 队列，队列里的词条带着 `source: bundled` 标记，键盘同步时交给 Engine 就地修改，并记入日志，词库升级后依然保留。如果编辑改动了内置词条的编码或词，Engine 会拒绝。从文件导入或在表单里新建的词一律按用户词校验，不能自称内置。

个人词典页的「导出」对应 Windows 按词库类型导出：选类型和格式（词在前的标准格式，或编码在前的 Windows 格式）后点「生成导出文件」。App 不能在键盘可能持有词库时打开 Engine，所以导出和编辑走同一个队列：请求记在 App Group 的 `sync.json` 里，键盘下次同步、并且排队的编辑都已应用后，在一次维护窗口里按每页 1000 行调用 Engine 的 `export`，把结果写到 `PersonalDictionary/export.txt`，页面随后以桌面的文件名（如 `水杉IME-拼音用户词库.txt`）交给分享面板。导出规则来自 Engine，与桌面相同：拼音只导多字词，并带上调过权重的内置词，其他类型只导用户词。键盘扩展的内存上限远低于 App，所以一次导出最多 8 MB、20 万行，超出时在最后一个完整行处截断，页面说明只导出了前面一部分。

「词库 → 词库同步」把「我的词条」经用户自己的 WebDAV 网盘在设备之间同步（`docs/dictionary-webdav-sync.md`），不需要水杉账号：填写页与云剪贴板的网盘相同（测试连接通过才写偏好的 `dictionary_sync_webdav`，应用密码不回显、留空沿用），页面上有状态和「立即同步」、本机等待批准时的核对码、等待批准的设备和设备列表、被挡下的大批删除的两个选择，以及重置密钥、以本机为准重新开始和停止同步（`App/Sources/dictionary/DictionarySyncView.swift`）。全部经 Rust 的 `msime_client_dictionary_sync`（`SharedUI/core/DictionarySync.swift`），本机目录是 App Group 容器的 `dictionary-sync/`，词库的密钥串是 Rust 在里面写的文件，App 和键盘共用一份和同一把锁，所以是一台设备。App 回到前台时同步一次、在前台时按 Rust 给的间隔再同步，进后台就停（`DictionarySyncCenter.swift`）；键盘应用了 App 排队的编辑或候选栏删除词条之后在后台记录一次本机改动（`KeyboardExtension/Sources/dictionary/KeyboardDictionarySync.swift`），只在有完全访问、App 已经同步过、状态文件不超过 2 MiB 时才做。别处的词在 App 打开、并且键盘没有占着词库时写进本机。

英文混输开关只读共享偏好的 `mixed_input.english`。共享配置中的触发阈值、Emoji 与颜文字字段原样保留，iOS 不建立第二套偏好源，也不复制 Engine 的英文候选算法。

全角输入与其余五个宿主同一条链路：共享偏好的 `character_width`（App「标点」页的「全角输入」，与桌面设置同一字段）是键盘会话的起始宽度，键盘经 `msime_client_set_character_width` 告诉运行时，此后运行时完成的每一次提交都已转成全角；键盘只再转换自己绕过运行时直接写入的符号、空格、快捷标点与英文字母，手写、剪贴板、AI、语音和表情保持原文。键盘收起时会销毁会话、再出现时重建，重建后的会话会被重新告知宽度。功能菜单的“全角”开关只临时切换当前键盘；设置页重载时，只有 `character_width` 本身变了才覆盖它，保存其它设置不会清掉刚按下的切换。

组字中按中/英键、Shift 切到英文或按回车，和 Windows 一样把已敲下的字母原样上屏（`commitRaw`），不再替用户选首个候选；回车键在组字期间显示「确认」（日语为「確定」）。九宫格、全拼 14 键和日语例外：九宫格的原始按键是数字，14 键的原始按键是每组的首字母（按「你好」的键是 `bugao`），日语是在确认假名，这三者仍走 `finishComposition`；Engine 对 14 键的原样上屏同样改为结束组字取首选，其他宿主走 `commitRaw` 的路径也不会写出组码。规则集中在 `CompositionBoundaryPolicy`。Windows 用 Ctrl+Shift+Alt+C 清除候选缓存（`msime_client_reset_cache`，重新查询而不用 Engine 缓存的候选）；iOS 不把硬件键交给第三方键盘，这组快捷键按不出来，所以功能菜单最后一页（iPhone 上是第 3 页）有「清除候选缓存」，点了收起菜单，候选栏提示「已清除候选缓存」。功能菜单的「中文标点」开关对应 Windows 的中英文标点切换，只改当前键盘（经 `msime_client_set_chinese_punctuation`），从英文切回中文时恢复共享偏好的 `chinese_punctuation`，设置页只有这个字段变了才覆盖它；标点被锁定时开关置灰。锁定为中文时英文模式下的标点也交给运行时，出中文标点。Windows 在锁定中文时会强制打开标点开关，而 Engine 只要开关关着就不出中文标点，所以共享宿主层把「锁定中文」连同开关一起交给 Engine，所有平台都按这个语义处理。

韩语方案（「韩语 26 键」，共享偏好里是 `korean`）是同一个输入法里的又一个方案，按两套式（두벌식）键位输入：字母键的键帽换成对应的韩文字母（자모），键盘只把键帽下面的 ASCII 字母交给 Engine，音节由 Engine 的自动机拼成（`DubeolsikKeyLayout`）。Shift 在这里是键位自己的上档，Q W E R T O P 上档出 ㅃ ㅉ ㄸ ㄲ ㅆ ㅒ ㅖ 并以大写字母发送，其余键上档不变；它不切英文，也不打开本地模式。正在拼的音节总是作为标记文本写进输入框，不受「行内预编辑」影响，候选栏显示这个音节，除了下文的汉字列表韩语没有候选；下一键开始新音节时，上一个音节随同一次快照的 commit 上屏。空格、回车、数字和光标移动先把音节上屏，再做按键本来的事（插入空格或换行、执行输入框的发送动作），所以回车键在组字中仍显示输入框自己的名称；标点一律是半角 ASCII，全角开关、中文标点开关、繁体输出、候选释义和本地输入都不作用于韩语。按住删除键一次退一个字母，退完音节后继续删文档里的字；拖动空格先把音节上屏再移动光标。

韩语组字时候选行末尾出现「漢」按钮，对应韩国键盘的汉字键（键盘扩展收不到硬件键，iPad 外接键盘也一样，所以只有这个按钮）。点一下发送共享命令 16（`MSIME_CONVERT_HANJA`，桥接层的 `convertHanja()`），按 libhangul 汉字表的顺序在候选条上列出正在组字的那一个音节的汉字，训音（훈음）以释义行的小字显示在汉字下方的第一行，完整显示（候选按训音的宽度加宽，不截断），不受「候选释义」开关影响，韩语方案的候选条始终为这一行留出高度；打开候选释义时，翻译和释义（离线词典、自定义与学习到的释义、在线翻译，与中文候选走同一条路径）排在训音下面。VoiceOver 把训音读作「训音」、翻译读作「释义」。训音只用于显示，不会上屏，也不出现在长按菜单里；按键字母不显示；再点一次关闭列表，列表打开时按钮带底色。只有单独的辅音或元音（如 ㄱ）时没有汉字，Engine 不处理这一下，字母继续组字，候选栏提示「单个字母没有对应的汉字」。列表打开时：点选候选、空格和回车提交汉字（空格、回车提交排在最前的那个，不再插入空格或换行，回车键显示带强调色的「确认」），数字键选择本页对应项，退格只关闭列表、音节继续组字；字母关闭列表并继续组字；标点、切换中/英和切换方案关闭列表并把韩文上屏；宿主移动了光标或换了输入框时音节原样留在文档里，键盘连发两次取消，让 Engine 也丢掉它（第一次只关闭列表）。汉字候选不学习，没有长按菜单。只能转换正在组字的那一个音节，已经上屏的音节不转换。汉字表编进了 App 与键盘扩展共用的引擎库，它的 BSD-3-Clause 声明（`resources/licenses/libhangul-hanja-BSD-3-Clause.txt`）作为 App 的资源随包分发。引擎里粤语、注音与笔画方案所用数据的声明（`resources/licenses/rime-cantonese-CC-BY-4.0.txt`、`resources/licenses/libchewing-data-LGPL-2.1.txt` 与 `resources/licenses/rime-stroke-LGPL-3.0.txt`）同样作为 App 的资源随包分发；随包的 `msime-cantonese.db`、`msime-zhuyin.db` 与 `msime-stroke.db` 旁边还各带一份同名数据的许可证文本。拆字反查的部件拼音表改编自開放詞典的漢語拆字字典（CC BY 3.0，提交 `e177ab54ce4edf255315a60593ffecbd8167e96b`），编在同一个引擎库里，它的署名与改动说明（`resources/licenses/kfcd-chaizi-CC-BY-3.0.txt`）和表中 Unihan 读音的 Unicode License V3（`resources/licenses/Unicode-License-V3.txt`）也作为 App 的资源随包分发，并列在关于页的开源许可里。

粤拼、大千注音和越南语是另外三个方案（共享偏好里分别是 `cantonese`、`zhuyin`、`vietnamese`），全新安装默认不启用，在 App 的「输入方案」里打开后出现在键盘的方案选择里（「粤 26」「注 大千」「越 26」），中/英键分别显示「粤」「注」「越」。粤拼和注音读随包的语言词库：两个数据库放在键盘扩展里 EngineResources 的同级目录 `language-dictionaries/`，host-api 准备会话配置时自动找到它们，键盘不另传路径；缺少某个数据库时，键盘的方案选择不显示对应方案，已经选中它的共享偏好由 Engine 退回最近一次的中文方案。App 本身不带 EngineResources，判断不了词库是否在，所以 App 里的方案列表照常显示这两项，也不会改写已经选中的方案。粤拼与全拼一样是字母拼写加候选，拼写里可以移动光标，标点、「中文标点」开关与中文一致。粤语双拼（`cantonese_shuangpin`）和微软双拼一样在第二排 L 右边多一个 `;` 键：引擎把 ing、ik 两个韵母放在 `;` 上，所以选了这个方案就一直显示，不设开关（#10099）；手机上这一排不再两侧缩进半个键，读屏念「分号，粤语双拼 ing 和 ik」，空闲时按它照常输入分号。越南语按 Telex（数字键为 VNI 声调）输入，是另一种语言而不是中文方案：从中文切到越南语再切回来，回到原来的中文方案。

笔画是另一个按语言词库提供的方案（共享偏好里是 `stroke`），全新安装默认不启用，方案卡片是「笔 5」，中/英键显示「笔」。它读随包的 `msime-stroke.db`，与粤拼、注音放在同一个 `language-dictionaries/`，缺少时同样不出现在方案选择里。键盘沿用九键的外框：左侧标点栏、右侧删除列和底部动作行与九键相同，中间的 3×3 网格换成 2×3 的笔画键「一 横」「丨 竖」「丿 撇」/「丶 点」「乛 折」「＊ 通配」，偏好是 26 键还是 9 键都显示这一块；键面画笔画，发给 Engine 的是字母 h s p n z x（通配 x 匹配任意一笔，只在已有笔画时可按，空组合时变灰）。候选栏和行内预编辑都显示笔画字形，「原始按键」样式也不显示字母。笔画只查单字，候选只读、不学习，没有长按菜单、辅助码和本地输入；数字键 1-9 选词，回车上屏键入的字母，空格上屏高亮的字，「123」切到九键的数字层，再点「笔画」回来。与粤拼一样是中文方案，会记为最近一次的中文方案；云端设置不上传它（与粤拼、注音、越南语相同），账号里的方案保持原样。

全拼九键组字时，候选栏左侧的读音显示 Engine 给的拼音读音（View 的 `nine_key_reading`，例如 `ning'bai`），不再是数字串：首选是英文词时是这个词的字母，多按或按错一键切不成音节时切不开的那一键显示成键上的一个字母（`ni'hao's's`）。没有读音时（英文专用模式）才显示数字。键区旁的拼音栏依次列出完整音节、下一个数字键上能起头一个音节的大写字母（选它限定下一个音节的首字母）和数字本身（选它直接上屏这个数字），VoiceOver 分别读作「选择拼音」「选择字母」「输入数字」。点候选栏的展开按钮打开的是三栏的九键面板：它只盖住键区，候选栏和读音留在上面，被盖住的键藏起来、皮肤背景照常透出；左栏是同一组拼音（点了锁定音节），中间是可以上下滚动的全部候选，右栏是「返回」「⌫」「重输」「笔画/拼音」「单字/全部」。在面板里选拼音、退格都会换一代候选，面板按新的一代重建而不关；数字全部锁定后退格先撤销最后一次锁定。「单字」只留单字，「笔画」把左栏换成五个笔画键（横 竖 撇 点 折），按下的笔画以 一丨丿丶乛 显示在笔画栏顶上，候选按首字的笔顺前缀筛选（`msime_client_set_nine_key_filter`），笔画模式下 ⌫ 先删笔画；没带 `msime-stroke.db` 的版本不显示「笔画」。面板在组字结束（含选词后整句上屏）、点「返回」或再点一下展开按钮时收起，组字还在的话同时清掉两种筛选。选了只覆盖前面一段的候选时面板不收起，换上剩余组字的全部候选（#9193，与 Android、HarmonyOS 相同，判断在 `CandidatePanelSelectionPolicy`）：「单字」留着，笔画筛选清空，因为它比的是刚选掉的那个字；普通候选网格同样留着。其他方案、本地模式仍是盖住整个键盘、带标题行的候选面板。普通候选网格（26 键、14 键、五笔、英文等）点展开按钮后同样盖住键区：候选换代但组字一个字都没变时——云候选与 AI 行到达、引擎放出暂扣的尾部、词库同步——面板留在原处换上新的一代并保留滚动位置，不再收起；收起会把键区藏一下再露回来，看起来就是「点了展开、闪一下就没了」。组字真的变了（上屏、退格、换方案）或收到内存警告时才收起。内存警告那一次仍要收（展开网格是键盘里最占内存的东西），但会在候选条上显示 4 秒「内存紧张，已收起展开的候选」，同时在键盘上自动弹出同一份读数气泡（只读式：4 秒后自己消失、不接触摸，正在打的字不会被吞掉一下，见工具栏那段），并写一行 `memory_warning_closed_picker`：`diagnostic.log` 在 App Group 里、未签名的测试包读不到，这行提示是设备上唯一能分清「换代」和「内存」的线索。面板样式「卡片 / 系统样式」（`CandidatePanelStylePreference`，App Group `candidate.panelStyle`）没有存值时按卡片样式画（`fallbackStyle = .card`），老用户升级后维持原来的样子。

全拼 14 键（`ChineseInputScheme.fourteenKey`，共享文档写 `fourteen_key`，引擎方案是全拼，默认不启用；「中文键盘」设置在 18 键加入后是 26 键 / 18 键 / 14 键 / 9 键四档，普通话方案列表也按这个顺序排）把 QWERTY 上相邻两个字母合成一键：`QW ER TY UI OP` / `AS DF GH JK L`（不缩进）/ `[符/分词] ZX CV BN M [⌫]`，键表在 `KeyboardExtension/Sources/input/FourteenKeyLayout.swift`，与 Android、HarmonyOS 和引擎 `KeyGrid::FourteenKey` 是同一张表，`scripts/test-fourteen-key-table.py` 核对。键用 `makeKey` 建，不进 `letterButtons` 和滑行的 `glideLetterKeys`，所以没有 Shift、滑行、双拼键位提示、角标和按键气泡；第三排两端键宽同 26 键的 ⇧（手机 44pt，iPad 按 ⇧ 占一排的比例），底行在 iPhone 和 iPad 上都是手机 26 键底行，不画数字行、不分体。点一下经 `gridKey`（`msime_client_grid_key`）送这一组的首字母，桥接层的网格是 `KeyGrid`（none / 九键 / 14 键），重建会话时重放、换方案时复位；切到 14 键之前按下、之后才到的 26 键字母被丢掉。组码不论「行内预编辑」怎么设都不写进输入框，读音行显示 `nine_key_reading`；拼音选择条（`readingSpellingStrip`）挂在读音行右侧横向滚动，显示时至少占半行，不盖住候选栏，内容同九键拼音栏但没有数字那一项；展开候选是九键的三栏面板。第三排左端键组字时是「分词」（送 `'`），空闲时是「符」（打开符号面板），两种状态都记作 `SoftSymbol`。两个字母的键长按弹出这两个字母，选中后先结束组字再上屏，L、M 不弹。英文模式和本地输入画 26 键，切回中文恢复 14 键；123 在中英文下都打开数字九宫格。账号同步上传 `input.schema=quanpin`、`platform.ios.keyboard_layout=fourteen_key`，同时照旧上传 `platform.ios.nine_key=false`：还不认识 `keyboard_layout` 的旧版本只读后者，在那里落成全拼 26 键。服务端字段表（`/v1/users/me/preferences/schema`，backend v0.54.0 起有这个键）里没有的键不上传，其余照常。「应用云端设置」时有 `keyboard_layout` 就按它切换，没有时退回 `nine_key`，并在云端是全拼、不是九键时保留本机的 14 键。映射、字段表过滤和合并都在 Rust（client-services 的 `account::ios_settings`，经 `msime_client_account_ios_settings_export`、`_apply` 和 `msime_client_cloud_sync`），App 只交出 App Group 里的键盘设置（`IOSCloudSettings.native`）。打字统计的来源是「全拼 14 键」，键位 id 是 `FourteenQW` 到 `FourteenM`。用例在 `KeyboardTests/settings/FourteenKeyKeyboardTests.swift`，设置各档在 `OnboardingUITests.testChineseKeyboardOffersEveryPinyinLayout`。

双拼 14 键（#9190）不新增方案值：在当前小鹤、自然码、微软或首道双拼方案下，设置页的「双拼键盘」选择 26 键或 14 键，写入独立的 `touch_shuangpin_layout`。键盘仍保留 `shuangpin_profile`，14 键按同一张 `FourteenKeyLayout` 键面经 `gridKey` 交给引擎；切换双拼方案、重建会话和回到中文时保留布局，英文、本地模式和不支持组码的输入框回落到 26 键。该字段目前只在本机共享偏好中保存，不改变 iOS 账号同步的全拼布局字段。

五笔 14 键（#9691）同样不新增方案值：当前方案是五笔时，设置页的「五笔键盘」选择 26 键或 14 键，写入独立的 `touch_wubi_layout`（默认 26 键，文档里不写默认值），与 `wubi_profile` 和 `touch_shuangpin_layout` 互不影响，切换 86/98 码表、换到别的方案再回来都保留。键面是同一张 `FourteenKeyLayout`，点按经 `gridKey` 送各组首字母（ZX 送 `z`，引擎在五笔里记作 `x`），桥接层 `switchToFourteenKeyWubi` 切到五笔后打开网格 2，重建会话时重放；Host API 在 iOS 上也按这个字段为五笔会话自动开网格。引擎按组展开码表、最多四码，第五键先顶首选上屏，四码唯一时按偏好自动上屏。读音行显示 `nine_key_reading`（首选编码的前几位，QW QW 首选「你」时是 `wq`），组码字母（`editing_text`）不显示、不写进输入框，也不进拼写菜单；没有拼音选择条，展开候选是五笔的候选网格而不是九键三栏；编码提示照常显示，其余候选按「编码前几位逐位落在已按的键上」比对（`FourteenKeyLayout.typedPrefix`）。五笔没有音节可分，第三排左端键总是「符」，不送 `'`，记作 `SoftSymbol`。长按、回车、英文、本地模式和网址、邮箱、ASCII 输入框的 26 键回落（密码框里系统不加载第三方键盘）、iPad 不分体和手机底行都与全拼 14 键相同，组字中读入的布局留到组字结束再应用。打字统计来源仍是「五笔」，键位 id 是 `FourteenQW` 到 `FourteenM`；这个布局同样只在本机，不进账号同步。

18 键（#8930，与 Android 同一张表）有两个入口：全拼 18 键是方案 `ChineseInputScheme.eighteenKey`（共享文档写 `eighteen_key`，引擎方案是全拼，默认不启用，网格 4），双拼 18 键是「双拼键盘」的第三档 `touch_shuangpin_layout=eighteen_key`（保留当前 profile，网格 5）。键面 `Q WE RT Y U IO P` / `A SD FG H JK L` / `[符/分词] Z XC V BN M [⌫]` 在 `KeyboardExtension/Sources/input/EighteenKeyLayout.swift`，`scripts/test-eighteen-key-table.py` 与引擎、Android 和四端统计白名单核对。三排从同一左右边界铺开，与 Android、HarmonyOS 相同：第一排七个等宽键，第二排六个键平分整行（`A` 与 `Q` 左对齐、`L` 与 `P` 右对齐，所以比第一排的键宽），第三排的分词键和 ⌫ 与字母键同宽、合起来也是七个等宽键；两个字母的键面在窄屏上只缩小不换行。点按、长按、分词、读音行拼音条、三栏候选面板、英文和本地模式回落、iPad 不分体和手机底行都与 14 键相同，借用数字页的返回键印「18键」。双拼 18 键两个字母的键可以左右横滑：键上挂 `EighteenKeySwipeGestureRecognizer`，横向超过 24pt 且大于纵向 1.5 倍才接手并取消这次点按，松手时把选中的字母以大写交给 `gridKey`（引擎把它当作这一组里的精确小写字母；引擎在 14 键和 18 键的全拼、双拼网格都收，iOS 目前只在网格 5 送），拖动时键面显示选中的字母；回到起点、第二根手指或系统取消都不输入，长按先识别时不再横滑，这些键上也不开始横滑光标。全拼 18 键只点按。账号同步上传 `input.schema=quanpin`、`platform.ios.keyboard_layout=eighteen_key`，旧版本读不懂这个布局时按九键开关落成全拼 26 键；打字统计来源是「全拼 18 键」（双拼仍记各自的双拼方案），键位 id 是 `EighteenQ` 到 `EighteenM`。用例在 `KeyboardTests/settings/EighteenKeyKeyboardTests.swift`。

九键切到数字层时固定是电话顺序：1 2 3 在第一排、7 8 9 在最后一排，按键输入的和 VoiceOver 读的都是显示的数字，字母层也是 1-2-3 的电话键位。所有键面按 123 在手机和 iPad 全尺寸键盘上都打开数字九宫格：26 键一族、14/18 键、手写、笔画、日文罗马字与假名九键、韩文、越南文、藏文、大千注音，以及英文和本地模式，26 键「长空格」也一样（数字九宫格有空格）；#+= 是完整的设计稿符号层，在那里按 123 回到数字九宫格。大千注音例外：它的 `， . / ; -` 被注音键占用，#+= 仍是原来每排十键的共享符号行（1–0、`, . ? ! ; : ' " @ /`、`( ) [ ] < > \ - _ =`，与 Android、HarmonyOS 相同），底行的切换键印「123」、回到数字九宫格，按下的字符由键盘按键面直接写出（「中文标点」开着时键面和写出的都是中文标点），不当作注音键。数字九宫格的返回键印进入前的键面（`KeyboardViewController.numberPadReturnTitle`）：26 键一族和手写「拼音」，14/18 键和笔画各自的短名，拼音九键一族「九键」，英文、本地模式、日文罗马字、越南文和藏文「ABC」，韩文「한」，假名九键「あいう」，大千「注」。#+= 页的返回键保持原来的字样（`moreSymbolsReturnTitle`）：中文版的 #+= 层「拼音」，英文版「ABC」（英文、本地模式、韩文、越南文、藏文），假名九键「あいう」。右列第三格的结束标点中文和日文是 ！，英文、本地模式和写 ASCII 标点的方案是 !；同样这些半角语境里，左列在 `+ - * /` 之后按 `@ : ; ( ) ' " $` 的顺序追加原来横排 123 页上的常用半角符号（已有的跳过，`NineKeySidebar.asciiDigitExtras`），邮箱框里的 `@` 由此仍在键盘层上；中文和日文不追加。用户在「数字键盘左侧符号」里自定义过这张表时，左列原样是用户的表，任何语境都不追加。数字页的键（含左列这些出厂项）原样结束组字再写出，本地模式和越南文、藏文里 Engine 当拼写的键（U 模式的码点数字、VNI 的声调数字、藏文组字时的 `+ - . /`）照旧交给会话，藏文左列的 `'` 总是先交给会话。旧版本写进共享文档的 `touch_number_keypad_order` 和 `touch_twenty_six_key_number_layout` 照常保留和同步，但设置页不再列出，键盘也不再读它们。拼音九键、九键双拼和笔画的数字层底行是 符 | 九键 | 0 | 空格 | 中/英 | 回车（`TouchBottomRowLayout.nineKeyDigits`），符 和切换键与字母层同一格、同宽（#10061，与 Android #9113 相同），符号栏里不再放第二个 符；从其他键面借来的数字九宫格底行仍对齐上方各列，返回键在它们 123 那一格，符 在符号栏第三排。

「键盘 → 手势 → 九键 flick 阈值」（#11244，共享偏好 `touch_nine_key_flick_threshold`，14–64pt、步进 2、默认 24，三端同步）只作用于拼音九键字母层的 1–9 键：以按下点为基准，沿上、左、右方向超过阈值时依次输入键面前三个字母；下滑和缺少对应字母的方向无动作，数字统一通过长按菜单输入。判定在按键里（`KeyboardKeyButton.nineKeyFlick*`、`NineKeyFlickPolicy`、`NineKeyFlickTracker`），一次触摸只判一次，判出后取消点按和长按；数字层、九键双拼和其他键面不接入。旧共享字段 `touch_nine_key_swipe_digits` 仍兼容读取，但不再驱动宿主行为。设置页写共享文档并抄进 App Group，下一次触摸使用新阈值。用例在 `KeyboardTests/settings/NineKeyKeyboardTests.swift` 的 `NineKeyFlickTests`。

「键盘 → 布局」里的「双拼键位提示」对应共享文档的 `touch_shuangpin_key_hints`，缺省为关。打开后双拼 26 键的字母键显示底部的声母/韵母提示，VoiceOver 也会读提示；关闭时字母回到键面正中；全拼、普通粤拼、英文和本地模式本来就不画。粤语双拼也画（#10438）：提示经同一个 `msime_client_shuangpin_key_hints` 用保留名 `cantonese` 取（`cantoneseShuangpinKeyHints`），由引擎从粤语双拼编码用的同一张表生成，每个键列出它上面的全部韵母（含 -p/-t/-k 入声韵，如 P「eon un ung ut」、`;`「ik ing」），声母只写不在自己字母键上的 gw（I）、kw（U）、ng（V）、j（Y）；会话跑的不是粤拼时给空表。设置里这一行在本版本有双拼或粤语双拼时列出。键盘每次出现时把文档里的值抄进 App Group（`keyboard.shuangpin.keyHints`）并重画键面。

注音方案换成大千键盘：四排键对应标准键盘的数字行和三排字母（含 `- ; , . /`），键帽画注音符号或声调（3 ˇ、4 ˋ、6 ˊ、7 ˙），按下时发送键帽下面的 ASCII 键，由 Engine 的注音编辑器拼音、选字（`ZhuyinKeyLayout`），输出固定为繁体，不经过简繁转换。空格在有待定音节时是一声，没有待定音节时打开候选列表；列表打开时点选候选或按空格选字，选中的字留在转换结果里继续组字，回车随时把整段转换结果上屏；数字 1–9 在 Engine 里是选本页的行，所以键盘先关闭列表再发送，按键始终输入键帽上的符号；退格和取消先关闭列表。没有组字时单独按声调键，Engine 不处理，键盘照硬件键盘的做法输入键帽下面的 ASCII 键（3、4、6、7）。符号面板里的标点先把转换结果上屏，再由键盘直接写入：「中文标点」打开（或标点锁定为中文）时写中文标点，关闭（或锁定为英文）时写 ASCII 标点，键帽随之切换；注音方案下「中文标点」开关与快捷键可用。注音与越南语都是就地组字：正在转换的文字或正在拼的词总是作为标记文本写进输入框，不受「行内预编辑」影响，拼写里没有可移动的光标，按住退格逐键删除并继续删到文档里；回车把它原样上屏（注音不再换行，越南语随后换行并执行输入框的动作），空格、数字、光标移动和切换方案先上屏再做按键本来的事。越南语没有候选，字母的 Shift 与 Caps Lock 是大小写，不切英文，标点和全角开关都按半角处理；宿主移动光标后键盘连发两次取消，第一次 Engine 只是恢复原始按键。统计页把粤拼和注音计入中文模式，越南语单独一项。

藏文是又一个默认不启用的方案（共享偏好里是 `tibetan`，「藏文 26 键」），在 App 的「输入方案」里打开后出现在键盘的方案选择里（「藏 26」），中/英键显示「藏」。它按威利转写（EWTS）输入，不读词库，是另一种语言而不是中文方案：从中文切到藏文再切回来，回到原来的中文方案。组字是当前音节的威利原文，输入框里就地标记的是 Engine 转出的藏文，没有候选；威利转写区分大小写，字母的 Shift 与 Caps Lock 是大小写（如 `T` `D` `N` `A` `I` `U` `M` `H`），不切英文，键面显示实际的大小写，也不跟随输入框的自动大写。123 打开数字九宫格，组字时左列的 `+`（叠写，如 `pad+ma`）、`-`、`/` 和右列的 `.`（消歧，如 `g.yag`）作为字符交给 Engine 收进原文；#+= 页的 `.` 也一样。左列追加的 `'`（achung，如 `'od`）与原来 123 页上的一样交给 Engine：没有组字时开头一个音节，组字中收进原文，都不先上屏组字。符号面板会先上屏组字再插入符号，不能用来叠写。`/` 上屏藏文并加垂符「།」，没有组字时单独输入「།」。空格上屏藏文并加音节点「་」，回车只上屏藏文、不加音节点，也不换行，所以组字时回车键显示「确认」；数字保持原样，先上屏再输入。退格逐键删威利原文，宿主移动光标后键盘连发两次取消，第一次 Engine 把显示退回威利原文。标点和全角开关都按半角处理，繁体输出、中文标点开关、候选释义和本地输入都不作用于藏文。统计页里藏文单独一项。

手机 26 键字母层的底行为「123、（可选地球键）、符、句号、空格、逗号、中/英、回车」，中文 26 键（全拼、26 键双拼、五笔 26 键、粤拼）的标准样式、英文、本地模式，以及日文罗马字、韩文、越南文和藏文的 26 键是同一排，逐键同位置同宽：句号占 1 份、从空格让出（空格 4 → 3，`KeyboardViewController.englishPhoneSpaceWeight`），切中英文、进出本地模式时只有键面变。轻点逗号输入逗号，长按仍输入句号。句号键和逗号的两个动作都沿用当前方案的标点路由，组字中先提交候选；句号键的按键统计记 `Period`。「按键布局」的其余三种 26 键样式照各自的表、只作用于中文 26 键；非中文键面不跟随样式选择，固定画这一排。九键侧栏、数字与符号层、14 键、手写和 iPad 独立底行保留各自规则，热力图同步按新底行显示。

键盘按宿主给出的 trait 区分手机与平板形态（`KeyboardFormFactor`），不按机型判断：只有 regular 宽度的 iPad 才画平板键盘，iPad 的浮动键盘、Slide Over 与台前调度里的窄窗口是 compact 宽度，和系统键盘一样退回手机布局，停靠与浮动切换时随 size class 变化重新布局。平板键盘更高且横屏比竖屏高，第三排字母末尾带逗号和句号（中文模式显示中文标点，仍以 ASCII 交给 Engine）。平板键盘默认还有桌面键盘那样的数字行和 Tab 键（「键盘设置 → iPad → 数字行与 Tab 键」，App Group `keyboard.tablet.fullKeys`，这一节只在 iPad 上出现）：数字行在字母上方，打开时键盘加高一排而不压扁字母，和符号层的数字走同一条路径，组字时 1–9 选候选、没有组字时直接输入；Tab 在 Q 左边，宽一格半。桌面组字时 Tab 翻到下一页候选（共享的 `navigation.tab`，默认开），iOS 候选栏没有分页，只有背后的全部候选面板，所以组字且有候选时 Tab 打开这个面板；`navigation.tab` 关闭或没有组字时，结束组字并输入制表符。符号层、九键、手写和假名布局不显示数字行。横屏时还可以把键盘分成左右两半（「键盘设置 → iPad → 分离式键盘」，App Group `keyboard.tablet.split`，默认关，Tauri 设置页「屏幕键盘 → 布局」里同一个开关也只在 iPad 上出现）：只在平板形态且横屏时生效，竖屏、浮动键盘和窄窗口照常是整块键盘，旋转或台前调度改窗口大小时在布局里重新判断（`KeyboardSplitLayout`）。分开的是 26 键字母布局（全拼、双拼含微软双拼的 `;`、五笔、英文、日文罗马字、韩文等）、它们的 #+= 符号页和数字行，数字九宫格、九键、笔画、手写、注音大千和假名九键不分，各种面板也不分。每一排在中间插入键区宽度四分之一的中缝，中缝是不接触摸的死区（不交给两侧的键）；字符键从中间分、奇数时左半多一个（qwert | yuiop、asdfg | hjkl、zxcvb | nm，。），Tab、Shift 留在左半外沿，删除、逗号句号留在右半；底部那一排在空格处分开，两半各有一个同样宽的空格键，轻点和滑动移动光标都一样。键盘高度不变。iPhone 横屏也可以分（#10224）：「键盘设置 → 布局 → 分离式键盘」只在 iPhone 上列出，App Group `keyboard.phone.landscapeSplit`，默认关，不随设置同步，「恢复默认」一并还原。打开后走与 iPad 同一条分离路径（中缝四分之一、字符键从中间分、底行两个同宽的空格、键盘高度不变），键面仍是手机的，键高仍是手机横屏的 34pt；第三排在 v 和 b 之间分（iPad 那一排末尾的 ，。手机上没有，另插一段只给手机键面用的中缝）。键盘视图太窄时不分：分开后第一排字母键不到 36pt（`KeyboardSplitLayout.phoneMinimumLetterKeyWidth`，按 `(0.75 × 键区宽 − 8 × 键距) / 10` 算）就保持整块键盘。键区宽是键盘视图的宽度，不是屏幕宽度：全面屏 iPhone 横屏时系统在键盘两侧留出地球键和听写键的栏，XR 真机上键盘视图约 662pt，分开后字母键 44.4pt；默认键距下所有 iPhone 横屏都分；iPad 的浮动键盘和窄窗口虽是手机形态也不分。分离时单手模式让位。用例在 `KeyboardFormFactorTests` 的 iPhone 一节。iPad 没有 Taptic Engine，键盘的功能菜单、App 的「键盘」设置页和皮肤编辑器在非 iPhone 上不显示按键振动与振动强度；存储值不被改写，设置同步仍把它原样带给用户的 iPhone。

振动强度有四档：「跟随系统」「轻」「中」「强」，默认「中」，存了认不得的值按「中」。三档分别是 `.light` 力度 0.5、`.medium` 力度 0.8、`.heavy` 力度 1.0；原先中、强两档力度都是 1.0、只差样式，单次轻敲几乎分不出来。iOS 没有接口读取系统设置里的键盘触感，「跟随系统」的意思是用系统默认的冲击反馈（`.light`、不带力度参数），不再套我们自己的力度。键盘、App 的「键盘」页与皮肤编辑器的「试一下振动」都走 `KeyboardHapticStrength` 这一份映射，Tauri 插件的 `previewKeyboardHaptics` 引用不到它，抄了同样的数值。云端只认三档，选「跟随系统」时设置同步不上传强度，账号里原来的值保持不变。

按键音和振动在手指按下键盘按键的那一刻发出，与系统键盘一样，松手时不再重复（#10768，`KeyboardViewController.keyPressFeedback`、`KeyboardKeyButton.releasing`）：键盘按键都由 `makeKey` / `makeIconKey` 造出，它们在 `.touchDown` 上反馈，并在按键上记下这次已经反馈过，松手时执行的动作（包括角标、九键滑动数字、假名滑动和 18 键横滑的上屏）里的 `playInputClick` 就不再出声。候选、面板、工具栏这些不在按下时反馈的按钮，以及 `sendActions`、读屏激活，仍在动作里出声；在滚得动的容器里的键（九键左列的自定义符号表、九键面板的拼音栏）按下可能是在开始滚动，也仍在松手时反馈。长按生效（弹出九键或 14 键的长按菜单、长按空格开语音、长按 123 开符号面板）和按住退格连删的每一下照旧各有一下反馈。见 `.agents/notes/implemented/bug-fix/2026-11-03-ios-key-feedback-on-press.md`。

键盘高度、键距和行距以共享文档的 `touch_*` 字段为准，App Group 只是镜像；文档里的 `touch_voice_shortcut` 是 Android 的工具栏语音按钮，iOS 工具栏不放语音按钮，不读也不写它。键盘每次出现、App 的「键盘」页每次回到前台都按文档对齐 App Group（`KeyboardLayoutPreference.mirrorGeometry`），设置页每次只写用户刚动的那一项。原先设置页只在出现时读一次、保存时四项一起写：在键盘里调过高度后回到停在后台的设置页，动一下别的控件，旧高度就随之写回文档，键盘下次出现又变回设置页的值。键盘自己调的值在组字中也写进文档（会话把偏好推迟到空闲时应用，这不算失败）；文档没写成时记 `touch_geometry_not_persisted` 日志，并按文档把 App Group 和键盘对齐，用户当场看到实际留下的值。例外是高度超过 +48 的部分：iOS 可调到 +80（手机键帽降到 44pt 后，让最高仍是改前的 277pt），共享字段只收 -12...48，App Group 存完整值、文档写 48；镜像时 App Group 的值截到 48 后与文档相同就保留，否则跟文档（`KeyboardLayoutPreference.reconciledHeightAdjustment`）。

App 有设置、社区、统计、我的四个标签页，没有单独的「全部设置」。与 AI 对话、同时试用键盘的页面（`KeyboardTryoutView`，经水杉后端交给 EveryAPI；请求不带 `model`，用哪个模型由后端决定，页面上没有模型选择）是设置里的二级页「AI 对话」：设置状态卡上的「试用键盘」经 `AppNavigation.openChat` 打开它并把焦点放进输入框，「AI 润色与回复」页也能推入它，那里进来不弹键盘。引导流程和皮肤试用里仍各自嵌着同一个页面，那时还没有标签栏或者试用要在原地撤销。「社区」标签页（`CommunityHomeView`）在大标题「社区」下固定「皮肤 / 词库」两个分段（`communityTab-0`、`communityTab-1`），分别就地嵌入完整的皮肤社区（`SkinCommunityView`）和词库社区（`CommunityResourcesView`）列表的嵌入模式，搜索、分类、详情、获取或添加、评分、举报和发布都在那里，右上角的发布按钮跟着当前分段走；所选分段存在 `AppNavigation.communitySegment`，推入详情页再返回或切换标签页都保留。功能页里仍列出各自的社区作品（见 `.agents/notes/implemented/feature/2026-10-11-ios-community-in-feature-pages.md`）：「皮肤」页与 Android 的 `SkinsPage` 一样在标题下固定「内置 / 我的 / 社区」三个分类，「社区」分类就地嵌入同一个皮肤社区列表（沿用「皮肤」标题），「我的」先是 AI 设计皮肤，再是本机皮肤库里保存的设计（包括从社区获取的），点一下就换上；「词库」页的「发现词库」列出社区词库，每份带「添加」，末尾的「浏览更多词库」经 `AppNavigation.openCommunity(.dictionary)` 切到「社区」标签页的「词库」分段，社区栈先回到根页面；「键盘 → AI 润色与回复」页列出社区回复模板（只给高情商回复用），「浏览更多回复模板」仍在本页的导航栈里推入完整列表。「我的 → 我的发布与收藏」直接推入按作品类型和范围（我发布的 / 收藏的）分开的同一组列表。iOS 没有社区短语包，表达页也就没有社区内容。「设置」标签页分形态：iPad 在 regular 宽度下是侧栏加详情的分栏（`TabletSettingsView`），侧栏是状态卡、搜索和与手机相同的分组（`SettingsPage`），切换栏目时详情重建一条新的导航栈；iPhone（包括横屏时同为 regular 宽度的 Max 机型）与 iPad 的窄窗口是分组列表加单栈推入。

App 的界面分两层。浮在内容上的控制层在 iOS 26 起用系统的液态玻璃，与标签栏、导航栏同一种材质：分段切换器（`DesignSegmentedControl`）是玻璃胶囊轨道加滑动的滑块，搜索框用 `designSearchFieldBackground()`，标题下固定的分段和页面底部的操作栏分别经 `designPinnedSegments` 与 `designActionBar` 放进 `safeAreaBar`，滚到下面的内容按滚动边缘效果渐隐，不垫实色底；AI 对话页的输入栏是玻璃胶囊输入框加 `glassProminent` 圆按钮，「生成皮肤」等底栏按钮用 `glassProminent` 或 `glass`。内容层不用玻璃：页面底色一律是季节页面色（`designCanvasBackground()`），卡片和表单行用卡片色（`MetasequoiaTheme.surface`，`Form` 加 `designPage()` 或 `scrollContentBackground(.hidden)` 与 `designRow()`），不要写死 `systemGroupedBackground`、`systemBackground` 这类系统底色，深色模式下它们是纯黑，和季节棕色底放在一起很突兀。更早的系统沿用设计稿的平面样式。

「皮肤」页下面「明暗与候选颜色」里的明暗设置对应共享的 `screen_keyboard_theme`，以及手写、表情、语音面板各自的 `handwriting_theme`、`emoji_theme`、`voice_theme`，与电脑版同步。键盘皮肤的颜色都是动态色，所以键盘只需按这些设置覆盖 `overrideUserInterfaceStyle`，就能不管宿主 App 是浅色还是深色，都画出皮肤的浅色或深色形态。选“跟随系统”时先看共享的 `theme`，它也是 `system` 时不覆盖，保持原来跟随宿主外观的行为。面板与 Android 有一处按 iOS 调整：面板留在“跟随”且全局主题是 `system` 时跟随键盘而不是宿主，因为面板画在键盘里面，否则会在深色键盘里出现一块浅色面板，所以 App 里把它写作“跟随键盘”。iPad 上这一页把三个面板和键盘并列显示；iPhone 把面板收进“面板明暗”折叠项，多数人只会设置键盘本身。键盘下次出现时应用，不重建 Engine 会话。同一节顶部还有电脑版外观页的「颜色模式」（共享的 `theme`，各处选“跟随”时的默认值）和「设置界面」（`settings_theme`）。iOS 上的设置界面就是这个 App，所以它决定 App 窗口的浅色或深色：选“跟随颜色模式”时看颜色模式，颜色模式是“跟随系统”时不覆盖，跟随设备外观。改动立即生效，从别的设备同步过来的值在 App 回到前台时应用。

皮肤列表里「跟随系统」之后是「原生」（`global_theme` 为 `native`，只有 iOS 提供，见 `.agents/notes/implemented/feature/2026-10-09-ios-native-keyboard-skin.md`）：照 iOS 自带键盘画，不跟应用主题的季节，「跟随系统」仍是季节配色。它不画键盘背景，露出 `KeyboardInputView` 的系统键盘底板，iOS 26 起就是系统的 Liquid Glass，更早的系统是系统模糊材质；iOS 26 起按键与系统键盘一样字母键和功能键同色、没有底边阴影、iPhone 圆角 6pt，更早的系统画经典 UIKit 按键。回车键和选中候选用系统蓝（`systemBlue` 的增强对比度值）。「原生」暂不上传到账号，云端保留原来的主题，免得还没升级的设备拒收整份设置；从它开始自定义时，自定义主题画在「跟随系统」上。

iOS 26 会默认在滚动视图边缘叠加渐隐和模糊。键盘内的候选、拼写、方案、皮肤、工具、表情、手写、AI、语音和回复面板统一通过共享 UIKit/SwiftUI 适配关闭该效果，避免短面板首尾内容被遮盖；iOS 25 及更早版本保持原行为。

繁体输出只在显示与上屏边界转换：候选显示、Engine 提交和手写结果经过 `SharedUI/preferences/ChineseTextConversion.swift`，Engine 的候选原文、候选身份和组合文本保持简体。转换调共享导出 `msime_client_simplified_to_traditional`，即 `crates/client-base/src/chinese_conversion.rs` 的 OpenCC s2t 词级转换，与 Windows、macOS、Linux、Android、HarmonyOS 逐字一致——「头发」出「頭髮」、「发展」出「發展」，`CFStringTransform` 这类逐字转换分不开这两个「发」。日语方案和 R 本地模式保留原文；C ABI 拒绝的输入（内嵌 NUL）保留原文，不丢字。回归测试是 `tests/dictionary/ChineseTextConversionTests.swift`。

键盘顶部是工具栏：左端的品牌键打开功能菜单，然后是表情、常用语、剪贴板、皮肤、输入方式，再是「键盘工具栏」设置里打开的其它按钮（AI 润色、简繁、全角、标点），最右是收起键盘。常用语和输入方式总在，其余按 `touch_toolbar` 的开关显示，默认是表情和皮肤。共享 `touch_toolbar` 的 `layout`（其他平台的「键盘设置」按钮）iOS 照样原样写回，但不画这个按钮，也不给它开关。表情、常用语、剪贴板、皮肤、输入方式和功能菜单都在键区原位打开（`installPanel`），键区隐藏在面板下面，再点一次同一个按钮或品牌键就关上；面板不是模态的，VoiceOver 焦点移到面板上。品牌键单击开功能菜单，长按（与其他工具栏按钮相同）打开 App 的「键盘工具栏」设置页，双击弹出内存读数气泡（`KeyboardMemoryBubble`）：一行写「占用 · 余量 · 峰值」，都取 `DiagnosticLog.MemorySample`，3 秒后或点气泡外任何地方消失；收到内存警告、收起展开的候选时也会自动弹一份只读的，4 秒后自己消失、不接触摸，读数是刚收到警告、还没开始清理时取的那一个，与日志里同时写下的 `memory_warning` 行相同。键盘里没有 Xcode 的内存仪表，未签名的测试包又拿不到 App Group、诊断日志到不了 App 那一侧，这个气泡是设备上直接读扩展内存的入口。单击不做延时、功能菜单照旧立刻出现，所以双击时菜单会先闪一下（第一下已经把它打开，第二下收掉换成气泡）；读数气泡是隐藏的调试入口，这点闪烁换来的是菜单原来的手感。功能菜单是一份按 Android 顺序排的扁平工具列表（`KeyboardTool`），由 `KeyboardMorePickerView` 画成分页网格：iPhone 每页 4×2，iPad 每页 6 列，左右滑动翻页，下面的圆点显示页码。顺序是全角、中文标点、模糊音、双拼键位提示、繁体、手写、词库、键盘调整、设置、按键音、振动（仅 iPhone）、单手模式（轻点在关闭和靠右之间切换，长按换边；iPad 全宽键盘上见下文）、隐私模式、反馈、关于，然后是 AI 润色、高情商回复、本地输入、语音结果、振动强度（仅 iPhone）、表情、剪贴板历史，最后是清除候选缓存。开关类工具（全角、中文标点、模糊音、双拼键位提示、繁体、按键音、振动、单手模式、隐私模式）点了菜单留在原页，打开状态带强调色和角标；其余工具先收起菜单再执行。开关里只有「双拼键位提示」写共享文档的 `touch_shuangpin_key_hints`（与 App「键盘 → 布局」里的同一行是同一个开关，写完当场重画键面），其余只影响当前键盘或本机；它只在中文模式的双拼 26 键上可用（含粤语双拼），九键、14/18 键、五笔和英文模式里置灰。本地输入点开后在菜单里换成九个本地模式加一个「返回工具」，模式是一份列表而不是一组开关。「键盘调整」盖满整个键盘视图、铺约 45% 的黑色遮罩（`KeyboardAdjustOverlay`），四角按键盘外框画皮肤强调色的直角括号，下面的键盘照常画成实时预览但不接受触摸。上沿正中的把手改高度：键区贴着窗口底部跟着手指升降，窗口在打开时先往上撑出 24 pt 余量，键区顶到余量才再撑一截（`growAdjustWindowIfNeeded`），直到 +80 pt 的上限，全程最多重排两三次；下沿正中的把手改底部抬高，往上拖时先拿高度换抬高、上沿不动，高度到下限（−12）后整块继续上移，抬高到 160 才停，往下拖时抬高减、高度加同样多；左右两沿的把手改宽度，另一侧边不动；中间是「重置」（四项回缺省，不保存）、「移动」（按住拖动整块键盘，改抬高和水平位置，大小不变）和「确认」。没有取消：收起键盘、换输入框、切到别的应用都按确认保存。iPhone 横屏和 iPad 上的手机形态（浮动键盘、窄窗口）只留上沿柄；单手模式和分离式键盘时没有左右柄，「移动」只改抬高（`KeyboardAdjustCapabilities`）。换算与拖动约束在 `KeyboardAdjustLayout`。高度仍是共享的 `touch_keyboard_height_adjustment`；底部抬高（0–160 pt）、宽度（60–100%，拖动时不窄于 240 pt）和水平位置（剩余空间里的千分比，500 居中）只存本机 App Group 的 `keyboard.bottomLift`、`keyboard.widthPercent`、`keyboard.positionX`，不随设置同步。收窄和抬高靠键盘外框 `keyboardFrameGuide`：根视图、回复面板、符号面板和 AI 润色、语音结果面板都钉在它上面，空出来的地方露出皮肤背景，点在那里不落到键上。这是键盘里唯一调高度的地方，键距和行距只在 App 的「键盘」设置页里调。

手写方案在真机构建中使用锁定的 ML Kit Digital Ink 8.0.0。模型下载会为键盘扩展创建的后台 URLSession 注入 App Group 共享容器；没有完全访问或共享容器不可用时明确失败，不把模型写入扩展私有临时目录。Apple Silicon 模拟器继续编译不依赖 ML Kit 的同界面 fallback，因为该 SDK 的 arm64 slice 是 device 平台而不是 simulator 平台。fallback 不冒充识别成功，也不沉默：它在自己的状态行上写明「此版本不含手写识别，请使用真机版本」——只画笔画什么都不说，和键盘坏了无从区分。真机构建通过 CocoaPods workspace 链接 SDK。

通过 Google 登录使用锁定的 GoogleSignIn 10.0.0，经同一个 CocoaPods workspace 只链接进主 App（`Podfile` 里键盘扩展是独立的顶层 target，不嵌套在 App 下，所以不继承它）。流程与 Android 相同：经 Rust 的 `google_challenge` 拿 nonce，用 SDK 取得带这个 nonce 的 ID token，再交给 Rust 的 `google_token_login` 换成后端会话；拿到 token 后立即 `signOut()`，不在钥匙串里保留 Google 会话。`project.yml` 的 Info.plist 写着 iOS 类型 OAuth client 的 `GIDClientID`、倒序的回调 URL scheme，以及与 Android 共用的 web client `GIDServerClientID`，后者决定 ID token 的 audience。iOS client 建在 Google Cloud 里，仓库之外；bundle ID 变了要另建一个。不装 pod 的模拟器构建没有 GoogleSignIn，登录面板不显示 Google 按钮。设计取舍见 [iOS 通过 Google 登录](../../.agents/notes/implemented/feature/2026-10-08-ios-google-sign-in.md)。

设置根页的「插件」（`App/Sources/plugins/`）照共享设置页的插件页画成原生页面，分「我的插件 / 社区插件」两段：只列在 iOS 上起作用的短语表、指令表、符号集、单词本、`keys` 模式的音效包和辅助码表，能导入 `.zip`（先复制进 App 的临时目录，再交给 `msime_client_plugins` 的 `import`）、新建和编辑四种文本类插件（`authoring_load` / `authoring_save`，检查规则移植在 `PluginEditorModel.swift`），社区插件经 `msime_client_community` 的 `plugin_*` 操作，带 App Group 的共享状态目录作 `state_root`。包装在 `<共享状态目录>/plugins`，键盘、背单词和设置 App 读同一份。键盘的「更多 → 本地输入」在 `local_modes.command` 打开时多一个「指令」，把 `/` 当标点交给会话进 / 模式；符号面板和表情面板的颜文字页经 `msime_client_emoji_catalog_request` 的 `list_plugin_symbol_groups` 列出符号集插件。决定和取舍见[决策笔记](../../.agents/notes/implemented/feature/2026-10-26-ios-plugins-page.md)。

## 按键延迟

一次按键的成本由 `KeystrokeLatencyTests` 逐键计时，共享层那一侧由 `cargo run -p msime-host-api --example keystroke_latency <verified-resources>` 单独测。两者都报分布而不是均值：掉帧来自尾部，而均值会把它藏在同一个词里那些便宜的键后面。

真机实测（iPhone 17，Release，释义按出厂默认开着）：

|                                 | 2026-09-21 之前          | 现在                   |
| ------------------------------- | ------------------------ | ---------------------- |
| 普通词字母键 p50 / p95 / max    | 6.78 / 16.21 / 26.89 ms  | 2.91 / 5.48 / 6.59 ms  |
| 高频音节（`yi`）p50 / p95 / max | 21.46 / 30.73 / 51.97 ms | 5.23 / 5.52 / 10.76 ms |
| 空格 p50                        | 2.38 ms                  | 1.50 ms                |
| 一次 ABI 往返连同解析 p50       | 0.67 ms                  | 0.62 ms                |

共享运行时不在这条预算里：走真实 ABI 的探针是 p50 0.47ms、p95 1.06ms，并且按组合长度看是平的。

三条改动依次是：把 `local_mode` 与 `nine_key_spellings` 放进快照（此前每键三十次 C ABI 往返，其中二十六次在遍历字母键的循环里）、按输入签名门控 `updateKeyboardLayout`、以及把释义请求去抖 120ms（此前每键遍历全部候选，`yi` 有几百个）。

**测这条路径时先确认释义开关是开的。** 这套测试里别的用例会把它关掉，而设置写在 App Group 里、跨测试运行持续存在；关着测出来的 `yi` 只有 3.3ms，和普通词没区别，问题完全隐形——上面那 21.46ms 就是这么漏掉过一轮的。两个延迟用例现在都显式恢复出厂默认。

## 开发构建

准备交叉编译目标：

```sh
rustup target add aarch64-apple-ios aarch64-apple-ios-sim
```

Engine 是工作区内的纯 Rust crate `crates/engine`（`msime-engine`），随 `msime-host-api` 一起编进静态库，不需要取回源码、Boost 或任何依赖前缀；SQLite 由 `rusqlite` 的 `bundled` 特性编进同一个库。

词库必须来自仓库固定的 `resources/desktop-dictionary.lock.json`。安装器下载并校验发布文件，暂存脚本再次检查名称、长度与 SHA-256，只把锁文件列出的文件（含日文词库与英文词库各自的许可文本）复制到 `target/ios/EngineResources`：

```sh
resource_dir="$(cargo run --quiet -p msime-client-core --example install_resources -- target/resources)"
platforms/ios/stage-resources.sh "$resource_dir"
```

第二个可选参数是非英语离线释义目录（默认 `target/offline-glosses`，由 `scripts/build_offline_glosses.py` 生成，见 [docs/third-party.md](../../docs/third-party.md#非英语离线释义resourcesoffline-glosseslockjson)）。其中的 `zh-<语言>.db` 与 NOTICE 暂存到 `target/ios/offline-glosses`，键盘扩展把它作为 EngineResources 的同级目录打包；候选释义语言选了已安装的语言时，该行不需要完全访问或网络即可显示。目录总会创建，没有词典时为空，只有英语走离线释义。

第三个可选参数是粤语、注音与笔画的语言词库目录（默认 `target/language-dictionaries`）。开发构建默认完整暂存数据库和许可证；设置 `MSIME_IOS_OMIT_ON_DEMAND=1` 的 full/拼音构建省略日文词典、五笔码表和这三份附加词库，发布工作流使用此模式。日文和五笔独立版本继续随包提供各自主资源。瘦包的「输入 → 添加语言」仍列出可添加语言，用户添加或点下载后由主应用安装，显示大小、进度、取消与重试；计费或受限网络需要确认。下载复用 Android 的共享资源锁、校验和原子发布，保存到 App Group 的 `MSIME/resource-packs`，不进入备份；键盘下次取得焦点时刷新方案，只使用已发布资源。语音动态运行库继续内嵌。真机 Release `.app` 解压体积会随词库按需策略下降，非 IPA 下载大小。

只构建 Rust 宿主库时运行：

```sh
platforms/ios/build-native.sh simulator
```

`device` 目标产出 `target/ios/device/libmsime_host_api.a`，`simulator` 目标产出 arm64 的 `target/ios/simulator/libmsime_host_api.a`。

一条命令完成资源暂存、键盘扩展 native 构建，并构建 iOS 的产品宿主 `MSIMEApp`（同时嵌入键盘扩展）：

```sh
platforms/ios/build-app.sh "$resource_dir" simulator
```

### 中英混合滑行

在「首页 → 键盘 → 手势」打开「滑行输入」和「中英混合滑行」。混合滑行默认关闭，只保存在本机。启用后可在中文全拼 26 键上交替滑入中文和英文，无需切换语言；连续滑行会保留整段组字，点击候选、空格或回车确认当前高亮项后才输入正文。确认候选的这次回车不追加换行，组字结束后恢复输入框原来的回车动作。输入标点前先选词。

`women` 可能同时对应「我们」和英文 `women`，可在候选栏改选。长英文候选会为其它备选留出空间，完整词形可展开查看。英文候选保留有用的中文释义，隐藏重复的英文译文及解码拼写。混合滑行候选不参与个人词库学习；普通中文滑行和键入不受影响。

设计与兼容边界见[中英文滑行](../../.agents/notes/implemented/feature/2026-11-03-bilingual-glide.md)。

## 真机签名构建

产品宿主 `MSIMEApp` 的装机走 XcodeGen 工程加 CocoaPods workspace。`build-app.sh … device` 固定 `CODE_SIGNING_ALLOWED=NO`，只验证编译与打包，产物装不上真机；要装机就直接调 `xcodebuild` 并允许签名：

```sh
resource_dir="$(cargo run --quiet -p msime-client-core --example install_resources -- target/resources)"
python3 scripts/fetch_language_dictionaries.py
platforms/ios/stage-resources.sh "$resource_dir"
platforms/ios/build-native.sh device
python3 scripts/fetch_voice_runtime.py --platform ios
cd platforms/ios && xcodegen generate -s project.yml -p . && pod install --deployment && cd -
xcodebuild -workspace platforms/ios/MSIMEClient.xcworkspace -scheme MSIMEApp \
  -sdk iphoneos -configuration Release -destination 'generic/platform=iOS' \
  -derivedDataPath target/ios/derived-device -allowProvisioningUpdates \
  ARCHS=arm64 ONLY_ACTIVE_ARCH=YES DEVELOPMENT_TEAM=LXCL4Z68GU build
xcrun devicectl device install app --device <udid> \
  target/ios/derived-device/Build/Products/Release-iphoneos/MSIMEApp.app
```

`fetch_voice_runtime.py` 按 `resources/voice-runtime.lock.json` 下载并校验 sherpa-onnx 运行库到 `target/voice-runtime/ios`，`MSIMEApp` 内嵌它做本地语音识别；缺了它 `xcodebuild` 会报 `There is no XCFramework found at '…/SherpaOnnxC.xcframework'`。`-allowProvisioningUpdates` 是必须的：键盘扩展的描述文件要由 Xcode 联网刷新，新设备也在这一步注册进去。App 与 `MSIMEKeyboardExtension` 都以 team `LXCL4Z68GU` 的 Apple Development 证书签名，扩展侧携带按构建模式暂存的已校验词库。

首次签名构建前需要在 Xcode 的 Settings → Accounts 里登录该团队的 Apple ID：App 的开发描述文件（含 `group.app.msime.ios` App Group，且已包含目标设备）本机已有，但键盘扩展的 `app.msime.ios.keyboard` 需要由 Xcode 联网创建。没有登录账号时构建会报 `No Accounts: Add a new account in Accounts settings`，并退回到不含 App Groups 能力的通配描述文件。本机的 Xcode 登录该团队之后，`app.msime.ios` 与 `app.msime.ios.keyboard` 的开发描述文件都在本地且包含目标设备。这条路径在 iPhone 17 上走通：`BUILD SUCCEEDED`，`PlugIns/MSIMEKeyboardExtension.appex` 内嵌全部十个已校验运行资源，App 由该团队的 Apple Development 证书签名，`devicectl device install app` 成功，设备上 `devicectl device info apps` 能查到「水杉输入法 / app.msime.ios / 1.0.0」。装完在系统 设置 → 通用 → 键盘 → 键盘 里添加一次「水杉输入法」，扩展即可在任意编辑器里使用。

`devicectl device process launch` 需要设备处于解锁状态，锁屏时会被 `SBMainWorkspace` 以 `Locked` 拒绝（`FBSOpenApplicationErrorDomain error 7`）。

## 产品版本

版本表 `shared/contracts/editions.json` 里每个版本的 iOS 段（`platforms.ios`）目前都是 `null`：iOS 只发 full，工程里只有 full 这一对 App 和键盘扩展。代码已经按版本参数化，full 的 Info.plist、entitlements、bundle id 和 App Group 与引入版本之前相同。

已经就位的部分：

- 版本身份：`MSIMEAppEdition`（`shared/backend/account/BackendAccountClient.swift`）读 App 和键盘扩展各自 Info.plist 里的 `MSIMEEdition`（版本 id）、`MSIMEInputSchemes`（方案）、`MSIMEDefaultScheme`（默认方案）和 `MSIMEWubiMixedPinyinDefault`（五笔混拼的默认值），键名与 macOS 的 `EditionIdentity.h` 相同。没有 `MSIMEEdition` 就是 full。键盘扩展进程读的是扩展自己的 bundle，所以两份 Info.plist 都要写。
- App Group：标识只写在 `MSIMEAppEdition.appGroupIdentifier` 一处，full 是 `group.app.msime.ios`，其他版本是 `group.app.msime.ios.<版本 id>`。共享容器里的一切（偏好镜像、状态根 `MSIME/`、个人词库与云词库队列、使用统计、剪贴板、语音交接、账号的刷新锁和匿名会话）以及账号会话所在的钥匙串访问组都跟着它走，两个版本装在同一台设备上互不读写。`tests/settings/ProjectConfigurationTests.py` 检查 App、键盘扩展、`SharedUI` 和 `shared/backend` 的 Swift 源码里没有别处再写死这个标识。
- URL scheme：键盘拉起 App（「应用设置」和语音录音）用的自定义 scheme 只写在 `MSIMEAppEdition.urlScheme` 一处，full 是 `msime`，其他版本是 `msime-<版本 id>`；`KeyboardAppLauncher` 和 App 的 `onOpenURL` 都读它。多个 App 注册同一个 scheme 时系统任选一个打开，共用 `msime` 会让五笔版的语音交接落到 full 的 App Group 里。`tests/settings/ProjectConfigurationTests.py` 检查别处没有再写死 `msime://`。
- 方案：方案页和首次引导只列本版本的入口，写共享文档的 `schemeMapping` 也丢掉本版本没有的入口；启用列表、选中方案和偏好里认不出的方案都回退到本版本的默认方案（`ChineseInputScheme.editionFallback`，full 是全拼 26 键）；手写不属于任何方案，写出的是汉字，所以只在提供中文方案的版本里有（full、拼音版、五笔版），日文、越南文和藏文版没有，背后跑本版本的默认方案；只有一个方案的版本没存过启用列表时，默认要用户自己打开的入口（越南语、藏文）也启用，与 client-core 的 `TouchKeyboardSchemePreferences::for_edition` 一致。五笔混拼开关没被用户动过时取版本的默认值（五笔版是开）：`Preferences::for_edition` 在准备宿主（`msime_client_prepare_host`）时把它写进状态目录的第一份共享文档，设置页和引擎都从这份文档读它，App Group 里不再存这个开关。非 full 版本准备宿主（`msime_client_prepare_host`）和词库快照会话时把版本 id 交给 host-api，由它按版本收窄方案、按本版本的资源锁校验词库。
- 设置同步：原生「设置同步」和自动云同步的上传与应用都在 Rust 里按 `preferences_directory` 所属的版本过滤，用的就是 client-core 的 `filter_uploaded_account_settings`、`filter_downloaded_account_settings`：只有一个方案的版本既不上传也不应用 `input.schema` 和随它的九键开关；多方案版本把本版本没有的方案当作缺失；不提供双拼、五笔的版本不上传对应的方案细项。

要发一个版本（以五笔版为例）还差这些，全部在仓库之外或需要签名身份，本分支没有做：

1. 版本表：给 wubi、pinyin 填 `platforms.ios` 段，至少包括 App 与键盘扩展的 bundle id（例如 `app.msime.ios.wubi`、`app.msime.ios.wubi.keyboard`）和 App Group；同时扩展 `editions.schema.json`、冻结基线 `editions.frozen.json` 和 `scripts/test-editions.py` 的跨版本唯一性检查，并断言 App Group 等于 `MSIMEAppEdition` 推出的 `group.app.msime.ios.<id>`。
2. 工程：`project.yml` 为每个版本加一对 target（App 和键盘扩展），各自设 `PRODUCT_BUNDLE_IDENTIFIER`、`CFBundleDisplayName`（水杉五笔、水杉拼音；图标与 full 相同）、上面四个 Info.plist 键、App 的 `CFBundleURLTypes`（scheme 写 `MSIMEAppEdition.urlScheme` 推出的 `msime-<id>`，`CFBundleURLName` 写本版本 App 的 bundle id），以及各自的 entitlements 文件，`com.apple.security.application-groups` 写本版本的 App Group。`ProjectConfigurationTests.py` 和 `scripts/test-ios-project-config.py` 里按 full 写死的断言要随之参数化。
3. 资源：`stage-resources.sh` 目前固定用 full 的 `resources/desktop-dictionary.lock.json`，要改成按版本的 `resources/editions/<id>.lock.json` 暂存；五笔版不带日文词典，五笔版和拼音版都不带粤拼、注音、笔画词库。
4. 签名与发布：在 Apple Developer 后台为每个版本注册 App ID 和 App Group，生成 App 与键盘扩展的描述文件，并在 App Store Connect 各建一条 App 记录。`release-ios.yml` 的模拟器包由 `build-app.sh` 以 `CODE_SIGNING_ALLOWED=NO` 构建，不签名；它的 TestFlight 那段的 `check_profile` 只认 `app.msime.ios`、`app.msime.ios.keyboard` 和 `group.app.msime.ios`，`upload-testflight.sh` 也只接受一对描述文件，都要按版本参数化。多个版本能否在一台设备上共存，只能在真机签名构建里验证。功能相近的多个 App 同时上架，有被 App Store 按 4.3（重复 App）拒审的风险。
5. 不随版本走的部分：账号钥匙串的服务名 `app.msime.backend.account` 不变，版本之间靠访问组隔离。

确认改动真的进了产物不要用 `strings`：键面提示是运行时从引擎的 profile 表拼出来的，二进制里没有 `ing uai` 这样的字面量；`@_silgen_name` 引用的 C ABI 名也在链接时解析掉了。用 `nm` 查符号——`MetasequoiaInputSessionBridge.shuangpinKeyHints` 下应当挂着一个 `withUnsafeBytes` 闭包，`msime_client_shuangpin_key_hints` 与 `msime_engine::shuangpin::hints::ShuangpinKeyHint` 应当出现在 Rust 侧的 mangled 符号里，而旧的 `makeShuangpinHints` 应当是 0 个。

## iPad 单手模式与侧边数字键盘

功能菜单的单手模式在 iPad 全宽键盘（平板形态）上也画（#10203）：「侧栏加按键」缩成手机大小的一块，按键约 360pt，块宽 `round((360 + 6) / 0.85) = 431`（与鸿蒙同一个公式，`KeyboardOneHandLayout.blockWidth`），贴到存下的那一侧；另一侧是一块不接触摸、也不把触摸交给任何键的空白（`oneHandSideSpacer`）。画横屏分离式键盘时单手让位，存下的值不变（`KeyboardOneHandLayout.effective(_:formFactor:split:)`）；浮动键盘和窄窗口本来就是手机形态，照手机的样子画。单手时键面用手机的（`keyFaceFormFactor`）：没有 Tab、第一排末尾的 ⌫ 和第二个 ⇧，底行是手机底行，「按键布局」的 26 键样式也作用于它；开着「数字行与 Tab 键」时 1 到 0 这一排照画，排数不变；键盘高度、内边距和按键高度仍按 iPad（`formFactor`），所以单手开关不改键盘高度。单手的值与 iPhone、iPad 浮动键盘共用 App Group 的 `keyboard.oneHanded`；升级前在浮动键盘上存下的值不带到全宽键盘上：用户切换单手模式时打上标记 `keyboard.oneHandedDockedTablet`，没有这个标记时全宽键盘第一次画单手之前把存下的值改成关闭（`KeyboardLayoutPreference.adoptOneHandedOnDockedTablet`），只做一次。

共享偏好 `touch_one_handed_side_panel` 选了 `number_pad`（App「键盘」页 iPad 一组的「大屏单手时侧边显示数字键盘」，`TouchOneHandedSidePanelPreference`；iOS 不随账号同步这一项）时，iPad 单手画九键一族（拼音九键、九键双拼、笔画）的字母层，空出来那一侧贴屏幕边放 3 × 4 拨号盘 `1 2 3 / 4 5 6 / 7 8 9 / . 0 ⌫`（`oneHandSidePad`）：宽度是「整行减块再减 6」，不到 150 不画、最宽 300（`KeyboardOneHandLayout.sidePadWidth`），iPad mini 竖屏 291；前三行与九宫格逐行同高，最后一行与底行同高。数字和 `.` 走数字层的字面上屏（组字中先把拼音原样上屏），⌫ 与九键的 ⌫ 相同；统计记普通数字键、`Period` 和 `Backspace`。123 层、英文、本地模式、26/14/18 键、注音、假名九键和手写都不画；面板盖住按键时它和按键一起遮住。键间空隙交给最近的键（`KeyGapRouting`），不挂滑行、横滑光标、长按和角标。用例在 `KeyboardTests/settings/OneHandModeTests.swift`，iPad 单手的 26 键触点几何在 `TouchPointTests.testTheOneHandedTabletKeyboardRegistersTheDockedBlock`。见 `.agents/notes/implemented/feature/2026-10-29-tablet-one-hand-side-number-pad.md`。

## 26 键「符」与「123」互换、数字键盘空格位置

「键盘 › 按键布局」26 键分段卡片里、当前样式说明下面的「26 键「符」与「123」互换」（共享偏好 `touch_twenty_six_symbol_first`，默认关）把手机 26 键底行的 符 排到 123 左边（`TouchBottomRowLayout.symbolFirst`，长空格和表情键没有 符、不变），从它借来的数字九宫格按九键一族的次序排（符 | 返回）；「数字键盘」一组（`touch_number_pad_space`）选空格在右列、在 0 右边或 0 左边，文档缺键或写 `platform_default` 时是 iOS 原来的「空格在 0 右边」。空格在右列时右列第三格的 ！ 让位给一个与底行空格同一工厂的空格键（`numberPadColumnSpaceKey`），底行空格隐藏；右侧大回车不受影响。iOS 不随账号同步这两项，与其他按键布局偏好相同。见 `.agents/notes/implemented/feature/2026-10-29-touch-symbol-first-and-number-pad-space.md`。

九键左侧符号栏可以自定义（#10223）：「键盘 › 按键布局」9 键分段卡片里、当前样式说明下面的「九键左侧符号」改字母层那张表（拼音九键、九键双拼和笔画共用，共享偏好 `touch_nine_key_sidebar_symbols`），「数字键盘」一组最后的「数字键盘左侧符号」改所有九宫格数字键盘左列那张表（`touch_nine_key_digit_sidebar_symbols`），导航行右侧是当前表的摘要。两张表共用编辑页 `NineKeySidebarEditorView`：每项前有序号 1..N（系统拖拽落下后刷新，#10396），滑动删除、按住拖动调整顺序、从常用符号里点选或手动输入一项、恢复默认；整表合规（不空、最多 30 项、每项最多 4 个码位且不含空白和控制字符、空格连起来最多 200 个 UTF-16 单元，规则在 `SharedUI/preferences/NineKeySidebarPreference.swift`，与 client-core 和 Android 相同）时才能保存，与 iOS 出厂表相同时写空数组。空表就是出厂表：字母层仍是原来的 ，。？（右侧大回车时末尾接 ！），画面逐点不变；自定义表换成 `NineKeySidebarScrollView`，一屏最多三项、等高，每项不矮于 28pt，多的上下滚动，右侧大回车不再接 ！，9 键预览的符号栏画一屏并逐格描边。数字层出厂是原来的 + - * /，自定义表换进同一个滚动栈，#+= 总在最后。自定义项先结束组字（字母层按首选上屏，数字层原样结束），再按字面上屏，不做全半角转换；表项正好是一对成对符号（`（）`、`()` 等，表照抄 Android `PairedPunctuationPolicy`）时光标停在中间。出厂项照旧走原来的标点和数字页路径，热力图仍画 ，。？。长按符号栏不做事（键盘扩展打不开宿主 App 的某一页），设置搜索收录两个标题、打开「键盘」页。iOS 不随账号同步这两项（`ios_settings.rs` 不收按键布局偏好），Android 与鸿蒙同步。见 `.agents/notes/implemented/feature/2026-10-29-nine-key-sidebar-shared.md`。

## 中/英键放在空格左边

「键盘 › 按键布局」每个分段的样式卡片里、当前样式说明下面（26 键排在「符」与「123」互换之后）的「中/英键放在空格左边」（共享偏好 `touch_language_key_side`，`right` 默认、`left`；只有恰好写着 `left` 时算左）在样式、互换和数字键盘空格位置都排完之后，把中/英左边紧挨着的那一串空格、0、逗号、句号整串右移一格，中/英排到这一串最左边，宽度不变（`TouchBottomRowLayout.languageBeforeSpace`）。没有标点贴着空格的行中/英紧挨空格，有标点的行（26 键标准样式和英文的句号、逗号句号、长空格、14/18 键、手写）标点仍紧挨空格。作用于手机底行（26 键一族、14/18 键、大千、手写）和九键外框（字母层、数字层、借来的数字九宫格、右侧大回车）；没有表的那几种排法由 `arrangeActionRow` 对按键视图套同一条规则，宽度约束照旧。iPad 全尺寸底行和 123 / #+= 层不变；隐藏了中/英键时不起作用，开关照样显示、照样写偏好。密码框和数字框照用户的选择，不退回。iOS 不随账号同步这一项，与其他按键布局偏好相同。见 `.agents/notes/implemented/feature/2026-10-29-language-key-left-of-space.md`。

## 运行 iOS Swift 测试

`KeyboardTests/`、`ServiceTests/` 与 `TransportTests/` 通过 XcodeGen 生成工程的测试宿主在模拟器上运行。准备好 `target/ios/EngineResources` 与模拟器原生库之后：

```sh
xcodegen generate -s platforms/ios/project.yml -p platforms/ios
xcodebuild test -project platforms/ios/MSIMEClient.xcodeproj -scheme MSIMEClientTests \
  -destination 'platform=iOS Simulator,name=iPhone 18 Pro Max' \
  -derivedDataPath target/ios/derived-tests \
  CODE_SIGN_IDENTITY=- CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=YES
```

必须允许签名。测试宿主带 App Group entitlement，被测键盘要靠它读共享偏好；用 `CODE_SIGNING_ALLOWED=NO` 构建会剥掉 entitlement，宿主在套件中途被杀，后面的用例全部不报告。模拟器上 `CODE_SIGN_IDENTITY=-` 即 ad-hoc 签名，不需要任何开发者证书。

当前结果为 **1642 项、11 跳过、0 失败**（`MSIMEKeyboardTests` 1378 含 11 跳过、`MSIMESharedTests` 139、`MSIMEServiceTests` 125；Xcode 27 / iOS 27.0 模拟器，未暂存可选的注音与笔画词库）。除下述释义用例外，另有 6 条依赖注音或笔画词库的用例在词库缺席时跳过；暂存对应词库后会执行。**先 `xcodegen generate`**：提交在仓库里的工程会漏掉后加的源文件（实测漏过 `KeyboardAppLauncher.swift`，整套编译不过），所以它不是权威来源，`project.yml` 才是。

跑之前建一台干净模拟器再删掉，不要用手边那台：测试宿主带 App Group，读的是共享容器里的偏好，上一次运行留下的值会改变结果。

```sh
device=$(xcrun simctl create msime-parity-check \
  com.apple.CoreSimulator.SimDeviceType.iPhone-17-Pro-Max com.apple.CoreSimulator.SimRuntime.iOS-27-0)
xcrun simctl boot "$device"
# …在上面的 xcodebuild 命令里用 -destination "platform=iOS Simulator,id=$device"…
xcrun simctl delete "$device"
```

这个数字要跟着改动更新：该套件不接入 `verify-local.sh`，没有自动基线，所以这一行是它唯一的基线，写错了就没有别的东西会发现。`CandidateTranslationTests.testCandidateLongPressOffersGlossInsertion` 的「开启释义」分支在固定词库发布里没有该候选的英文释义来源（`translation-glosses.db` 是用户编辑后的覆盖层），取不到释义时跳过而不是报成产品失败，一旦有释义就自动恢复断言。

该套件不接入 `scripts/verify-local.sh`：它需要模拟器和已暂存的词库资源，单次运行约十分钟。

## 界面测试与键盘扩展

`MSIMEClientUITests` 走 `xcodebuild test -scheme MSIMEClientUITests`，需要 `ARCHS=arm64 ONLY_ACTIVE_ARCH=YES`——原生库只有 arm64 切片，不加这两个设置时模拟器目标会按 x86_64 链接并在扩展上报未定义符号。

`KeyboardExtensionEditorUITests` 是唯一把键盘扩展当成系统键盘来用的一组用例：其余所有套件都直接在测试宿主里构造 `KeyboardViewController`，那条路覆盖不到只在运行期才存在的部分——系统是否真的加载这个扩展、扩展进程能否读到 App Group 共享容器、上屏文本是否真的到达别人的 `UITextDocumentProxy`。它要求键盘已在「设置」里启用；没启用时跳过而不是失败，并在跳过信息里带上当时键面上有什么。

`testCandidatePanelAfterHostSchemeChanges` 专门重放 #8782 的应用切换：在独立编辑器中保留未完成组字，切到产品 App 保存方案，再切回原编辑器展开、收起候选并选词上屏，双拼、全拼、九键、十四键共三轮。它复用 `MSIMEKeyboardTestHost` 的 `--system-keyboard-editor` 启动入口；该入口只提供普通 `UITextField`，不加载产品键盘控制器。`MSIMEClientUITests` scheme 同时构建这个独立应用，但运行前需要把它装入目标设备；不能把用例跳过记作验收通过。真机在上面的资源、原生库、语音运行库与 Pods 准备完成后执行：

```sh
xcodebuild -workspace platforms/ios/MSIMEClient.xcworkspace -scheme MSIMEClientUITests \
  -sdk iphoneos -configuration Release -destination 'generic/platform=iOS' \
  -derivedDataPath target/ios/derived-device -allowProvisioningUpdates \
  ARCHS=arm64 ONLY_ACTIVE_ARCH=YES build-for-testing
xcrun devicectl device install app --device <udid> \
  target/ios/derived-device/Build/Products/Release-iphoneos/MSIMEKeyboardTestHost.app
xcodebuild -workspace platforms/ios/MSIMEClient.xcworkspace -scheme MSIMEClientUITests \
  -configuration Release -destination 'platform=iOS,id=<udid>' \
  -derivedDataPath target/ios/derived-device \
  -only-testing:MSIMEClientUITests/KeyboardExtensionEditorUITests/testCandidatePanelAfterHostSchemeChanges \
  ARCHS=arm64 ONLY_ACTIVE_ARCH=YES test-without-building
```

设备须解锁，并已启用水杉系统键盘。用例在独立测试编辑器中只输入合成拼音，不使用设备上的浏览器或备忘录。

iOS 27 模拟器的系统键盘验收需要启用模拟器 ad-hoc 签名，并在系统「设置 → 通用 → 键盘 → 键盘」中添加水杉、允许完全访问。`addKeyboardInSettingsIfNeeded` 会通过设置界面完成登记与权限确认，再由 `activeSystemKeyboard` 切换到产品扩展；已加载扩展显示共享目录错误时明确失败，不能计作未启用键盘而跳过。只写 `AppleKeyboards`、调用 `pluginkit` 或使用 `App-prefs` 深链均不能替代设置界面的登记流程。模拟器的 App Group 权限由 Xcode 的 `Entitlements-Simulated.plist` 注入可执行文件，不能只看 `codesign` 打印的字典判断；`CODE_SIGNING_ALLOWED=NO` 不适用于这组系统入口验收。

`testFourteenKeyShuangpinProfilesCommitIntoTheSystemEditor` 从原生设置选择双拼 14 键，在独立编辑器内依次切换小鹤、自然码、微软、首道并点按合成组码，选择读音行的 `readingSpelling_ni` 后上屏「你好」，检查既有正文、微软分号读屏和数字页往返，结束恢复原方案和布局。iOS 27 arm64 专用模拟器该项 **1 通过、0 跳过、0 失败**（221 秒），四张方案截图已检查，未在实体设备验收。

原有整套 UI 基线为 **39 执行、2 跳过、0 失败**（917 秒），两项系统键盘用例当时跳过；新增或单项验收的结果单独记录，不据此更新整套 UI 的通过与跳过数量。

`testCandidatePanelAfterHostSchemeChanges` 于 2026-10-24 在 iOS 27 arm64 模拟器的真实系统扩展入口通过（410.216 秒，1 通过、0 失败、0 跳过）。它保留独立编辑器与未完成组字，经产品设置切换双拼、全拼、九键和十四键，三轮共 12 次；每次展开、收起、再次展开并精确追加选中的候选。24 张展开与上屏截图已查看。此结果不覆盖报告人实体 iPhone 的低概率现场，细节见[候选列表与隐藏布局笔记](../../.agents/notes/implemented/bug-fix/2026-10-19-ios-large-candidate-panel.md)。

写这组用例时踩过三类坑，都不是产品坏了，记在这里因为很容易再踩：

- **断言了不存在的导航栏标题。** 早先首页、我的、打字统计都用 `navigationTitle("")`，名字放在内容里；现在设置、社区、统计、我的四个标签页的根都有大标题，可以用 `app.navigationBars["设置"]` 这类断言。但推入的设置页标题会随设计改名（「皮肤」改成了「主题」），判断「在哪一屏」时优先用选中的标签页加上只有那一屏才有的元素。
- **入口搬了家。** `voiceSettingsLink` 现在是设置根列表「键盘 / 语音输入 / 手写输入」一组里的一行（`SettingsPage.voice`），用 `reachSettingsLink` 走到。同名标识符还留在 `KeyboardSettingsView` 上，而那个页面已经没有任何地方实例化——它是 `ce4a76844` 把入口搬到首页时留下的孤儿，朝它伸手会让「搬家」看起来像「缺失」。同理，皮肤页的内容分在「内置 / 我的 / 社区」三个分类里（`skinTab-0`、`skinTab-1`、`skinTab-2`）：`skinAppearanceLink` 在「内置」，`aiSkinDesignTile` 和 `customSkinEditorLink` 在「我的」，皮肤社区在「社区」，先点对应的分类，再在手机上用 `tapRevealed` / `reveal` 滚到网格下方去点。
- **滚动没有真的发生。** SwiftUI 的 `Form` 是惰性列表，折线以下的行不在无障碍树里，所以「先 `waitForExistence` 再滚」永远等不到也永远不滚；而 `app.swipeUp()` 从屏幕中心起手，在 键盘设置 页那是键盘预览，那块把上下拖动解释成**改行间距**——表单不动，还顺手改掉了马上要读的设置。要边滚边看，并且用坐标拖拽把起点压在预览以下、标签栏以上。

`MSIMEApp` 是 iOS 的产品宿主，装机以它为准，也是 `build-app.sh` 唯一的产物。`MSIMEApp` 不加载 WebView，在 iOS 27 模拟器上界面能正常起来，键盘扩展也随它一起装进去，要在模拟器上看界面就走这条路：

```sh
platforms/ios/build-native.sh simulator
xcodebuild -project platforms/ios/MSIMEClient.xcodeproj -scheme MSIMEApp \
  -destination 'platform=iOS Simulator,name=<设备名>' \
  -derivedDataPath target/ios/derived-sim ARCHS=arm64 ONLY_ACTIVE_ARCH=YES \
  CODE_SIGN_IDENTITY=- CODE_SIGNING_ALLOWED=YES build
xcrun simctl install booted target/ios/derived-sim/Build/Products/Debug-iphonesimulator/MSIMEApp.app
xcrun simctl launch booted app.msime.ios
```

需要 `target/ios/EngineResources` 已按上面的暂存步骤就位，否则运行时找不到词库。

### 九键双拼（#6572）

在「输入设置 → 九键双拼方案与自定义」选择米旮旯 3、米旮旯 2、辜氏 2 低重码或自定义表，点「保存并使用」会启用并选中九键双拼。自定义表可逐项编辑，也可导入导出与 Android 互用的 JSON；有错误时显示位置并禁止保存。1 和 0 按当前方案组码，右列保留分词，底行的「符」打开符号面板。

原生键面与表校验回归为 `MSIMEKeyboardTests/NineKeyShuangpinTests` 和 `NineKeyKeyboardTests/testNineKeyShuangpinKeyFacesAndNumericLayer`；系统扩展向编辑器提交文字的用例为 `MSIMEClientUITests/KeyboardExtensionEditorUITests/testNineKeyShuangpinTypesIntoTheHostEditor`。后者需在专用模拟器中启用水杉系统键盘，跳过不等于验收通过。

## 字母键上下滑

26 键的每个字母键上滑、下滑各是一个动作，两条配置互不影响。模型和存储在 SharedUI 的 `LetterSwipePreference`（`SharedUI/preferences/KeyboardLayoutPreference.swift`），键成本机 App Group 的 JSON `keyboard.gesture.letterSwipeBindings`，不随设置同步，与「滑动输入符号」一致。没单独配置过的方向按 `KeyboardLayoutPreference.swipeSymbolsDirection` 回落成该键的角标，另一边不接，所以升级后不动设置的人看到的仍是原来的行为；显式选「无」会存成一条 `none`，压住这个回落。

动作有：无、角标符号、粘贴、复制选中文字、剪切选中文字、撤销、重做、全选、自定义文本、剪贴板历史、切换中英文、光标左移、光标右移、切换到 123 键盘、切换到 #+= 键盘、打开符号面板（符）、常用语、切换编码显示（内嵌 / 编码栏）、上一个输入方式。判定在 `KeyboardKeyButton`：14pt 阈值（`LetterSwipePolicy`，与角标同一个门槛），先过阈值的方向锁住这次触摸，预览气泡显示该方向的符号或动作短名（如「复制」，完整名字在按键宽的气泡里显示不下），松手才执行；长按仍是角标。总开关「滑动输入符号」关掉后两个方向都不接。

切键盘的四个动作与对应的键走同一条路径：123 直接置数字九宫格层（`showKeyboardLayer(numberPad: true)`），#+= 直接置符号页（大千注音是共享符号行），符 打开分类符号面板，常用语打开常用语面板；都不按当前层取反。

「切换编码显示」与设置 → 候选 的「编码显示」、工具栏按钮、功能菜单的「编码栏」图块是同一个值（`PreeditDisplayPreference`，App Group 键 `candidate.preeditDisplay`），滑一下就在内嵌和编码栏之间切；正在组字时只写偏好，读音行等这次组字结束再排（`synchronizePreeditDisplayPreference`），布局和绘制不会一新一旧。「上一个输入方式」切回最近一次用过的另一个方案：键盘每次切换成功都把被换掉的方案写进 App Group（`InputSchemePreference.previousScheme`），所以连滑两次就是在两个方案之间来回切，键盘扩展重启后仍然有效；记下的方案已经被用户关掉时保持当前方案并提示，不静默换到别的方案。英文模式下先回中文再切方案。

「全选」在 iOS 上没有公开接口，按四档依次尝试（`selectAllDocumentText`）：代理对象真实现了 `UITextInput` 时直接写 `selectedTextRange`；否则把 `selectAll:` 转给宿主；再不行对 500 字以内、且光标已在末尾的输入框做**组字重绘**（删掉正文，用 `setMarkedText` 写回并全选组字区，宿主会画成选中态，代价是撤销记录断在这里）；都失败时只把全文记进缓存，紧接着的复制、剪切用这份全文，用前先比对输入框里的文字还是不是同一份。落点决策在 `SelectAllPolicy`。

字母键底部还能标出下滑动作的短名：「显示下滑动作提示」（`KeyboardLayoutPreference.letterSwipeHint`，只存本机 App Group，默认开）打开时，26 键字母键底部写这个键下滑会做什么，例如「复制」「123」「左移」。只有「滑动输入符号」开着、而且这个键的下滑真的做了别的动作时才画：「无」不画，角标也不画（符号已经画在右上角）。这一行和「双拼键位提示」共用底部同一个位置，双拼提示画出来时以它为准、下滑短名让位；手机横屏的键只有 34pt，仍只让下边距。开关在「键盘 → 手势」里，与「显示字母键角标」并排。

限制：粘贴、复制、剪切要键盘有完全访问（读或写 `UIPasteboard`），没有时提示去打开；复制、剪切要先在输入框里选中文字，剪切在组字中不做；撤销、重做交给宿主的 `undoManager`；全选把宿主的 `selectAll:` 转过去，但 iOS 的自定义键盘指南写明选择文字由宿主 App 控制，键盘没有设置选区的公开接口，多数输入框不会响应，此时提示在输入框里长按选择，不静默失败；粘贴由键盘读剪贴板并插入，iOS 可能弹一次系统「允许粘贴」。光标移动按一个字符（`adjustTextPosition`）。

设置入口在「键盘 → 布局 → 手势 → 字母键上下滑」：26 键逐行编辑，选「自定义文本」时就地输入，支持单键和全部恢复默认。判定与默认回落的用例在 `KeyboardTests/input/LetterCornerHintTests.swift`；设置页的 UI 用例尚未补。

## 符号页输入后返回字母键盘

「键盘 → 布局 → 返回主键盘符号」（共享偏好 `touch_return_to_letters_symbols`，随账号设置同步，只有 iOS 键盘读）里填一串符号，在「符」面板、`#+=` 页和数字页的补充行上写出其中任何一个之后，键盘自动回到字母层，不用再点「拼音」或 123。清单最多 12 个单字素，**留空就是关闭**：清空保存写的是空数组，不会回落成默认清单。

缺省清单是空列表（`default_return_to_letters_symbols`），没配置过的人行为完全不变；字段带 `skip_serializing_if`，空列表不写进共享文档。

判定在 `SymbolReturnPolicy`（`KeyboardLayoutTables.swift`），比较的是「送出的符号 + 它此刻画在键上的字」：`#+=` 页中文层画 `，`、送的却是 `,`，填哪个都能命中；中文标点关着时键面就是 `,`，这时只认 `,`，「符」面板上画 `，` 打出来是 `,` 的情况不会被误切。三个接点是 `typeSymbolLayerFace`、`makeSymbolRow`（大千的共享符号行）和 `showSymbolPanel` 的插入回调；命中且当前在符号页时走与底行「回到字母」键相同的路径（`showsSymbols = false` 加重排键面）。「符」面板的锁定（连续输入符号）不受影响，面板自己决定收不收。用例在 `KeyboardTests/settings/QuickPunctuationSettingsTests.swift`。

## 底行按键的上滑、下滑

空格、中/英、符、表情、回车、常用标点、句号和删除键的上下滑各配一个动作（`BottomKeySwipePreference`，本机 App Group 的 `keyboard.gesture.bottomKeySwipeBindings`，不随账号同步）。出厂默认：**空格上滑上屏当前高亮候选的译文**、回车上滑插入换行、**删除键下滑撤销**（先恢复键盘记下的最近一次批量删除，撤不到再交给宿主撤销栈），其余键与方向都是「无」；显式选「无」会存一条压住默认。123 / ABC（上滑已打开 `#+=`）、地球键（交给系统切换键盘）不在这张表里；⌫ 的上滑清空、横滑删除仍走它自己的手势，表里只管它的下滑。九键左列的「符」、九键大回车和 iPad 第二排的回车与底行对应键共用同一份配置。

手势复用字母键的 `KeyboardKeyButton.swipeActions`（阈值 14pt、先过的方向锁住这次触摸），并要求纵向占优：空格左右拖移光标、标点键上横滑移光标都是横向手势，斜着滑不会被当成上下滑。删除键的下滑由它自己的 pan 判定：竖直向下滑过 40pt 才待命，待命后滑回 16pt 以内撤防，松手时仍待命才执行动作，取消不执行；上滑清空、横滑删除的分支不变。空格自己的 pan 只在横向占优时开始，竖直滑动仍归按键判定。底行不跟「滑动输入符号」总开关——那个开关是字母角标的总闸。

删除键手势用和内存读数气泡同一副深色胶囊提示（`KeyboardGestureHintBubble`，不接触摸，手势照常送按键）：三条提示都只在按住期间显示、松手或系统取消就收掉，不设定时器，跟字母键的上滑角标预览一样跟着触摸状态走——上滑一判出方向就显示「清空」，下滑显示动作短名（出厂默认是「撤销」），按住横滑显示「按住左滑删除、右滑撤销删除」。键盘收起时一并收掉。气泡上沿和内存读数气泡用同一处计算（`bubbleTopBelowBrandKey`，品牌键下沿再留 10pt），两种气泡高度一致；工具栏隐藏、品牌键不在时都退到键盘上方三分之一处。

「上屏译文」取的是释义卡片的同一条值（第一目标语言的第一条义项，离线释义按分号拆条），没有组字、没有候选或还没有译文时什么也不做，不会拿候选原文顶替。设置入口是「键盘 → 手势 → 底行按键滑动」，每个键一行摘要，点开编辑（选项里没有「角标符号」，底行没有角标）；删除键这一行只设下滑，上滑清空、横滑删除仍走键上原有的手势。键盘页上方预览图里的底行也可以直接点（`KeyboardSkinPreview.onBottomKeyTap`），空格、中/英、符、表情、回车、逗号、句号各打开自己那一行，123、地球和 0 不响应。

字母键的逐键动作仍由用户在「键盘 → 布局 → 手势 → 字母键上下滑」里配置，出厂不预置任何下滑动作；上屏译文依赖候选条已经拿到译文（在线翻译或英文释义开关），没开时空格上滑什么也不做。用例在 `KeyboardTests/input/LetterCornerHintTests.swift`（`testBottomKeySwipeDefaultsAndStoredBindings`、`testSpaceKeyCarriesTheTranslationSwipe`、`testBackspaceDownSwipeDefaultsToUndo`）。

## 字母键长按弹出选项

26 键字母键按住 0.5 秒弹出这个键能输入的字符，点一项上屏（`LetterHoldPreference`，本机 App Group 的 `keyboard.gesture.letterHoldOptions`；总开关 `keyboard.gesture.letterHoldOptionsEnabled`，默认开）。默认表**只列拼音声调**：中文 a/e/i/o/u 各四个（`e` → `ē é ě è`），英文用同一张表并多 `ê`、`v` 的 `üǖǘǚǜ`、`n/m` 的音调；字母本身、大写、角标和上下标不列——它们短按、Shift 或上滑就能输入。没有声调的键（q、b…）默认不弹，长按回到输入角标。一个键最多 10 项，弹窗五列一行、最多两行，**始终贴在按键上方**：顶排键上方放不下时由容器顶边约束压回键盘内，不再翻到指下。

三条边界：**组字中长按等同点按**（`KeyboardKeyButton.holdSuppressed` 读 `hasComposition`），否则选个字符会把拼音组字结束掉；**选中项按字面上屏**（先 `finishComposition` 再 `insertDirectText`），不经过拼音引擎；**总开关关掉或这个键存了空数组**时长按回到原来的「输入角标」，滑动出角标不受影响。逐键清单在「键盘 → 手势 → 长按弹出选项」（总开关），点上方预览图的字母键进入编辑页，可填自定义清单（单字素、去重、最多 10 项），留空保存就是这个键不弹，点「恢复默认」回到随语言变化的默认表。读屏没有长按，字母键另挂「显示长按选项」的自定义动作。

弹窗复用九键长按菜单的 `showKeyHoldOptions`（`identifierPrefix` 为 `letterHoldOption`），位置统一由 `KeyboardHoldOptionsLayout` 贴按键上方，不再按空间翻到下方。用例在 `KeyboardTests/input/LetterCornerHintTests.swift`（`testLetterHoldDefaultsFollowTheLanguage`、`testLetterHoldOptionsStoreCustomListsAndEmptyMeansNoPopup`、`testLetterKeyLongPressShowsItsOptions`）。
