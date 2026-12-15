import SwiftUI

/// 「按键」组：「单按 Shift 切到英文后输出大写」（#11846）、「长按左 Option 打开水杉表情面板」（#11859）以及本地、云剪贴板快捷键（#11390、#11677），都只有 macOS 宿主读；以及桌面宿主都读的「选中文字造词」快捷键（#11949）。
///
/// 单按 Shift 切换中英文关掉时 Rust 给 `enabled: false`：这一行变灰但不消失，免得随别的开关忽隐忽现；标题旁的「?」照样能点开，说明里写着要先打开什么（#10708）。
struct KeysPage: View {
  @ObservedObject var store: PreferenceDocumentStore
  let controls: SettingsControls

  static let shiftTapUppercaseTitle = "单按 Shift 切到英文后输出大写"
  static let shiftTapUppercaseInfo = "单按 Shift 从中文切到英文后，字母直接输出大写，不用一直按住 Shift；再单按 Shift 回到中文。用其他方式切到的英文仍是小写。设置应用里「切换中英文」选 Shift 时才能打开。"
  static let shiftTapSelectTitle = "左右 Shift 选词"
  static let shiftTapSelectInfo = "候选出现时，单按左 Shift 选第 2 项，右 Shift 选第 3 项。展开候选时从高亮项所在行选择。没有候选时按现有中英切换设置处理。"
  static let leftOptionHoldTitle = "长按左 Option 打开水杉表情面板"
  static let leftOptionHoldInfo = "按住左 Option 约 0.4 秒，先把正在输入的内容上屏，再打开水杉表情面板。短按 Option、Option 组合键和右 Option 照常使用，密码框里不生效。按住 Option 超过 0.4 秒再点鼠标，面板也会打开。"
  static let localClipboardTitle = "打开本地剪贴板"
  static let localClipboardInfo = "用水杉打字时按组合键，先上屏组字，再打开本机剪贴板历史。密码框里不会打开历史。点按钮录入，按 Delete 清除，按 Esc 取消。"
  static let cloudClipboardTitle = "打开云剪贴板"
  static let cloudClipboardInfo = "用水杉打字时按下这个组合键，先把正在输入的内容上屏，再打开云剪贴板。切到别的输入法后不起作用，密码框里也不生效。点按钮后按下组合键即可设置，按 Delete 清除，按 Esc 取消。"

  static let addSelectedWordTitle = "选中文字造词"
  static let addSelectedWordInfo = "在任意应用里选中一个词，按下这个组合键，打开预填了这个词和建议编码的「新增词条」，确认后加进个人词典。组合键要带 Control、Option 或 Command；点按钮后按 Delete 清除，按 Esc 取消。"

  var body: some View {
    Form {
      Section {
        if let control = controls.control(SettingsKey.shiftTapUppercaseEnglish), control.offered {
          ToggleRow(title: Self.shiftTapUppercaseTitle, info: Self.shiftTapUppercaseInfo, enabled: control.enabled,
                    isOn: binding(SettingsKey.shiftTapUppercaseEnglish))
            .accessibilityIdentifier("keys.shiftTapUppercaseEnglish")
        }
        if let control = controls.control(SettingsKey.shiftTapSelectCandidates), control.offered {
          ToggleRow(title: Self.shiftTapSelectTitle, info: Self.shiftTapSelectInfo, enabled: control.enabled,
                    isOn: binding(SettingsKey.shiftTapSelectCandidates))
            .accessibilityIdentifier("keys.shiftTapSelectCandidates")
        }
        if let control = controls.control(SettingsKey.symbolPanelLeftOptionHold), control.offered {
          ToggleRow(title: Self.leftOptionHoldTitle, info: Self.leftOptionHoldInfo, enabled: control.enabled,
                    isOn: binding(SettingsKey.symbolPanelLeftOptionHold))
            .accessibilityIdentifier("keys.symbolPanelLeftOptionHold")
        }
        #if os(macOS)
        if let control = controls.control(SettingsKey.addSelectedWord), control.offered {
          HotkeyRecorderRow(title: Self.addSelectedWordTitle, info: Self.addSelectedWordInfo, enabled: control.enabled,
                            chord: store.value(SettingsKey.addSelectedWord) as? String ?? "") { input in
            await HotkeyRecording.apply(input, field: "add_selected_word", path: SettingsKey.addSelectedWord, store: store)
          }
          .accessibilityIdentifier("keys.addSelectedWord")
        }
        #endif
        #if os(macOS)
        if controls.offers(SettingsKey.openLocalClipboard) {
          ShortcutRecorderRow(title: Self.localClipboardTitle, info: Self.localClipboardInfo,
                              chord: store.value(SettingsKey.openLocalClipboard) as? String ?? "") { chord in
            await recordClipboard(chord, field: "open_local_clipboard", path: SettingsKey.openLocalClipboard)
          }
          .accessibilityIdentifier("keys.openLocalClipboard")
        }
        if controls.offers(SettingsKey.openCloudClipboard) {
          ShortcutRecorderRow(title: Self.cloudClipboardTitle, info: Self.cloudClipboardInfo,
                              chord: store.value(SettingsKey.openCloudClipboard) as? String ?? "") { chord in
            await recordClipboard(chord, field: "open_cloud_clipboard", path: SettingsKey.openCloudClipboard)
          }
          .accessibilityIdentifier("keys.openCloudClipboard")
        }
        #endif
      }
      if let failure = store.saveFailure {
        Section { Text(failure).foregroundStyle(.red) }
      }
    }
    .formStyle(.grouped)
  }

  /// 先经宿主试写（写法、水杉自己的快捷键、系统和其他应用占用的组合键），通过才写进文档；空串删掉这个键。
  private func recordClipboard(_ chord: String, field: String, path: String) async -> String? {
    let check = await store.checkToggleHotkey(field: field, chord: chord)
    guard case .accepted(let normalized) = check else { return ShortcutChord.rejection(check) }
    // 写入失败时页面底部已有提示，按钮回到文档里存着的值。
    _ = await store.write(path, normalized.isEmpty ? nil : normalized).value
    return nil
  }

  /// 布尔偏好的开关：文档里没有这个键时按出厂的关显示，改动只写这一个键。
  private func binding(_ key: String) -> Binding<Bool> {
    Binding(get: { store.value(key) as? Bool ?? false }, set: { store.write(key, $0) })
  }
}
