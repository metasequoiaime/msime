# Agent Note: #11863 macOS 五笔自造词位置入口迁移边界

Status: implemented

## Problem

#11863 要求在 macOS 上为五笔自造词位置增加设置入口。共享 Rust 偏好 `wubi_phrase_placement`（文档顶层键，`crates/client-core/src/preferences.rs` 的 `WubiPhrasePlacement`）、默认值和引擎行为已经存在：host-api 把它交给引擎（`crates/host-api/src/lib.rs` 的 `wubi_phrase_placement_code`），macOS 的输入法进程每秒按修订号重读偏好时就接到改动。缺的只是入口。macOS 的设置界面当时由共享 React 页承载，`platforms/macos/src/settings/` 的 AppKit 窗口只作为设置应用无法启动时的回退。

此前 PR #11902 把入口加进 AppKit 回退窗口，违反了 `docs/ARCHITECTURE.md` 中「macOS 的 AppKit 设置窗口冻结为回退」的边界，已关闭，不能作为本 issue 的合并实现。

## Decision

macOS 入口随原生设置迁移实现，放在输入菜单「更多设置…」打开的原生设置窗口里（`shared/settings-ui`，`--native-settings` 独立进程，外壳见 [macOS 原生设置外壳](./2026-11-29-macos-native-settings-shell.md)）。冻结的 AppKit 回退窗口和 `packages/ui` 都不加控件。

- 窗口的「输入」组（`NativeSettingsPage.input`，排在「标点」之前）里有「五笔」一节，节里一行「自造词位置」，弹出菜单两项：「同码词后」（默认）和「同码词前」，「?」说明与 iOS 词库页相同。这一节在 `shared/settings-ui/pages/WubiPhrasePlacementSection.swift`，「输入」组的页面 `InputPage.swift` 只把各节排起来，别的输入类开关各自加一节、各占一个文件。
- 这一行出不出现、能不能改只看 Rust 的 `msime_client_settings_controls`：本版本有五笔、五笔已加进系统输入法列表、并且学习开着时 `offered`（`crates/client-core/src/preferences/controls.rs`，与 Windows 的 `wubi_phrase_placement_offered` 同一条件，只是「五笔」看的是已加进列表的模式而不是当前方案）。Swift 里不判断方案或学习开关。整组只有这一行时，没有它就不列「输入」组。
- 「五笔已加进列表」由外壳在进程启动时按五笔在菜单栏里的入口探测（`MSIMENativeSettingsEnabledSchemes` 经 `MSIMEInputModeIDForSchemeIn`）：full 看 `.Wubi`，五笔版只声明 `.Hans`、五笔的名字和图标放在它上面，所以看 `.Hans`（`platforms/macos/scripts/edition_bundle.py` 的 `mode_plan`）。`input_method_main.mm` 不需要另外改。
- 取值沿用 iOS 枚举的形状（`shared/settings-ui/preferences/WubiPhrasePlacement.swift`）：缺键或不认识的值按 `bottom` 读；选「同码词前」写 `"top"`，选「同码词后」写 null、删掉这个键，因为共享偏好在默认值时不写它。写入是只含这一个键的字段级补丁。iOS 仍用自己的 `WubiPhrasePlacementPreference`，迁移的 M2(c) 再换成这一份。

## Alternatives considered

- 重新提交 #11902 的 AppKit 回退实现：会把新功能继续放入已冻结的回退窗口，违反现有架构决定。
- 在共享 React 页临时增加 macOS 控件：会扩大 `packages/ui` 的设置职责，与迁移期间只修缺陷的约定冲突。
- 先修改默认值或缺字段行为：会改变已有用户的输入手感，且不是本 issue 授权范围。
- 选「同码词后」时写 `"bottom"`：读起来与删键等价，但文档里多出一个默认值，与 Rust 的 `skip_serializing_if` 和 iOS 的写法都不一致，往后比较或同步文档时会出现无意义的差异。

## Consequences

- macOS 用户能在原生设置窗口里选五笔自造词的位置，正在打字的输入法约一秒内接到；Tauri 设置应用和 AppKit 回退窗口里仍然没有这一行，迁移期两个设置界面并存。
- 这一行跟着五笔模式走：full 版里把「五」从系统输入法列表删掉、只在「中」下面切到五笔方案的人看不到它，要先把五笔模式加回列表；窗口开着时在系统设置里加减模式，要重开窗口才反映。
- 已加进列表的模式靠 `MSIMEInputSourceIsEnabled` 探测，单元测试用替身探针覆盖了 full 与五笔版的模式标识，真机上还要随打包验证一次。
- 测试：`native-settings-ui` 的 `tests/settings/NativeSettingsWubiPlacementTest.swift` 覆盖文档值的读法与回退、选回默认时补丁是 null 且文档里删掉键、补丁只带这一个键、「输入」组只在这一行 `offered` 时出现并排在「标点」之前；规则本身由 `controls.rs` 的 `wubi_placement_needs_the_wubi_scheme_its_input_mode_and_learning` 按每个版本覆盖，模式标识由 `native-settings-launcher` 覆盖。
