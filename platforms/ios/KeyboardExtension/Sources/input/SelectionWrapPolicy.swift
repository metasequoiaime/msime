import Foundation

/// 选中文字后按成对标点键：用这一对把选中的文字包住，而不是让这一个标点顶掉选区（表达页「标点」组的「引号包裹选中文字」「括号包裹选中文字」）。
///
/// 只有「按一次键就能决定前后两半」的标点在这里：
/// - 引号：`"` `'` 按引号样式（`quote_style`）出前后半个，与成对标点补全同一组字；`{` 在契约里固定出 `「」`，
///   键面和符号面板上画着的前引号按它自己那一组取。
/// - 括号：`(` 出 `（）`；`[` 按方头括号样式（`bracket_style`）出 `【】` 或 `〖〗`；键面和符号面板上的前括号按字面取。
///
/// 书名号 `《》` `〈〉` 不在这里：它们的嵌套层数由 Engine 维护（外层 `《》`、内层 `〈〉`），绕过 Engine 写一对
/// 就分不清此刻该用哪一组，所以选区内按 `《` 仍只出一个书名号。
enum SelectionWrapPolicy {
  /// 共享文档里的两个开关，分别管引号和括号。
  static let quoteKey = "quote_wrap_selection"
  static let bracketKey = "bracket_wrap_selection"

  /// 一对标点的前后两半。
  struct Pair: Equatable {
    let opening: String
    let closing: String
  }

  /// 管这一对的是哪个开关。
  enum Group: Equatable {
    case quotes
    case brackets

    var preferenceKey: String {
      switch self {
      case .quotes: return SelectionWrapPolicy.quoteKey
      case .brackets: return SelectionWrapPolicy.bracketKey
      }
    }
  }

  /// 按键给出的一对，以及管它的开关；不是这两类标点时 nil。
  ///
  /// - `japanese`：日语方案下 `[` 出 `「」`、`{` 出 `『』`、`(` 出 `（）`，`"` `'` 保持 ASCII 不包（与 `KeyboardViewController.japaneseSymbolFaces` 逐字一致）。
  /// - `allowAsciiKeys`：ASCII 键（`" ' { ( [`）是否按中文/日文标点映射包住选区；关闭时只认键面与符号面板上的字面前标点（`“ ‘ 「 『 （ 【 〖 〔 ［ ｛`），
  ///   免得在英文标点模式、本地模式、韩/越/藏 ASCII 方案或符号面板「英文」分页下把 ASCII 键包成中文标点。
  static func pair(for input: String, cornerQuotes: Bool, hollowBrackets: Bool,
                   japanese: Bool = false, allowAsciiKeys: Bool = true) -> (pair: Pair, group: Group)? {
    switch input {
    // 键面与符号面板上画着的前引号：用户点的是这个字，不随当前样式或语言换组。
    case "“": return (Pair(opening: "“", closing: "”"), .quotes)
    case "‘": return (Pair(opening: "‘", closing: "’"), .quotes)
    case "「": return (Pair(opening: "「", closing: "」"), .quotes)
    case "『": return (Pair(opening: "『", closing: "』"), .quotes)
    // 键面与符号面板上的前括号，同样按字面取。
    case "（": return (Pair(opening: "（", closing: "）"), .brackets)
    case "【": return (Pair(opening: "【", closing: "】"), .brackets)
    case "〖": return (Pair(opening: "〖", closing: "〗"), .brackets)
    case "〔": return (Pair(opening: "〔", closing: "〕"), .brackets)
    case "［": return (Pair(opening: "［", closing: "］"), .brackets)
    case "｛": return (Pair(opening: "｛", closing: "｝"), .brackets)
    default: break
    }
    guard allowAsciiKeys else { return nil }
    if japanese {
      switch input {
      case "[": return (Pair(opening: "「", closing: "」"), .quotes)
      case "{": return (Pair(opening: "『", closing: "』"), .quotes)
      case "(": return (Pair(opening: "（", closing: "）"), .brackets)
      default: return nil
      }
    }
    switch input {
    case "\"":
      return (cornerQuotes ? Pair(opening: "『", closing: "』") : Pair(opening: "“", closing: "”"), .quotes)
    case "'":
      return (cornerQuotes ? Pair(opening: "「", closing: "」") : Pair(opening: "‘", closing: "’"), .quotes)
    // 契约里 `{` 固定出「」，不随引号样式换组。
    case "{":
      return (Pair(opening: "「", closing: "」"), .quotes)
    case "(":
      return (Pair(opening: "（", closing: "）"), .brackets)
    case "[":
      return (hollowBrackets ? Pair(opening: "〖", closing: "〗") : Pair(opening: "【", closing: "】"), .brackets)
    default: return nil
    }
  }

  /// ASCII 键（`" ' { ( [`）在当前路由下是否允许按中文/日文标点包住选区：
  /// 本地模式、韩/越/藏等 ASCII 方案、英文标点模式一律不包；中文模式下设为保留英文的键也不包，日语方案不看中文的保留英文清单。
  static func allowsAsciiKey(_ input: String, localMode: Bool, asciiPunctuationScheme: Bool,
                             chinesePunctuation: Bool, japanese: Bool,
                             preserveEnglish: String) -> Bool {
    guard !localMode, !asciiPunctuationScheme, chinesePunctuation else { return false }
    return japanese || !preserveEnglish.contains(where: { String($0) == input })
  }

  /// 这一类的开关是否打开。缺键按开读，与设置页显示的缺省一致。
  static func enabled(_ group: Group, in preferences: [String: Any]?) -> Bool {
    preferences?[group.preferenceKey] as? Bool ?? true
  }

  /// 包住选区的整段文字。选区为空、按下的不是这两类标点、或管它的开关关着时返回 nil，调用方按原来的路走：
  /// 这一个标点替换掉选区。
  static func wrapped(_ selection: String, input: String, cornerQuotes: Bool, hollowBrackets: Bool,
                      japanese: Bool = false, allowAsciiKeys: Bool = true,
                      preferences: [String: Any]?) -> String? {
    guard !selection.isEmpty,
          let match = pair(for: input, cornerQuotes: cornerQuotes, hollowBrackets: hollowBrackets,
                           japanese: japanese, allowAsciiKeys: allowAsciiKeys),
          enabled(match.group, in: preferences) else { return nil }
    return match.pair.opening + selection + match.pair.closing
  }
}
