import Foundation

extension SettingsKey {
  /// 「自造词位置」（#11863）：五笔自造词入库时排在同码已有词之后（默认，不写这个键）还是之前（`"top"`）。
  static let wubiPhrasePlacement = "wubi_phrase_placement"
}

/// 五笔自造词入库时排在同码已有词之后还是之前（#11863）。取值与共享偏好的 `WubiPhrasePlacement`（`crates/client-core/src/preferences.rs`）、iOS 的同名枚举（`platforms/ios/SharedUI/preferences/WubiPhrasePlacementPreference.swift`，迁移的 M2(c) 再换成这一份）和 Windows 设置页相同：`bottom` 排在同码已有词之后（默认），`top` 排在它们之前；只管入库这一次，之后照常参与调频。
enum WubiPhrasePlacement: String, CaseIterable, Hashable {
  case bottom
  case top

  var title: String {
    switch self {
    case .bottom: return "同码词后"
    case .top: return "同码词前"
    }
  }

  /// 文档里的值；缺这个键或取值不认识（更新的版本写的）时按 `bottom` 读，与共享偏好读盘时的回退一致。
  init(documentValue: Any?) {
    self = (documentValue as? String).flatMap(WubiPhrasePlacement.init(rawValue:)) ?? .bottom
  }

  /// 写进文档的值。共享偏好在默认值时不写这个键，所以 `bottom` 是 nil（补丁里的 null，删掉这个键），而不是写 `"bottom"`。
  var documentValue: String? {
    switch self {
    case .bottom: return nil
    case .top: return rawValue
    }
  }
}
