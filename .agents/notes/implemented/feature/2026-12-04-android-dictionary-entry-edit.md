# Agent Note: 安卓词库页修改和删除自己的词条

Status: implemented

## Problem

#11667：安卓的拼音词库、粤语词库详情页只能「添加词条」，列表里的行只显示词、编码和权重，点不动。词库列表页的说明写着「点进词库可以启用、停用和编辑词条」，实际编辑不了。Windows、macOS、HarmonyOS 的设置和 iOS 的个人词库都能修改、删除用户自己的词；host-api 的 `edit`（`msime_client_dictionary`）和个人词库队列（`msime_client_personal_dictionary_request`）早就支持带 `previous` 的修改和删除，缺口只在安卓设置页。

## Decision

- **只开放自己加的词**。列表行带来源（`source`）：`user` 的行可以点，弹出「修改」「删除」；随词库安装的和输入时学到的词（`bundled`）副标题加「· 内置」，只读。这与 [Windows 词库页](2026-10-20-windows-settings-lexicon-mac-parity.md) 和 [macOS 内置快捷短语](2026-11-13-macos-bundled-quick-phrase-management.md) 的约定一致：桌面设置不在界面上开放拼音、五笔基础词库的调权重和删除。host-api 照旧接受内置行改权重或删除，安卓界面不调用。
- **修改框**沿用添加词条的 `InputDialog`：词语、拼音（粤语词库是粤拼）、权重三栏，预填原值；没有改动或输入不合规时「保存」不可点。规则在 `LexiconEntryPolicy`：权重 1–100000000，拼音、粤拼的校验与添加相同，编码比较忽略大小写和显示用的撇号。
- **删除**用 `MessageDialog.confirm`：「删除词条？」，正文「「词」（编码）将被删除，此操作无法撤销。」，与 Windows、HarmonyOS 的确认文字同义。
- **先直接写，忙时短等，再排队**。`DictionaryCollectionsStore.editWord` 先发 `edit`（直接写进 Engine），成功就重读列表，用户马上看到改后的样子。本机键盘开着会话时 Rust 回答 `dictionary maintenance busy`。键盘只在 `onFinishInput` 销毁会话：换到别的输入框、离开设置应用（焦点到桌面）都会走到，关掉修改框不会，会话一直留到那时；会话结束后键盘还会短暂同步一次队列。所以 `LexiconEntryPolicy.retryWhileBusy` 每 150 ms 再试，最多只等 1 s，躲开那次短暂同步；还忙就把同一条修改（同一个 `request_id`）排进个人词库队列，提示「已修改，键盘下次启动时生效」，并在本页先按改后的样子显示。队列在键盘会话结束后的空闲同步里应用（离开设置应用即可），或在下次建会话前应用。写之前先收起本页的键盘。
- 加词仍然只走队列（`queueWord`），不在这次改动范围内。

## Alternatives considered

- **内置词也开放调权重和删除（iOS、Windows 7 设置是这样）** — 用户能压低或去掉不想要的内置候选，host-api 和 journal 也支持且能随词库更新重放；但桌面设置已经明确不在界面上开放基础词库的破坏性操作，删掉的内置词只有清除学习记录才能恢复，安卓单独放开会让主流平台不一致，所以不采用。要放开应在各平台一起定。
- **修改、删除都只走个人词库队列（和加词一样）** — 不用等锁，永远不报忙；但队列要等键盘下次建会话才应用，列表在那之前还是旧的，修改后立刻搜不到新词，用户会以为没改成。HarmonyOS 设置也是直接写、只有下载云词库才排队，理由相同。
- **忙时直接报「请收起键盘再试」，不排队** — 行为简单；但修改框自己的输入框就会让键盘建会话，用户每次保存都可能撞上，排队兜底才不让一次正常操作失败。

## Consequences

- **收益**：安卓用户能改正、删除自己加错的词，词库页说明与实际一致；直接写成功时列表立即更新，撞上键盘会话时修改也不会丢。
- **代价与已知上限**：学到的词（来源是 `bundled`）在这里删不掉，只能在键盘候选的长按菜单里「删除词条…」，与 Windows 设置相同。排进队列的修改要等键盘下次启动才进 Engine，本页先按改后的样子显示，重进页面前列表可能与 Engine 不一致。忙时最多让用户多等 1 s（工作线程上，界面不卡）。用本机键盘在修改框里打过字时，会话还开着，修改几乎总是排队：本页先显示改后的样子，但在离开设置应用之前重进这一页，列表会是 Engine 里的旧值，与加词（`queueWord`）现有的表现相同。要消除这一点，得让设置页读得到队列里待应用的修改，或者让键盘在设置应用的对话框关掉时释放会话，都超出这次改动。命名词库仍然只显示条数，不能逐条修改。
- 设置页的 `HostTask` 工作线程是单线程的，等锁的那 1 s 里同一页的其他读写排在后面。

## Verification

- JVM 冒烟 `platforms/android/tests/dictionary/LexiconEntryPolicySmoke.java`：只有 `user` 行可改，权重范围，拼音、粤拼校验，「没改动」的判断，忙时重试的次数和时限（假时钟），错误和提示文字。
- 设备检查 `platforms/android/tests/device/settings/DictionaryEntryEditDeviceCheck.java`（`smoke.sh` 的普通路径和 `--risk`/`--release` 路径）：在合成词库上经安装产品的 `editWord` 和 JNI 修改自己的词的词、编码、权重；内置行的修改和删除被拒、原样不动；键盘会话开着时修改等满时限后排队，会话结束、队列同步后生效；会话在等待中结束时删除直接写进去。由 `DictionaryImportDeviceSmoke -e entry_edit true` 运行：测试包已有 100 个 instrumentation，Android 15 拒绝安装第 101 个。
- 模拟器 API 35 上手动走过：点自己的词弹出「修改」「删除」，改权重、删除后重进页面仍是改后的样子（系统键盘，直接写入）；内置行标「· 内置」、点了没反应；以本机键盘在修改框里打字后保存，提示排队，回到桌面再进来时已应用。
