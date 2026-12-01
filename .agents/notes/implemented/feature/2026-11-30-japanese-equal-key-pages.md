# Agent Note: 日语方案的主键盘 = 按「减号/等号翻页」翻页

Status: implemented

## Problem

来源（MSIME-Windows）的 `IsJapaneseDisabledPagingKey` 在日语方案下同时屏蔽 `-` 和 `=` 两个翻页键：`-` 要输入长音 `ー`，`=` 只是跟着一起被排除。本仓各宿主照搬了这条规则，于是日语用户开着「减号/等号翻页」时，主键盘裸 `=` 不翻页，而是作为标点结束组字（#12004）。`-` 的排除有不可替代的理由（长音没有别的键可打），`=` 没有：日语罗马字不用 `=` 拼写，翻页偏好也是用户自己打开的。

## Decision

维护者决定：只有 `-` 在日语里留给长音，任何翻页偏好下都不翻页；`=` 和其他方案一样服从共享偏好 `navigation.minus_equal`，在所有宿主上：

- 开着翻页、有候选、未按 Shift 时，主键盘 `=` 翻到下一页，组字保留，数字键随后选当前页的词。
- 关掉翻页时，`=` 照旧是标点（或各宿主原来的引擎输入路径），行为与改动前相同。
- Shift 的 `+`、Shift 的 `_` 和小键盘加号不受影响。以词定字的取舍不变：各宿主原来是否让以词定字认日语的 `=`，现在仍然一样（以词定字与减号/等号翻页本来就不能同时开）。

各宿主的落点：

- macOS：`InputControllerPhysicalKeys.h` 新增 `IsJapaneseLongVowelKey`（只认物理键 27，合成事件退回字符 `-`），普通候选窗和展开网格的翻页判断改用它；`IsJapaneseMinusEqualKey` 仍决定没被翻页拿走的日语 `-`/`=` 交给 Engine 而不是以词定字。临时日文与日语方案同规则。
- Linux Fcitx5：`FcitxEngine.cpp` 普通候选窗去掉 `=` 上的日语排除，展开网格只排除日语的 `-`。
- Linux IBus：`ClientEngine.cpp` 翻页只跳过 `japanese_long_vowel`，删去 `japanese_minus_equal`。
- HarmonyOS 2in1：`HardwareKeyRouter.ts` 的日语标点只包括 `-`、Shift 的 `=` 和关掉翻页时的 `=`。`navigation()` 对关掉的绑定回 `IGNORED`，所以关掉时的 `=` 必须绕开它，否则会被吞掉而不是作为标点上屏。
- Android：`CandidateNavigationPolicy.commandFor` 的日语排除只剩 `KEYCODE_MINUS`。
- iOS：键盘扩展收不到实体键盘按键，没有这条路径。网页引擎（`crates/engine-wasm/src/host.rs`）本来就只截日语的 `-`，`=` 一直按翻页走，不用改。
- Windows：由外部贡献者的 #12005 实现（TSF 即时与排队两条路径把裸 `=` 交给 Server，`PunctuationPolicy.h` 在有候选且开着翻页时不再把它当标点，`NavigationPolicy.h` 放行日语裸 `=`），本篇不重复改。

## Alternatives considered

- **照来源保留 `-`/`=` 一起不翻页。** 理由是与来源逐字一致，宿主之间也已经一致。但这让「减号/等号翻页」在日语里只剩一个开关名，用户打开后得不到下一页，且没有任何长音之类的输入需要占用 `=`；维护者在 #12004 明确选择偏离来源。
- **日语里 `-`/`=` 都翻页，长音改由别的键输入。** 翻页对称，但长音是日语输入最常用的符号之一，没有替代键，不考虑。
- **只修 Windows（#12005），其他宿主保持原样。** 改动最小，但同一份共享偏好在不同宿主上意义不同，违背各宿主共用 `navigation` 偏好的约定。

## Consequences

- 收益：日语用户开着「减号/等号翻页」时 `=` 有了预期的效果，五个有实体键盘路径的宿主口径一致。
- 代价：日语里 `-`/`=` 不再对称，`=` 可以翻下一页而 `-` 不能翻上一页；需要上一页的用户仍可用 Page Up、`,` 或 Shift+Tab 等其他翻页组。
- 与来源的差异记录在 `docs/windows-parity.md` 的「日语」条目和 `scripts/test-reference-feature-log.py` 对 `feat(japanese): 日语模式禁用 -/= 翻页并用 - 打长音符` 的说明里。
- 非美式布局：macOS 和 Linux 按物理键或 keysym 判断，Windows（#12005）同时要求键码 `VK_OEM_PLUS` 和字符 `=`。JIS 布局的裸 `=` 在 `-` 键加 Shift 上，各宿主都不会把它当翻页键，这与改动前一致。

## Verification

- macOS：`platforms/macos/tests/candidate/CandidatePaginationTest.cpp` 覆盖 `IsJapaneseLongVowelKey` 和 `ClassifyControllerKey` 的日语 `=` 翻页，已在本机编译运行通过。
- HarmonyOS：`platforms/harmony/tests/keyboard-logic.test.ts` 覆盖开着翻页时 `=` 回 `NEXT_PAGE`、关掉时回 `PUNCTUATION`、Shift 的 `+` 仍是标点，本机 `tsc` 编译后 node 运行通过。
- Android：`platforms/android/tests/keyboard/CandidateNavigationPolicySmoke.java`，本机没有 JDK，交给 CI。
- Linux：Fcitx5 `platforms/linux/fcitx5/tests/native.cpp` 和 IBus `platforms/linux/tests/runtime/engine_smoke.cpp` 用真实会话组 `kou` 的多页候选，断言 `=` 翻页且不提交；Fcitx5 另断言关掉翻页后 `=` 不再翻页。Ubuntu 编译机不通，交给 CI。
- macOS 的 `handleEvent:` 整条路径没有新增 `ShortcutTest` 用例，只由纯函数用例覆盖判断本身。
