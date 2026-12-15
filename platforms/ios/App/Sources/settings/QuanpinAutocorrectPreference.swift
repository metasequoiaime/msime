import CoreFoundation
import Foundation

/// 26 键全拼在偏好文档中的四个开关。
enum QuanpinAutocorrectPreference: String, CaseIterable {
  case neighbor = "autocorrect_neighbor"
  case transposition = "autocorrect_transposition"
  case missing = "autocorrect_missing"
  case extra = "autocorrect_extra"

  func isEnabled(in document: [String: Any]?) -> Bool {
    let fields = document?["quanpin"] as? [String: Any] ?? [:]
    if let explicit = Self.boolean(fields[rawValue]) { return explicit }
    switch self {
    case .neighbor, .transposition: return true
    case .missing, .extra: return Self.inherited(in: fields)
    }
  }

  func set(_ enabled: Bool, in document: inout [String: Any]) {
    var fields = document["quanpin"] as? [String: Any] ?? [:]
    if self == .neighbor || self == .transposition {
      // 先保留未单独配置的漏打、多打有效值，再写被点按的旧项。
      let inherited = Self.inherited(in: fields)
      for category in [Self.missing, Self.extra] where Self.boolean(fields[category.rawValue]) == nil {
        fields[category.rawValue] = inherited
      }
    }
    fields[rawValue] = enabled
    document["quanpin"] = fields
  }

  private static func inherited(in fields: [String: Any]) -> Bool {
    (boolean(fields[neighbor.rawValue]) ?? true) || (boolean(fields[transposition.rawValue]) ?? true)
  }

  private static func boolean(_ value: Any?) -> Bool? {
    guard let number = value as? NSNumber, CFGetTypeID(number) == CFBooleanGetTypeID() else { return nil }
    return number.boolValue
  }
}
