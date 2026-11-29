import SwiftUI

/// 「按键」组。现在只有「单按 Shift 切到英文后输出大写」（#11846），只有 macOS 宿主读它。
///
/// 单按 Shift 切换中英文关掉时 Rust 给 `enabled: false`：这一行变灰但不消失，免得随别的开关忽隐忽现；标题旁的「?」照样能点开，说明里写着要先打开什么（#10708）。
struct KeysPage: View {
  @ObservedObject var store: PreferenceDocumentStore
  let controls: SettingsControls

  static let shiftTapUppercaseTitle = "单按 Shift 切到英文后输出大写"
  static let shiftTapUppercaseInfo = "单按 Shift 从中文切到英文后，字母直接输出大写，不用一直按住 Shift；再单按 Shift 回到中文。用其他方式切到的英文仍是小写。设置应用里「切换中英文」选 Shift 时才能打开。"

  var body: some View {
    Form {
      if let control = controls.control(SettingsKey.shiftTapUppercaseEnglish), control.offered {
        Section {
          ToggleRow(title: Self.shiftTapUppercaseTitle, info: Self.shiftTapUppercaseInfo, enabled: control.enabled,
                    isOn: binding(SettingsKey.shiftTapUppercaseEnglish))
            .accessibilityIdentifier("keys.shiftTapUppercaseEnglish")
        }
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
