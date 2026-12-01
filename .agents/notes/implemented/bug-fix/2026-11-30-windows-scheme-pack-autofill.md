# Agent Note: Windows 设置应用补齐已保存方案需要的词库

Status: implemented

## Problem

#12011：Windows 日文方案打 `kimi` 出不了「君」，只有假名。windows-v0.5.0（#11042）起，`platforms/windows/installer/Prepare-PackageFiles.ps1` 让现代 full、pinyin 包不带日文词典组（`msime-japanese.dat` 和两份 Mozc 许可文本），五笔码表和语言词库同样不带，见 [全平台安装包瘦身](../feature/2026-11-07-all-platform-package-slimming.md)。那篇笔记定下的 Windows 入口是「方案组里显示词库行，用户点『下载』或『从文件导入』」：`install_sentence_pack` 只由那一行的按钮调用。没点的人选了日文方案，引擎没有日文模型时静默退化成只转假名（`crates/engine/src/ime/registry.rs` 的 `activate`；`crates/host-api/src/lib.rs` 的 `LanguageDictionaries::serve` 对日文返回 `true`），输入时没有任何提示，从旧版本升级上来的用户更是从没见过那一行。

macOS 和 Linux 不受影响：共享设置应用启动时跑 `apps/desktop/src-tauri/src/platform/desktop/desktop_resource_packs.rs` 的 `ensure_saved_packs`，按 `needed_packs` 补齐已保存方案需要的资源包。

## Decision

Windows 原生设置应用照 `needed_packs` 的规则自动补齐方案词库，不再只靠用户点按钮。

- **规则在 `SchemeResourcePackModel.h` 的 `packs_to_fill`**：当前方案是日文时要日文词典；当前方案或 `last_chinese_scheme` 是五笔时要五笔码表，是粤拼、注音、笔画时要语言词库。只要本版本提供该方案（`edition_offers_scheme`，版本表 `input_schemes`）、且读回的状态不是 `installed` 或 `bundled`（`available`）。`outdated` 照样补，与桌面「不是 Installed 就装」相同。`last_chinese_scheme` 读到 `japanese` 这种坏值时不据此下载日文词典。
- **什么时候补**：设置窗口打开时、在设置里改方案（`select_scheme`）之后、以及设置窗口换上一份重新读到的文档、而这份文档的 `scheme` 或 `last_chinese_scheme` 与之前不同时（`scheme_selection_changed`）。换文档有两条路：窗口重新激活时发现别处（托盘、同步）存了新的修订号，和窗口自己调用 `reload_document`（账号页应用云端设置、导入设置文件、读设置失败后点「重试」）。后者换上文档后修订号已经是新的，重新激活时不会再发现变化，所以 `reload_document` 自己比较、自己补；窗口打开时那次传 `false`，词库在界面建好后另外补。这几处都只调用 `request_saved_scheme_packs` 打标记并读一次资源包状态；`refresh_sentence_packs` 最后一次读成功后才由 `fill_saved_scheme_packs` 决定装哪些，读回之前不知道装没装，不能当成没装去下载（#10839）。标记用一次就清掉，安装失败或被取消不在这里重试，失败说明照旧画在方案页那一行上。正在装的包不重复发起。
- **安装走原来的 `install_sentence_pack(id, false)`**：同一个下载镜像、更新通道、进度、取消和失败说明，方案页那一行显示「正在下载和校验词库…」和「取消」。
- **临时日语和日文混输不触发下载**：它们改的是 `local_modes.temporary_japanese`、`mixed_input.japanese`、`multilingual_input.languages`，不改 `scheme`，与 `needed_packs` 的注释一致。没选日文方案的人只是顺手打几个日文，不该替他们下 60 多 MiB。
- **共享契约不动**：`LanguageDictionaries::serve` 的返回值和引擎的退化行为不改，其他平台不受影响。
- **临时日语缺词典时就地提示（#12010）**：host-api 没有日文模型时由 `apply_local_mode_resource_gates` 把 `local_temporary_japanese` 关掉，设置里「临时日语(R 模式)」的开关却照样显示开着、没有任何说明，按 Shift+R 什么都不发生。现在这一行由 `temporary_japanese_row` 画：状态读回、日文词典不是 `installed` 或 `bundled` 时，在开关下面写「需要日文词典，下载后切换一次输入框生效。」并就地给「下载日文词典」，点了走同一个 `install_sentence_pack("japanese", false)`；正在下载时只说进度，下载失败的说明也画在这一行。文案和显示条件在 `SchemeResourcePackModel.h` 的 `temporary_japanese_hint`。这里只提示不自动下载，理由同上。
- **测试开关**：设了环境变量 `MSIME_SETTINGS_NO_RESOURCE_PACK_FILL` 时不自动补齐。只给 `platforms/windows/tests/tools/settings_ui.ps1` 用：它在合成状态目录里来回切到五笔，自动下载会联网，下完的码表还会让后面 `Assert-SchemeResources` 断言的「未安装」变成「已安装」。

## Alternatives considered

- **在安装包里把日文词典加回 Full 包**：最直接，用户装完就能用。不用：瘦身是有意的决定（Full 包少约 222.8 MiB），而且五笔码表、语言词库是同一类问题，加回一项治不了另外两项。
- **只在输入法里提示「缺日文词典」**：用户打字时就能看到原因。不用：TSF 宿主里没有合适的位置放一个下载入口，提示之后用户仍要去设置里点；而 macOS、Linux 已经是自动补齐，Windows 跟着走一套规则最省事。可以作为后续补充，不替代自动补齐。
- **改 `serve()` 让缺日文模型时报错而不是静默退化**：问题暴露得更早。不用：这是共享 host-api 契约，各平台都靠「缺资源就退化」保证会话能起来；而且报错并不会把词典装上。
- **只在改成日文方案时补、启动时不补**：更保守，不会在用户没动设置时联网。不用：已经选着日文、从旧版升级上来的用户正是这次受影响的人，不在启动时补他们永远拿不到词典；桌面 `ensure_saved_packs` 也是启动时补。

## Consequences

- **收益**：选着日文、五笔、粤拼、注音、笔画方案的 Windows 用户打开一次设置就会在后台装上缺的词库，装好后切换一次输入框生效，与 macOS、Linux 一致。
- **代价**：用户在方案页手动「删除」了当前方案需要的词库后，下次打开设置窗口会再下回来；桌面 `ensure_saved_packs` 也是这样。
- **残留风险**：自动补齐挂在设置应用上，从不打开设置的人仍拿不到词典，直到打开一次设置；输入时也还没有缺词库的提示。「日文混输」「连续输入：日文」两行缺词典时仍只在「?」里说明不生效，没有就地下载。
- **对旧决定的修改**：[全平台安装包瘦身](../feature/2026-11-07-all-platform-package-slimming.md) 里「需要点击下载或从文件导入」的 Windows 部分由这篇取代；下载和导入按钮照旧保留。

## Verification

- `platforms/windows/tests/ui/scheme_resource_pack_model.cpp`：日文、五笔、`last_chinese_scheme` 为五笔、全拼、临时日语（`scheme` 仍为全拼）、粤拼等语言方案、已安装和随包的跳过、过期的照补、本版本不提供的方案不下载；`scheme_selection_changed` 在方案或记住的中文方案变了、或之前没读到文档时要补，两项都没变时不补。本机用 `clang++ -std=c++17 -Wall -Wextra -Werror` 编译运行通过。
- 同一个测试覆盖 `temporary_japanese_hint`：缺词典、过期时给下载；已装、随包、状态没读回、读失败时不提示；下载中只说进度。
- `main.cpp` 的接线只能在 Windows 上编译；本机不能构建 Windows 宿主，交给 CI 的 Windows 编译和原生设置作业。没有 Windows 桌面，未在真机上验证自动下载。
