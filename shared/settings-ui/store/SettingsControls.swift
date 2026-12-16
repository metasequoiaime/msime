import Foundation

/// 偏好文档里原生设置页用到的键，嵌套键用 `.` 连接，与 `crates/client-core/src/preferences/controls.rs` 的常量相同。
enum SettingsKey {
  /// 「反引号后按部件拼音筛选」（#11804）：只在 `quanpin_helpcode` 里读，与辅助码开关和码表无关。
  static let componentFilterBacktick = "quanpin_helpcode.component_filter_backtick"
  static let candidateCorrectionDisplay = "candidate_correction_display"
  /// 「单按 Shift 切到英文后输出大写」（#11846）：只有 macOS 宿主读，单按 Shift 切换中英文关掉时不可用。
  static let shiftTapUppercaseEnglish = "keybindings.shift_tap_uppercase_english"
  static let shiftTapSelectCandidates = "keybindings.shift_tap_select_candidates"
  /// 「长按左 Option 打开水杉表情面板」（#11859）：只有 macOS 宿主读，出厂关。
  static let symbolPanelLeftOptionHold = "keybindings.symbol_panel_left_option_hold"
  /// 「保留英文的标点」（#11890）：一组在中文标点下照样输出英文标点的键，全部取消时删掉这个键。
  static let preserveEnglishPunctuation = "preserve_english_punctuation"
  /// 「自动下载更新」（#11681）：设置应用的 Sparkle 在设置窗口开着时每天检查并在后台下载，关闭时删掉这个键。
  static let updateAutoDownload = "update_auto_download"
  /// 「选中文字造词」的快捷键（#11949）：组合键写法，必须带 Control、Option 或 Command；出厂不绑定，清除时删掉这个键。
  static let addSelectedWord = "keybindings.add_selected_word"
  /// 「打开云剪贴板」快捷键（#11677）：只有 macOS 宿主读，缺省不绑定，清除时删掉这个键。
  static let openCloudClipboard = "keybindings.open_cloud_clipboard"
  static let openLocalClipboard = "keybindings.open_local_clipboard"
  static let quanpinAutocorrectNeighbor = "quanpin.autocorrect_neighbor"
  static let quanpinAutocorrectTransposition = "quanpin.autocorrect_transposition"
  static let quanpinAutocorrectMissing = "quanpin.autocorrect_missing"
  static let quanpinAutocorrectExtra = "quanpin.autocorrect_extra"
  static let quanpinAutocorrect = [quanpinAutocorrectNeighbor, quanpinAutocorrectTransposition,
                                   quanpinAutocorrectMissing, quanpinAutocorrectExtra]
}

/// `msime_client_settings_controls` 的结果：每一行出不出现（`offered`）、出现时能不能改（`enabled`），以及「保留英文的标点」可选的 21 个键。规则只在 Rust 里写一份，这里照着画，不按平台、版本或其他偏好自己判断。
struct SettingsControls: Decodable, Equatable {
  struct Control: Decodable, Equatable {
    let key: String
    let offered: Bool
    /// 为假时只禁用控件本身，标题旁的「?」照样能点开。
    let enabled: Bool
    /// 只有 Rust 提供了共享回退值的开关才有这一项。
    let effectiveValue: Bool?

    private enum CodingKeys: String, CodingKey {
      case key, offered, enabled
      case effectiveValue = "effective_value"
    }
  }

  /// 「保留英文的标点」里的一个键，按标点契约 `preserveEnglish` 段的顺序。
  struct PreservableKey: Decodable, Equatable, Identifiable {
    /// 写进 `preserve_english_punctuation` 的值。
    let key: String
    /// 保留英文时上屏的字。
    let ascii: String
    /// 不保留时它在中文标点下出的字。
    let chinese: String
    var id: String { key }
  }

  /// 算规则时读到的偏好修订号。
  let revision: UInt64
  let controls: [Control]
  let preserveEnglishKeys: [PreservableKey]

  private enum CodingKeys: String, CodingKey {
    case revision, controls
    case preserveEnglishKeys = "preserve_english_keys"
  }

  static func decode(_ data: Data) -> SettingsControls? { try? JSONDecoder().decode(SettingsControls.self, from: data) }

  /// `key` 那一行的状态；Rust 没给这个键时为 nil，按不出现处理。
  func control(_ key: String) -> Control? { controls.first { $0.key == key } }

  func offers(_ key: String) -> Bool { control(key)?.offered == true }

  /// 在 `current` 上打开或关掉 `key`，结果按契约顺序排、去掉不认识的键；为空时调用方删掉这个偏好。
  func preservedEnglish(_ current: [String], setting key: String, to on: Bool) -> [String] {
    var chosen = Set(current)
    if on { chosen.insert(key) } else { chosen.remove(key) }
    return preserveEnglishKeys.map(\.key).filter(chosen.contains)
  }
}
