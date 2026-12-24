import Foundation

/// 「空格确认」：开启（默认）时，组字中按空格直接上屏首选或当前高亮候选词；
/// 关闭时，组字中按空格仅选中并高亮目标候选词而不上屏；高亮候选后继续输入新编码或标点、按回车或点选候选词时再提交该候选词。
///
/// 仅存在本机 App Group，不写入共享偏好文档，也不参与跨设备设置同步。
enum SpaceConfirmPreference {
  static let enabledKey = "keyboard.input.spaceConfirm"

  static var defaults: UserDefaults {
    InputSchemePreference.appGroupDefaults
  }

  static var isEnabled: Bool {
    get { isEnabled(defaults: defaults) }
    set { setEnabled(newValue, defaults: defaults) }
  }

  static func isEnabled(defaults: UserDefaults = defaults) -> Bool {
    defaults.object(forKey: enabledKey) as? Bool ?? true
  }

  static func setEnabled(_ enabled: Bool, defaults: UserDefaults = defaults) {
    defaults.set(enabled, forKey: enabledKey)
  }
}
