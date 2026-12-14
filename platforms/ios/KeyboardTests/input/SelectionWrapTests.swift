import ObjectiveC
import UIKit
import XCTest

/// 选中文字后按成对标点键：用这一对把选中的文字包住，而不是让这一个标点顶掉选区（表达页「标点」组的「引号包裹选中文字」「括号包裹选中文字」）。
@MainActor
final class SelectionWrapTests: XCTestCase {
  /// 编辑器里的一段文字和一个选区；插入按编辑器的规矩替换选区。
  private final class Document: NSObject, UITextDocumentProxy {
    var text: String
    var selection: String?
    init(text: String, selection: String? = nil) {
      self.text = text
      self.selection = selection
    }
    var documentIdentifier = UUID()
    var documentInputMode: UITextInputMode? { nil }
    var hasText: Bool { !text.isEmpty }
    var documentContextBeforeInput: String? {
      guard let selection, let range = text.range(of: selection) else { return text }
      return String(text[..<range.lowerBound])
    }
    var documentContextAfterInput: String? {
      guard let selection, let range = text.range(of: selection) else { return "" }
      return String(text[range.upperBound...])
    }
    var selectedText: String? { selection }
    func insertText(_ inserted: String) {
      if let selection, !selection.isEmpty, let range = text.range(of: selection) {
        text.replaceSubrange(range, with: inserted)
      } else {
        text += inserted
      }
      selection = nil
    }
    func deleteBackward() {
      if selection != nil {
        selection = nil
      } else if !text.isEmpty {
        text.removeLast()
      }
    }
    func setMarkedText(_ text: String, selectedRange: NSRange) {}
    func unmarkText() {}
    func adjustTextPosition(byCharacterOffset offset: Int) {}
  }

  /// 引号的两组字：ASCII 键按引号样式取，键面和符号面板上的中文前引号按它自己那一组取。
  func testQuotesFollowTheQuoteStyle() {
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "\"", cornerQuotes: false, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "“", closing: "”"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "\"", cornerQuotes: true, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "『", closing: "』"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "'", cornerQuotes: false, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "‘", closing: "’"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "'", cornerQuotes: true, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "「", closing: "」"))
    // 契约里 `{` 固定出「」，不随样式换组。
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "{", cornerQuotes: false, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "「", closing: "」"))
    // 用户在键面上点的是这个字，所以字面前引号不随当前样式换组。
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "“", cornerQuotes: true, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "“", closing: "”"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "‘", cornerQuotes: true, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "‘", closing: "’"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "「", cornerQuotes: false, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "「", closing: "」"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "『", cornerQuotes: false, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "『", closing: "』"))
    for input in ["\"", "'", "{", "“", "‘", "「", "『"] {
      XCTAssertEqual(SelectionWrapPolicy.pair(for: input, cornerQuotes: false, hollowBrackets: false)?.group,
                     .quotes, input)
    }
  }

  /// 括号：`(` 出全角圆括号，`[` 按方头括号样式出，键面上的前括号按字面取；书名号不在内。
  func testBracketsFollowTheBracketStyle() {
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "(", cornerQuotes: false, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "（", closing: "）"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "[", cornerQuotes: false, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "【", closing: "】"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "[", cornerQuotes: false, hollowBrackets: true)?.pair,
                   SelectionWrapPolicy.Pair(opening: "〖", closing: "〗"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "（", cornerQuotes: false, hollowBrackets: true)?.pair,
                   SelectionWrapPolicy.Pair(opening: "（", closing: "）"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "【", cornerQuotes: false, hollowBrackets: true)?.pair,
                   SelectionWrapPolicy.Pair(opening: "【", closing: "】"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "〖", cornerQuotes: false, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "〖", closing: "〗"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "〔", cornerQuotes: false, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "〔", closing: "〕"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "［", cornerQuotes: false, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "［", closing: "］"))
    XCTAssertEqual(SelectionWrapPolicy.pair(for: "｛", cornerQuotes: false, hollowBrackets: false)?.pair,
                   SelectionWrapPolicy.Pair(opening: "｛", closing: "｝"))
    for input in ["(", "[", "（", "【", "〖", "〔", "［", "｛"] {
      XCTAssertEqual(SelectionWrapPolicy.pair(for: input, cornerQuotes: false, hollowBrackets: false)?.group,
                     .brackets, input)
    }
    // 书名号的嵌套由 Engine 维护，这里不包；后半个、顿号、句号也不是「前半个」。
    for input in ["《", "〈", "》", ")", "]", "）", "。", ",", "a", ""] {
      XCTAssertNil(SelectionWrapPolicy.pair(for: input, cornerQuotes: false, hollowBrackets: false), input)
    }
  }

  /// 包住选区的整段文字：管这一类的开关关着、没有选区、按下的不是成对标点时不包。
  func testWrappedTextKeepsTheSelectionIntact() {
    let on: [String: Any] = ["quote_wrap_selection": true, "bracket_wrap_selection": true]
    XCTAssertEqual(SelectionWrapPolicy.wrapped("文字", input: "\"", cornerQuotes: false, hollowBrackets: false,
                                               preferences: on), "“文字”")
    XCTAssertEqual(SelectionWrapPolicy.wrapped("文字", input: "'", cornerQuotes: true, hollowBrackets: false,
                                               preferences: on), "「文字」")
    XCTAssertEqual(SelectionWrapPolicy.wrapped("a b", input: "『", cornerQuotes: false, hollowBrackets: false,
                                               preferences: on), "『a b』")
    XCTAssertEqual(SelectionWrapPolicy.wrapped("文字", input: "(", cornerQuotes: false, hollowBrackets: false,
                                               preferences: on), "（文字）")
    XCTAssertEqual(SelectionWrapPolicy.wrapped("文字", input: "[", cornerQuotes: false, hollowBrackets: true,
                                               preferences: on), "〖文字〗")
    // 两个开关各管一类：关掉引号那一项，引号不包、括号照包；反之亦然。
    let quotesOff: [String: Any] = ["quote_wrap_selection": false, "bracket_wrap_selection": true]
    XCTAssertNil(SelectionWrapPolicy.wrapped("文字", input: "\"", cornerQuotes: false, hollowBrackets: false,
                                             preferences: quotesOff))
    XCTAssertEqual(SelectionWrapPolicy.wrapped("文字", input: "(", cornerQuotes: false, hollowBrackets: false,
                                               preferences: quotesOff), "（文字）")
    let bracketsOff: [String: Any] = ["quote_wrap_selection": true, "bracket_wrap_selection": false]
    XCTAssertNil(SelectionWrapPolicy.wrapped("文字", input: "(", cornerQuotes: false, hollowBrackets: false,
                                             preferences: bracketsOff))
    XCTAssertEqual(SelectionWrapPolicy.wrapped("文字", input: "\"", cornerQuotes: false, hollowBrackets: false,
                                               preferences: bracketsOff), "“文字”")
    XCTAssertNil(SelectionWrapPolicy.wrapped("", input: "\"", cornerQuotes: false, hollowBrackets: false,
                                             preferences: on))
    XCTAssertNil(SelectionWrapPolicy.wrapped("文字", input: "。", cornerQuotes: false, hollowBrackets: false,
                                             preferences: on))
  }

  /// 设置页两个「?」里列的符号就是这里列的这一串，逐字对应：表里少了哪一个，说明里那一串就有一项点下去不包。
  func testTheMarksTheSettingsTipsAdvertiseAreAllWrapped() {
    let quoted = ["“", "‘", "「", "『", "\"", "'", "{"]
    let bracketed = ["（", "【", "〖", "〔", "［", "｛", "(", "["]
    for input in quoted {
      XCTAssertEqual(SelectionWrapPolicy.pair(for: input, cornerQuotes: false, hollowBrackets: false)?.group,
                     .quotes, input)
    }
    for input in bracketed {
      XCTAssertEqual(SelectionWrapPolicy.pair(for: input, cornerQuotes: false, hollowBrackets: false)?.group,
                     .brackets, input)
    }
    // 说明里写明的例外：书名号不包。
    XCTAssertNil(SelectionWrapPolicy.pair(for: "《", cornerQuotes: false, hollowBrackets: false))
  }

  /// 共享文档里的两个开关缺键都按开读，与设置页显示的缺省一致。
  func testTheSwitchesDefaultOn() {
    XCTAssertEqual(SelectionWrapPolicy.quoteKey, "quote_wrap_selection")
    XCTAssertEqual(SelectionWrapPolicy.bracketKey, "bracket_wrap_selection")
    XCTAssertTrue(SelectionWrapPolicy.enabled(.quotes, in: nil))
    XCTAssertTrue(SelectionWrapPolicy.enabled(.brackets, in: nil))
    XCTAssertTrue(SelectionWrapPolicy.enabled(.quotes, in: [:]))
    XCTAssertTrue(SelectionWrapPolicy.enabled(.quotes, in: ["quote_wrap_selection": true]))
    XCTAssertFalse(SelectionWrapPolicy.enabled(.quotes, in: ["quote_wrap_selection": false]))
    // 一个键不影响另一个。
    XCTAssertTrue(SelectionWrapPolicy.enabled(.brackets, in: ["quote_wrap_selection": false]))
    XCTAssertFalse(SelectionWrapPolicy.enabled(.brackets, in: ["bracket_wrap_selection": false]))
  }

  /// 选中「文字」再按引号键：选区被一对引号包住，光标留在后引号之后。
  func testTheQuoteKeyWrapsTheSelectedText() throws {
    let document = Document(text: "这是一段文字。", selection: "文字")
    try attach(document)
    let controller = makeController()
    XCTAssertTrue(controller.wrapSelectionInPair("\""))
    XCTAssertEqual(document.text, "这是一段“文字”。")
    XCTAssertNil(document.selectedText)
    // 包完之后整段都在，没有被拆成两半写。
    XCTAssertEqual(document.documentContextBeforeInput, "这是一段“文字”。")
  }

  /// 选中「文字」再按括号键：用一对括号包住。
  func testTheBracketKeyWrapsTheSelectedText() throws {
    let document = Document(text: "这是一段文字。", selection: "文字")
    try attach(document)
    let controller = makeController()
    XCTAssertTrue(controller.wrapSelectionInPair("("))
    XCTAssertEqual(document.text, "这是一段（文字）。")
    XCTAssertNil(document.selectedText)
  }

  /// 键面和符号面板上的中文标点是字面插入的，选中文字时同样包住。
  func testLiteralOpeningMarksWrapToo() throws {
    for (input, expected) in [("“", "这是一段“文字”。"), ("「", "这是一段「文字」。"),
                              ("（", "这是一段（文字）。"), ("【", "这是一段【文字】。")] {
      let document = Document(text: "这是一段文字。", selection: "文字")
      try attach(document)
      let controller = makeController()
      XCTAssertTrue(controller.wrapSelectionInPair(input), input)
      XCTAssertEqual(document.text, expected, input)
    }
  }

  /// 没有选区时不包：标点照原来的路走（这里只验证包这一步不接，上屏由标点路由做）。
  func testNoSelectionLeavesTheKeyToThePunctuationRoute() throws {
    let document = Document(text: "这是一段")
    try attach(document)
    let controller = makeController()
    XCTAssertFalse(controller.wrapSelectionInPair("\""))
    XCTAssertFalse(controller.wrapSelectionInPair("("))
    XCTAssertEqual(document.text, "这是一段")
  }

  /// 日语方案下 `[` 出「」、`{` 出『』（归引号开关）、`(` 出（）（归括号开关），`"` `'` 保持 ASCII 不包；字面前标点仍按字面取。
  func testJapaneseMappingMatchesJapaneseSymbolFaces() {
    let bracket = SelectionWrapPolicy.pair(for: "[", cornerQuotes: false, hollowBrackets: false, japanese: true)
    XCTAssertEqual(bracket?.pair, SelectionWrapPolicy.Pair(opening: "「", closing: "」"))
    XCTAssertEqual(bracket?.group, .quotes)
    let brace = SelectionWrapPolicy.pair(for: "{", cornerQuotes: false, hollowBrackets: false, japanese: true)
    XCTAssertEqual(brace?.pair, SelectionWrapPolicy.Pair(opening: "『", closing: "』"))
    XCTAssertEqual(brace?.group, .quotes)
    let paren = SelectionWrapPolicy.pair(for: "(", cornerQuotes: false, hollowBrackets: false, japanese: true)
    XCTAssertEqual(paren?.pair, SelectionWrapPolicy.Pair(opening: "（", closing: "）"))
    XCTAssertEqual(paren?.group, .brackets)
    XCTAssertNil(SelectionWrapPolicy.pair(for: "\"", cornerQuotes: false, hollowBrackets: false, japanese: true))
    XCTAssertNil(SelectionWrapPolicy.pair(for: "'", cornerQuotes: false, hollowBrackets: false, japanese: true))
    // 日语方案下 `[` 归引号开关，关掉引号开关就不包。
    let quotesOff: [String: Any] = ["quote_wrap_selection": false, "bracket_wrap_selection": true]
    XCTAssertNil(SelectionWrapPolicy.wrapped("テスト", input: "[", cornerQuotes: false, hollowBrackets: false,
                                             japanese: true, preferences: quotesOff))
    XCTAssertEqual(SelectionWrapPolicy.wrapped("テスト", input: "(", cornerQuotes: false, hollowBrackets: false,
                                               japanese: true, preferences: quotesOff), "（テスト）")
  }

  /// 关闭 ASCII 键映射时（符号面板「英文」分页、英文标点模式等），ASCII 引号/括号不包，字面中文前标点仍照常包。
  func testLiteralOnlyModeSkipsAsciiKeys() {
    for ascii in ["\"", "'", "{", "(", "["] {
      XCTAssertNil(SelectionWrapPolicy.pair(for: ascii, cornerQuotes: false, hollowBrackets: false,
                                            allowAsciiKeys: false), ascii)
    }
    for literal in ["“", "‘", "「", "『", "（", "【", "〖", "〔", "［", "｛"] {
      XCTAssertNotNil(SelectionWrapPolicy.pair(for: literal, cornerQuotes: false, hollowBrackets: false,
                                               allowAsciiKeys: false), literal)
    }
  }

  /// ASCII 键路由门禁：本地模式、韩/越/藏等 ASCII 方案、英文标点模式以及中文模式下设为保留英文的键一律不包；日语方案不看中文的保留英文清单。
  func testAllowsAsciiKeyGate() {
    XCTAssertTrue(SelectionWrapPolicy.allowsAsciiKey("\"", localMode: false, asciiPunctuationScheme: false,
                                                     chinesePunctuation: true, japanese: false, preserveEnglish: ""))
    XCTAssertFalse(SelectionWrapPolicy.allowsAsciiKey("\"", localMode: true, asciiPunctuationScheme: false,
                                                      chinesePunctuation: true, japanese: false, preserveEnglish: ""))
    XCTAssertFalse(SelectionWrapPolicy.allowsAsciiKey("\"", localMode: false, asciiPunctuationScheme: true,
                                                      chinesePunctuation: true, japanese: false, preserveEnglish: ""))
    XCTAssertFalse(SelectionWrapPolicy.allowsAsciiKey("\"", localMode: false, asciiPunctuationScheme: false,
                                                      chinesePunctuation: false, japanese: false, preserveEnglish: ""))
    XCTAssertFalse(SelectionWrapPolicy.allowsAsciiKey("\"", localMode: false, asciiPunctuationScheme: false,
                                                      chinesePunctuation: true, japanese: false, preserveEnglish: "\"("))
    XCTAssertTrue(SelectionWrapPolicy.allowsAsciiKey("[", localMode: false, asciiPunctuationScheme: false,
                                                     chinesePunctuation: true, japanese: false, preserveEnglish: "\"("))
    // 日语方案不套用中文的保留英文清单。
    XCTAssertTrue(SelectionWrapPolicy.allowsAsciiKey("[", localMode: false, asciiPunctuationScheme: false,
                                                     chinesePunctuation: true, japanese: true, preserveEnglish: "["))
  }

  /// 控制器上带 japanese 与 allowAsciiKeys 参数时的真实写回行为。
  func testControllerRespectsJapaneseAndLiteralOnlyFlags() throws {
    let jpDoc = Document(text: "これはテスト。", selection: "テスト")
    try attach(jpDoc)
    let jpController = makeController()
    XCTAssertTrue(jpController.wrapSelectionInPair("[", japanese: true))
    XCTAssertEqual(jpDoc.text, "これは「テスト」。")

    let asciiDoc = Document(text: "hello world", selection: "world")
    try attach(asciiDoc)
    let asciiController = makeController()
    XCTAssertFalse(asciiController.wrapSelectionInPair("\"", allowAsciiKeys: false))
    XCTAssertEqual(asciiDoc.text, "hello world")
  }

  /// 选中的文字旁按的不是成对标点、或者按的是后半个时不动它，选区留给那一个标点替换。
  func testOnlyOpeningMarksWrap() throws {
    let document = Document(text: "这是一段文字。", selection: "文字")
    try attach(document)
    let controller = makeController()
    for other in [",", "。", ")", "]", "《"] {
      XCTAssertFalse(controller.wrapSelectionInPair(other), other)
    }
    XCTAssertEqual(document.text, "这是一段文字。")
  }

  private func makeController() -> KeyboardViewController {
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight)
    controller.viewWillAppear(false)
    return controller
  }

  /// 把键盘的 `textDocumentProxy` 换成 `document`，用例结束时恢复 UIKit 的实现（与 BackspaceSwipeGestureTests 相同的注入方式）。
  private func attach(_ document: Document) throws {
    let selector = #selector(getter: UIInputViewController.textDocumentProxy)
    let inherited = try XCTUnwrap(class_getInstanceMethod(UIInputViewController.self, selector))
    let original = method_getImplementation(inherited)
    let block: @convention(block) (AnyObject) -> AnyObject = { _ in document }
    let replacement = imp_implementationWithBlock(block)
    if !class_addMethod(KeyboardViewController.self, selector, replacement, method_getTypeEncoding(inherited)) {
      method_setImplementation(try XCTUnwrap(class_getInstanceMethod(KeyboardViewController.self, selector)), replacement)
    }
    addTeardownBlock {
      if let own = class_getInstanceMethod(KeyboardViewController.self, selector) { method_setImplementation(own, original) }
      imp_removeBlock(replacement)
    }
  }
}
