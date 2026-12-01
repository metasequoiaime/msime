import SwiftUI

/// 「按键」组：「单按 Shift 切到英文后输出大写」（#11846）和「长按左 Option 打开水杉表情面板」（#11859），都只有 macOS 宿主读；以及桌面宿主都读的「选中文字造词」快捷键（#11949）。
///
/// 单按 Shift 切换中英文关掉时 Rust 给 `enabled: false`：这一行变灰但不消失，免得随别的开关忽隐忽现；标题旁的「?」照样能点开，说明里写着要先打开什么（#10708）。
struct KeysPage: View {
  @ObservedObject var store: PreferenceDocumentStore
  let controls: SettingsControls

  static let shiftTapUppercaseTitle = "单按 Shift 切到英文后输出大写"
  static let shiftTapUppercaseInfo = "单按 Shift 从中文切到英文后，字母直接输出大写，不用一直按住 Shift；再单按 Shift 回到中文。用其他方式切到的英文仍是小写。设置应用里「切换中英文」选 Shift 时才能打开。"
  static let leftOptionHoldTitle = "长按左 Option 打开水杉表情面板"
  static let leftOptionHoldInfo = "按住左 Option 约 0.4 秒，先把正在输入的内容上屏，再打开水杉表情面板。短按 Option、Option 组合键和右 Option 照常使用，密码框里不生效。按住 Option 超过 0.4 秒再点鼠标，面板也会打开。"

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
      }
      if let failure = store.saveFailure {
        Section { Text(failure).foregroundStyle(.red) }
      }
    }
    .formStyle(.grouped)
  }

  /// 布尔偏好的开关：文档里没有这个键时按出厂的关显示，改动只写这一个键。
  private func binding(_ key: String) -> Binding<Bool> {
    Binding(get: { store.value(key) as? Bool ?? false }, set: { store.write(key, $0) })
  }
}
