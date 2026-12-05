import Foundation

/// 编码显示：正在拼写的编码画在哪里。
///
/// 内嵌模式（缺省）与 Apple 自带中文键盘、Gboard 一样，把编码以 marked text 写进输入框，候选栏左边不画编码、候选从行首开始；
/// 编码栏模式把编码画在候选行上面单独一行，与全拼 14 键、18 键的读音行相同，输入框里不再写标记文本。
///
/// 只作用于编码只是「等待转换的拼写」的方案：拼音、双拼、九键、粤拼、五笔、日语假名、笔画字形。全拼 14 键、18 键本来就有读音行，这一项不改变它们；
/// 韩语、注音、越南语、藏文写进输入框的就是正文，也不看这一项。
enum PreeditDisplayPreference {
  static let key = "candidate.preeditDisplay"

  enum Mode: String, CaseIterable {
    /// 编码以 marked text 写进输入框，候选栏不画读音。
    case inline
    /// 编码画在候选行上面的读音行，输入框里不写标记文本。
    case bar
  }

  static let options: [(mode: Mode, title: String)] = [(.inline, "内嵌模式"), (.bar, "编码栏模式")]

  /// 没有任何存值时用的模式：内嵌，与引入这一项之前的 iOS 行为相同。
  static let fallbackMode: Mode = .inline

  static var defaults: UserDefaults {
    InputSchemePreference.appGroupDefaults
  }

  static var mode: Mode {
    get { Mode(rawValue: defaults.string(forKey: key) ?? "") ?? fallbackMode }
    set { defaults.set(newValue.rawValue, forKey: key) }
  }
}
