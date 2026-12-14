# Agent Note: iOS 选中文字后用成对标点包住选区（引号、括号各一个开关）

Status: implemented

## Problem

选中一段文字再按标点键，键盘把选区换成一个标点，选中的文字就没了。中文写作里「先选中要强调的那句，再按引号」是很自然的顺序，而 iOS 键盘上的引号和括号一次只写一个字：123 层的 `“` `”` `（` `）`、符号面板的 `“ ” ‘ ’` `（ ） 【 】`、26 键字母角标上的 `"`、`#+=` 层的 `[` 都是这样。用户只能先取消选区、把光标移到段首、按前半个、再把光标移到段尾按后半个。

选区只有宿主读得到，写回也只有宿主做得了（引擎一次按键只写一个标点，见 `crates/engine/src/punctuation.rs` 的模块注释），所以这个行为按平台做。这一轮只做 iOS：Android 的 `InputConnection.getSelectedText` 与桌面三个宿主的选区 API 各不相同，按「一个 issue 一个 PR」分开处理。

引号和括号分成两个开关：「选中一段话，把它括起来」在两种标点上是两个习惯，有人只想要引号，有人写作里主要用括号补注。

## Decision

**偏好。** 共享偏好新增两个布尔键，默认开，等于默认值时不写进文档，没有这些键的旧版本照样能读：

- `quote_wrap_selection`：「引号包裹选中文字」；
- `bracket_wrap_selection`：「括号包裹选中文字」。

两个字段都加在 `crates/client-core/src/preferences.rs` 的 `Preferences` 里：iOS 键盘从会话的偏好快照读它们，不认识的键在那份快照里会被丢掉，所以只加进文档不够。行为只在 iOS，其他宿主保留字段但不使用；`scripts/test-preferences-field-parity.py` 的 `RUST_ONLY` 登记了原因，不随账号同步（`SHARED_FIELDS` 不含它们，缺省属于本机）。macOS 的 `platforms/macos/tests/settings/preference_coverage.py` 也把两个键列进 `NOT_APPLICABLE`，写明「本机用 IMK 与系统编辑器、没有触屏选区这条路径」：这台宿主读不到共享字段时，共享设置页会照常保存但仍不生效，门禁要求每个未接入的字段都写明理由。

**文档注释里不要用 ASCII 括号。** 首次 PR 上 `macOS 15 arm64` 的 `preference-coverage` 一次报了 16 项：除了这两个新字段，还有 `voice_input.pause_millis`、`wubi_candidate_selection.second_key` 等 14 个本已豁免的嵌套字段。原因是 `struct_fields()` 用括号配对切出每个 `pub struct` 的正文，而 `bracket_wrap_selection` 的文档注释里写了 `` `(` `` 和 `` `[` ``，配对深度被注释里的字符带偏，`Preferences` 的正文提前收尾，后面 14 个嵌套字段被当成顶层裸名、对不上它们带点路径的豁免。把注释里的 ASCII 括号改成「左圆括号键」「左方括号键」后，同一脚本报 `416 of 496 ... the other 80 are accounted for`，0 失败。所以两件事都要做：豁免要登记，注释不能带会干扰解析的 ASCII 括号。

**对应表只有一处。** `SelectionWrapPolicy`（`platforms/ios/KeyboardExtension/Sources/input/SelectionWrapPolicy.swift`）把按下的那个字算成「一对 + 管它的开关」：

- 引号：`"` `'` 按引号样式（`quote_style`）取——弯引号下 `“”` `‘’`，直角引号下 `『』` `「」`，与键面和成对标点补全同一组字；`{` 在契约里固定出 `「」`；键面与符号面板上的字面前引号 `“` `‘` `「` `『` 按它自己那一组取，不管当前样式是哪一种。
- 括号：`(` 出 `（）`；`[` 按方头括号样式（`bracket_style`）出 `【】` 或 `〖〗`；键面与符号面板上的前括号 `（` `【` `〖` `〔` `［` `｛` 按字面取。
- 日语方案（`japanese: true`）：与 `KeyboardViewController.japaneseSymbolFaces` 逐字一致，`[` 出 `「」`、`{` 出 `『』`（归引号开关）、`(` 出 `（）`（归括号开关），`"` `'` 保持 ASCII 不包；避免日语 123 / `#+=` 层上的 `「`、`『` 经 `.symbol("[")` / `.symbol("{")` 误包成 `【】` / `「」`。
- 其他键一律返回空：顿号、逗号、句号、后半个都不是「前半个」。

**书名号不在这条路上。** `《》` `〈〉` 的嵌套层数由引擎维护（外层 `《》`、内层 `〈〉`），绕过引擎写一对就分不清此刻该用哪一组；要包书名号，得让引擎报告当前层数或提供一个「按层数取字」的查询，那是另一件事。所以选区内按 `《` 仍只出一个书名号。

**写回一次。** `KeyboardViewController.wrapSelectionInPair(_:)` 读 `textDocumentProxy.selectedText`，把 `前半个 + 选区 + 后半个` 作为一段文字交给 `insertText`：编辑器把这次插入当作替换选区，光标落在后半个之后，撤销也只需一步。上屏不计入打字统计（`countsAsTyping: false`）——选中的字是之前打的，不该再算一次。

**四个入口，都是「按下的不是这两类标点、或管它的开关关着就按原路走」。**

- `handleSymbol` 的中文标点路由，在把 ASCII 键交给 Engine 之前（注音符号行同步在 `zhuyinSymbolText` 后对字面中文前标点生效）；
- 标点锁定为中文时的英文模式，在 `lockedEnglishPunctuationInput` 之后（这时标点键出的仍是中文标点，但仍避开 `preserve_english_punctuation`）；
- `insertSymbolLayerLiteral`：123 层和 `#+=` 层上的中文标点是字面插入的；其中的 ASCII 键经 `SelectionWrapPolicy.allowsAsciiKey` 门禁，只在中文标点生效、不在本地模式、非韩/越/藏方案且未设保留英文时包住；
- 符号面板的 `onInsert`：面板上的中文标点同样是字面插入，包住之后仍记进最近使用、照常回到字母键盘；只认字面中文前标点（`allowAsciiKeys: false`），免得在「英文」分页或英文模式下点 ASCII 标点被包成中文标点。

**不做的情况。**

- 组字中：按标点键是结束组字，这时读到的选区不可靠。
- `preserve_english_punctuation` 里的键（中文模式及锁定中文标点的英文模式）：Engine 会写出 ASCII 标点，包住就成了中文标点，与键面对不上。
- 英文标点模式（`chinese_punctuation == false` 或 `punctuation_lock == "english"`）与本地模式下的 ASCII 键：同上，路由按英文标点输出，ASCII 键不包成中文标点；字面点下的中文标点键仍按字面包住。
- 韩文、越南文、藏文等 ASCII 方案（`inputScheme.writesAsciiPunctuation`）：由 `allowsAsciiKey` 显式拦下（`KeyboardPunctuationContext.engineInput` 对单字节 ASCII 标点直接返回原键，不走 `asciiMarks` 分支）。
- 符号面板「英文」分页里的 ASCII 符号：用户在英文分页点的是 ASCII 字符本身，传 `allowAsciiKeys: false` 不转成中文标点。
- 没有选区：那是普通的一个标点，仍走原来的标点路由（智能标点、成对标点补全、跨过后半个都不变）。

**不经过 Engine 的理由。** 引擎的引号交替是按键保存的开关式状态（`last_alternating_quote`），一次前引号一次后引号；书名号嵌套是计数。包住选区写的是一个完整的一对，交替该走两次、净变化为零，嵌套也该回到原处，所以这条路上既不调 `handlePunctuationWithContext`，也不动那两个状态：下一个键仍按原来该出的字出。只有一种情况会看出差别——用户此前留下一个没关的前引号（例如打了 `“` 再选中文字包引号），这时下一个引号是后半个，正好关掉外面那一对；成对标点自动补全开着时宿主每次都会把后引号改回前引号（`reopenQuote`），这个差别看不出来。

**设置。** iOS「表达」页的「标点」组新增两行，紧跟「自动补全成对标点」（都在管成对标点）：「引号包裹选中文字」「括号包裹选中文字」，说明分别是「选中文字后按 `“ ‘ 「 『 或 " ' {`，用一对引号包住选中的文字」「选中文字后按 `（ 【 〖 〔 ［ ｛ 或 ( [`，用一对括号包住选中的文字；书名号 `《》` 不包」。缺键按开显示，与键盘读的缺省一致。

说明里把能触发的符号逐个列出来，而不是只写「输入引号/括号」：哪些键算「引号」「括号」在键盘上看不出来——123 层、`#+=` 层和符号面板画的是同一个字的不同写法，`{` 出的还是 `「」`，用户只能一个个试。这份清单与 `SelectionWrapPolicy.pair(for:)` 的表逐字对应，改表时要一起改。`packages/ui` 的共享设置页不加这两行：迁移期只修缺陷，而且它会被 macOS、Linux、HarmonyOS 读到，那三个平台没有这个行为。

## Alternatives considered

- **一个开关管两类标点（「成对标点包裹选中文字」）。** 少一个键、少一行界面。没采用：引号和括号在写作里的用法不同，有人只要引号；分开之后还能单独关掉某一类而不影响另一类，语义也更直白。
- **括号也走「只包引号」那条路，靠 `成对标点自动补全` 顺带完成。** 最省事：补全已经在写后半个。没采用：补全补的是空的一对、光标停在中间，选区在这一步已经被替换掉，包不住选中的文字。
- **书名号 `《》` 一起包。** 更完整：选一段话按 `《` 得到 `《内容》` 同样自然。没采用：嵌套层数在引擎里，宿主自己写会写出 `《…《…》…》`，与契约要求的内层 `〈〉` 不符。
- **走 Engine：先上屏前半个，再用 `closePair` 补后半个。** 最强的理由是复用成对标点补全那条已经测过的路，引号交替也自动前进。没采用：引擎在写前半个时就把选区替换掉了，选中的文字得先读出来、再整段写回去，等于绕开引擎；而交替「两次等于没变」，不补偿才是对的。
- **只包 ASCII 的 `"` `(`。** 改动最小，一行钩子。没采用：iOS 上引号和括号主要从 123 层和符号面板点出来，那两处是字面插入的 `“` `（`，只包角标等于这个功能在真机上几乎用不到。
- **默认关。** 不改变现有用户的手感，也符合 AGENTS.md 对默认值的谨慎。没采用：这两个功能只在「有选区 + 按前半个」时生效，原来的结果是选区被删掉，包住不会更差；与同组的「自动补全成对标点」默认开保持一致。要改回默认关，每个键只需改一个默认值和一处 `?? true`。
- **把包住做在共享层（host-api）里，六个宿主一次到位。** 最强理由是行为只有一份。没采用：选区只有宿主知道，共享层拿到的是「上屏文字」，看不到「用户选了什么」，这条路走不通。

## Consequences

- 收益：选中文字后按引号或括号（无论从 123 层、`#+=` 层、符号面板还是字母角标）得到一对标点包住的文字，光标停在后半个之后；两个开关各自关掉后逐字回到原来的行为。
- 代价与已知上限：
  - 只在 iOS 有入口与行为；Android、Windows、macOS、Linux、HarmonyOS 保留这两个字段但不使用，共享设置页也不显示。
  - 书名号不包，见上。
  - 富文本编辑器里写回的是纯文本，选区内原有的格式（粗体、链接、颜色）可能丢。这是「读出来再写回去」这条路本身的限制。
  - 撤销记录因编辑器而异：系统文本框里是一次插入，一步撤销；个别把 `insertText` 拆成删除加插入的编辑器会多一步。
  - 有选区时按前半个不再可能「只替换成那一个标点」，要去掉选区里的字得先按删除。
  - 包完之后光标在后半个之后，接着按同一个后半个（`）` `”`）会再写一个；成对标点补全的记录栈这时没有新条目，不会跨过——与「先打前半个再打后半个」是两条不同的路。
- 回归：对应表、两个开关的缺省与互不影响、包住的整段文字在 `platforms/ios/KeyboardTests/input/SelectionWrapTests.swift` 里；真实控制器上换掉 `textDocumentProxy` 后验证选中「文字」按 `"` 得到 `这是一段“文字”。`、按 `(` 得到 `这是一段（文字）。`，没有选区、按的是后半个或书名号时不动文档。偏好字段的缺省与保存由 `crates/client-core` 的 `selection_wrap_switches_default_on_and_survive_a_save` 钉住（两个键各自缺省开、不写进文档、写 `false` 后读回来仍是 `false`、互不影响）。

## Verification

- `cargo test -p msime-client-core --locked selection_wrap`：新增偏好用例通过。
- `python3 scripts/test-preferences-field-parity.py`：42 个共享类型一致，两个键都按 `RUST_ONLY` 登记。
- `platforms/macos/tests/settings/preference_coverage.py` / `scripts/test-macos-preference-coverage.py`：两个键按 `NOT_APPLICABLE` 登记并写明 macOS 没有触屏选区路径；文档注释里的 ASCII 括号改成文字，避免干扰 `struct_fields()` 的括号配对。上游 PR 的 `macOS 15 arm64` 曾一次报 16 项（2 个新字段 + 14 个被解析错位的已豁免字段），两处都修好后本地脚本 0 失败、单测 4/4 通过。
- `cargo fmt -p msime-client-core -- --check`、`test-ios-settings-group-header-linkage.py`、`test-ios-disabled-row-info-tip.py`、笔记的 tree/format 两个校验器：都过。
- Swift 单测：`SelectionWrapTests` 覆盖对应表、开关独立性、日语映射、`allowAsciiKeys` / `allowsAsciiKey` 门禁及控制器真实写回，由 GitHub Actions `iOS Simulator` 执行验证。
- 真机确认：已在 iOS 真机上确认选中文字按引号键得到一对引号包住选区、按括号键得到一对括号包住选区。
