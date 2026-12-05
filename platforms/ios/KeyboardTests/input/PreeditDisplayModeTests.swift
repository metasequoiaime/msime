import XCTest
import UIKit

/// 「编码显示」：内嵌模式把编码以标记文本写进输入框、候选栏左边不画；编码栏模式把编码画在候选行上面单独一行、输入框里不写标记文本。
///
/// 两种模式的切换靠 `synchronizePreeditDisplayPreference`：这一项在 App Group 里，设置页改完、键盘下一次出现（或空闲维护）时才重排读音行，组字中不动布局。
@MainActor
final class PreeditDisplayModeTests: XCTestCase {
  private var savedScheme: ChineseInputScheme?
  private var savedMode: PreeditDisplayPreference.Mode?

  override func setUp() {
    super.setUp()
    enableAllInputSchemes()
    savedScheme = InputSchemePreference.scheme
    savedMode = PreeditDisplayPreference.mode
    PreeditDisplayPreference.mode = .inline
  }

  override func tearDown() {
    if let savedScheme { InputSchemePreference.scheme = savedScheme }
    if let savedMode { PreeditDisplayPreference.mode = savedMode }
    super.tearDown()
  }

  private func keyboard(_ scheme: ChineseInputScheme) -> KeyboardViewController {
    InputSchemePreference.scheme = scheme
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight)
    controller.viewWillAppear(false)
    controller.view.layoutIfNeeded()
    addTeardownBlock { controller.viewDidDisappear(false) }
    return controller
  }

  private func descendants(_ view: UIView) -> [UIView] { [view] + view.subviews.flatMap { descendants($0) } }

  private func view(_ identifier: String, in controller: KeyboardViewController) throws -> UIView {
    try XCTUnwrap(descendants(controller.view).first { $0.accessibilityIdentifier == identifier }, identifier)
  }

  private func tap(_ predicate: (UIView) -> Bool, in controller: KeyboardViewController) throws {
    try XCTUnwrap(descendants(controller.view).first(where: predicate) as? UIButton).sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
  }

  private func type(_ letters: [String], in controller: KeyboardViewController) throws {
    for letter in letters { try tap({ $0.accessibilityLabel == "字母 \(letter)" }, in: controller) }
  }

  /// 顶栏高度，以及候选条上第一个词块横坐标（换算到 `candidateStrip` 的坐标）。
  private func stripGeometry(_ controller: KeyboardViewController) throws -> (height: CGFloat, chipX: CGFloat) {
    let strip = try view("candidateStrip", in: controller)
    let chip = try view("candidate-1", in: controller)
    return (strip.bounds.height, chip.convert(chip.bounds, to: strip).minX)
  }

  private func stripHeight(_ controller: KeyboardViewController) throws -> CGFloat {
    try view("candidateStrip", in: controller).bounds.height
  }

  func testInlineModeMarksTheFieldAndStartsTheCandidatesFromTheLeadingEdge() throws {
    PreeditDisplayPreference.mode = .inline
    let controller = keyboard(.quanpin)
    try type(["N", "I", "H", "A", "O"], in: controller)

    XCTAssertEqual(controller.inlineMarkedText.replacingOccurrences(of: "'", with: ""), "nihao", "内嵌模式把编码写进输入框")
    let preedit = try XCTUnwrap(try view("preeditButton", in: controller) as? UIButton)
    XCTAssertEqual(preedit.configuration?.title ?? "", "", "读音并入候选行时不重复画拼写")

    XCTAssertLessThan(try stripGeometry(controller).chipX, 20, "编码已在输入框里，候选从行首开始")
  }

  func testBarModePutsTheSpellingOnItsOwnRowAndLeavesTheFieldUnmarked() throws {
    PreeditDisplayPreference.mode = .bar
    let controller = keyboard(.quanpin)
    try type(["N", "I", "H", "A", "O"], in: controller)

    XCTAssertEqual(controller.inlineMarkedText, "", "编码栏模式不在输入框里标记")
    let preedit = try XCTUnwrap(try view("preeditButton", in: controller) as? UIButton)
    XCTAssertEqual(preedit.configuration?.title?.replacingOccurrences(of: "'", with: ""), "nihao", "编码画在读音行上")
    XCTAssertFalse(preedit.isHidden, "编码栏模式保留这一行")

    XCTAssertLessThan(try stripGeometry(controller).chipX, 20, "候选从行首开始")
  }

  /// 编码栏比内嵌多占一行读音：开释义时顶栏 42 → 56，关释义时 42 → 52（内嵌的 38 被工具栏下限抬到 42）。
  func testBarModeMakesTheTopRowOneReadingRowTaller() throws {
    PreeditDisplayPreference.mode = .inline
    let inline = try stripHeight(keyboard(.quanpin))
    PreeditDisplayPreference.mode = .bar
    let bar = try stripHeight(keyboard(.quanpin))
    let extra = bar - inline
    XCTAssertGreaterThanOrEqual(extra, 10, "编码栏多一整行读音：\(inline) → \(bar)")
    XCTAssertLessThanOrEqual(extra, 14, "编码栏多一整行读音：\(inline) → \(bar)")
  }

  /// 全拼 14 键、18 键本来就画读音行，这一项不改变它们。
  func testFourteenKeyKeepsItsReadingRowInBothModes() throws {
    for mode in PreeditDisplayPreference.Mode.allCases {
      PreeditDisplayPreference.mode = mode
      let controller = keyboard(.fourteenKey)
      let preedit = try XCTUnwrap(try view("preeditButton", in: controller) as? UIButton)
      XCTAssertFalse(preedit.isHidden, "\(mode) 下 14 键仍保留读音行")
      XCTAssertEqual(controller.inlineMarkedText, "", "\(mode) 下 14 键不写输入框")
    }
  }

  /// 在设置页改成编码栏模式之后，键盘下一次出现（这里直接驱动那次重排）就把读音行摆上去。
  func testChangingTheModeWhileHiddenRearrangesTheNextAppearance() throws {
    PreeditDisplayPreference.mode = .inline
    let controller = keyboard(.quanpin)
    let inline = try stripHeight(controller)

    PreeditDisplayPreference.mode = .bar
    controller.synchronizePreeditDisplayPreference()
    controller.view.layoutIfNeeded()

    let bar = try stripHeight(controller)
    XCTAssertGreaterThan(bar, inline, "下一次出现后顶栏为编码栏高一行")
  }

  /// 文档里存了认不出的值（或者从来没写过）时按内嵌模式读，老用户升级后行为不变。
  func testUnknownStoredValueFallsBackToInlineMode() {
    PreeditDisplayPreference.defaults.set("readingRow", forKey: PreeditDisplayPreference.key)
    addTeardownBlock { PreeditDisplayPreference.defaults.removeObject(forKey: PreeditDisplayPreference.key) }
    XCTAssertEqual(PreeditDisplayPreference.mode, .inline)
  }
}
