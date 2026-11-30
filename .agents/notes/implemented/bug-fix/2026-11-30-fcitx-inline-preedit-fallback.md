# Agent Note: Fcitx5 面板代画正在输入的编码改成可关的默认开启项

Status: implemented

## Problem

[Fcitx5 面板回退遵守候选窗口预编辑开关](2026-11-10-fcitx-panel-preedit-visibility.md)（#11164、#11201）让不声明 `CapabilityFlag::Preedit` 的应用在「候选窗口预编辑」为「不显示」时不再收到面板代画的编码。JetBrains 用户要的正是这个，但 Steam 等 XWayland 应用同样不接受客户端预编辑，同一组设置下用户在那里完全看不到自己打的编码，只剩候选（#12025）。两位报告者在同一种情形下要的行为正好相反，没有一种固定行为能同时满足。

## Decision

共享偏好新增 `inline_preedit_fallback`（`crates/client-core/src/preferences.rs`），缺字段和新装都按开启，不进跨设备同步白名单。Fcitx5 宿主（`platforms/linux/fcitx5/FcitxEngine.cpp` 的 `FcitxState::render()`）对没有客户端预编辑能力的上下文：

- 开启时，只要行内预编辑样式不是「不显示」，就把编码交给 `inputPanel().setPreedit()`，不看 `candidate_preedit_style`，等于 #11201 之前的行为。
- 关闭时回到 #11201 的规则：候选窗口预编辑为「不显示」就不代画。
- 韩文、注音等 `AlwaysInlinePreedit` 方案始终代画；声明了客户端预编辑能力的上下文只收客户端预编辑，不受这个开关影响。

默认开启的理由：看不到自己在打什么比候选窗多一行更糟，前者让输入无法进行，后者只是多余的信息。维护者在 #12025 的处理指示里定下默认开启，#11164 那类用户在设置里关掉。

开关在共享设置页「候选窗口 › 预编辑」，只在 Linux 宿主显示（`packages/ui/src/settings/pages/appearance-page.tsx`）。这是修 #12025 这个缺陷所需的入口，属于 AGENTS.md「`packages/ui` 只修缺陷」的范围：Linux 目前只有 Tauri 设置页，不给入口的话 #11164 的用户在默认开启之后没有办法回到他们要的行为。

IBus 宿主（`platforms/linux/src/core/ClientEngine.cpp`）不读这个偏好：它总是把预编辑交给 ibus-daemon，不支持预编辑的客户端由 IBus 自己的面板画，宿主从来没有按 `candidate_preedit_style` 压掉这条回退，所以它的行为本来就等于开启。

## Alternatives considered

- **按程序名或 XWayland 识别客户端，只对它们恢复代画。** 最强的理由是不用新增设置，两位报告者都直接得到想要的结果。不用它是因为 Fcitx5 拿到的程序名不稳定，XWayland 与否也不等于「用户想不想看编码」：JetBrains 在 XWayland 下运行时同样会被归进去，#11164 又会回来。
- **保持 #11201 的行为，只在文档里提示改「候选窗口预编辑」。** 理由是没有新代码路径。但这要求 XWayland 用户为了看到编码而在所有应用里打开候选窗口预编辑，等于让一个设置承担两件事，正是 #11201 拆开的那种耦合。
- **默认关闭，让 #12025 的用户自己打开。** 不改变 #11201 之后的手感。但默认状态下一类应用完全看不到输入，比默认多一行严重，维护者选择默认开启。

## Consequences

升级后，候选窗口预编辑设为「不显示」的 Linux Fcitx5 用户在不支持客户端预编辑的应用里会重新看到候选窗顶端的编码；不想要的人在「候选窗口 › 预编辑」里关掉这一项。支持客户端预编辑的应用、IBus 用户和其他平台不变。macOS 的 `preference_coverage.py` 把这个字段记为不适用。

验证：`crates/client-core/src/preferences/tests.rs` 覆盖缺字段按开启、关闭后与「不显示」一起存住、恢复默认值回到开启；`apps/desktop/tests/settings/candidate-settings-layout.test.tsx` 覆盖开关只在 Linux 出现、缺省勾选、关闭后保存 `false`；`platforms/linux/fcitx5/tests/native.cpp` 覆盖缺字段和开启时代画、关闭时不代画、有客户端预编辑能力时只走客户端预编辑。原生 Fcitx5 测试只能在 Linux CI 上编译运行；真实的 Steam（XWayland）与 JetBrains 组合仍需两位报告者复验。
