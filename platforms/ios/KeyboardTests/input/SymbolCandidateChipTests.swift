import UIKit
import XCTest

/// 符号混输的行（打「立方米」出的「㎥」「m³」，来源是 emoji）永远没有释义，候选条上的词块只按符号本身取宽，不因为释义开着就留出一栏（候选栏的三分之一）。鸿蒙曾经一律留一栏，一屏只剩三个候选、符号后面空出一大段。
@MainActor
final class SymbolCandidateChipTests: XCTestCase {
  override func setUp() {
    super.setUp()
    enableAllInputSchemes()
  }

  private func ancestor<T: UIView>(_ type: T.Type, of view: UIView?) -> T? {
    var current = view?.superview
    while let node = current {
      if let match = node as? T { return match }
      current = node.superview
    }
    return nil
  }

  private func descendants(_ view: UIView) -> [UIView] { [view] + view.subviews.flatMap(descendants) }

  /// 候选条上此刻可见的词块。候选不是按完键的那一拍就有的：皮肤配色在后台解析完才交给候选条，
  /// 连按几个数字时也会分几帧来，所以取词块前要等，只 `layoutIfNeeded()` 一次不够。
  private func visibleChips(in controller: KeyboardViewController) -> [KeyboardKeyButton] {
    descendants(controller.view).compactMap { $0 as? KeyboardKeyButton }
      .filter { ($0.accessibilityIdentifier ?? "").hasPrefix("candidate-") && !$0.isHidden }
  }

  private func button(_ identifier: String, in controller: KeyboardViewController) throws -> UIButton {
    try XCTUnwrap(descendants(controller.view).first { $0.accessibilityIdentifier == identifier } as? UIButton,
                  "No button with accessibility identifier \(identifier).")
  }

  func testSymbolRowsStayAsNarrowAsTheirSymbolWithGlossesOn() throws {
    let previous = InputSchemePreference.scheme
    defer { InputSchemePreference.scheme = previous }
    setCandidateGloss(true)
    // 九键的 54 3264 64 是 li fang mi，7464 3264 64 是 ping fang mi。
    for (digits, word, symbols) in [("54326464", "立方米", ["㎥", "m³"]), ("7464326464", "平方米", ["㎡", "m²"])] {
      InputSchemePreference.scheme = .nineKey
      let controller = KeyboardViewController()
      controller.loadViewIfNeeded()
      controller.view.frame = CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight)
      controller.viewWillAppear(false)
      for digit in digits { try button("nineKey\(digit)", in: controller).sendActions(for: .primaryActionTriggered) }
      controller.view.layoutIfNeeded()
      let chips = descendants(controller.view).compactMap { $0 as? KeyboardKeyButton }
        .filter { ($0.accessibilityIdentifier ?? "").hasPrefix("candidate-") && !$0.isHidden }
      func chip(_ text: String) throws -> KeyboardKeyButton {
        try XCTUnwrap(chips.first { $0.accessibilityLabel?.hasSuffix("：\(text)") == true }, "候选条上没有 \(text)")
      }
      XCTAssertNotNil(try chip(word).constraints.first { $0.identifier == "candidateChipWidth" && $0.isActive },
                      "释义开着时词按释义行取宽")
      let strip = try XCTUnwrap(ancestor(UIScrollView.self, of: chips.first))
      for symbol in symbols {
        let symbolChip = try chip(symbol)
        XCTAssertNil(symbolChip.constraints.first { $0.identifier == "candidateChipWidth" && $0.isActive },
                     "\(symbol) 没有释义行，不按释义列取宽")
        XCTAssertFalse(symbolChip.configuration?.attributedTitle.map { String($0.characters) }?.contains("\n") ?? false,
                       "\(symbol) 不画释义行")
        XCTAssertLessThan(symbolChip.bounds.width, strip.bounds.width / 6,
                          "\(symbol) 的词块只按符号取宽，不能占去一栏：\(symbolChip.bounds.width) / \(strip.bounds.width)")
      }
      controller.viewDidDisappear(false)
    }
  }

  /// 皮肤的 `item_min_width` 是桌面候选窗的格宽，不套到候选条上：`base = "microsoft"` 的皮肤出厂 3.5em，候选字号 24 时原先每个词块至少 84pt，「立方米」「㎥」「m³」三个等宽大格占满一屏。候选条的词块只按内容取宽，下限是 30pt 的触控宽度。
  func testDesktopSkinMinimumWidthDoesNotPadStripChips() throws {
    preserveSharedTheme()
    setCandidateGloss(false)
    let defaults = CandidatePalette.defaults
    let follows = defaults.object(forKey: CandidatePalette.followsDesktopKey)
    let previousScheme = InputSchemePreference.scheme
    let previousFont = MetasequoiaInputSessionBridge.loadSharedPreferences()?[CandidateFontPreference.candidateKey]
    addTeardownBlock {
      defaults.set(follows, forKey: CandidatePalette.followsDesktopKey)
      InputSchemePreference.scheme = previousScheme
      _ = MetasequoiaInputSessionBridge.updateSharedPreferences { $0[CandidateFontPreference.candidateKey] = previousFont }
    }
    let root = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    let id = "ios-microsoft-" + UUID().uuidString.lowercased()
    let source = root.appendingPathComponent(id)
    try FileManager.default.createDirectory(at: source, withIntermediateDirectories: true)
    addTeardownBlock { try? FileManager.default.removeItem(at: root) }
    try """
    schema_version = 1
    id = '\(id)'
    name = '微软基底'
    version = '1.0.0'
    base = 'microsoft'
    [supports]
    layouts = ['horizontal', 'vertical']
    themes = ['light', 'dark']
    [candidate_window]
    """.write(to: source.appendingPathComponent("skin.toml"), atomically: true, encoding: .utf8)
    let installed = root.appendingPathComponent("installed")
    XCTAssertEqual(ExternalCandidateSkin.importFolder(source, root: installed), .success(id))
    defaults.set(true, forKey: CandidatePalette.followsDesktopKey)
    XCTAssertTrue(GlobalThemePreference.update {
      $0["global_theme"] = "custom"
      $0["custom_theme"] = ["candidate_skin": id, "candidate_skin_dark": id]
      $0[CandidateFontPreference.candidateKey] = 24
    })
    InputSchemePreference.scheme = .nineKey
    let controller = KeyboardViewController()
    controller.candidateSkinsRoot = installed
    controller.overrideUserInterfaceStyle = .light
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight)
    controller.viewWillAppear(false)
    // 这条用例在进程里第一个碰九键，而引擎和词库是懒加载的：第一轮按键可能落在加载完成之前，被整轮吞掉，
    // 读音一直是空的（CI 实测：等完皮肤 0.6 秒再按键仍然空）。所以先打一轮，等不到候选、读音也还是空就再打一轮。
    func typeDigits() throws {
      for digit in "54326464" { try button("nineKey\(digit)", in: controller).sendActions(for: .primaryActionTriggered) }
      controller.view.layoutIfNeeded()
    }
    func preeditTitle() -> String {
      (descendants(controller.view).first { $0.accessibilityIdentifier == "preeditButton" } as? UIButton)?
        .configuration?.title ?? ""
    }
    try typeDigits()
    // 等到词块画上、且皮肤版式已经落到上面（行栈间距 0.15em 加 6）再量宽度。只等词块不够：词块可能先按默认版式画，
    // 皮肤稍后才来。超时时把这一拍的状态一起打出来，下一次红就能直接分辨「没候选」还是「版式没生效」。
    var chips = visibleChips(in: controller)
    var stack = chips.first.flatMap { ancestor(UIStackView.self, of: $0) }
    var waited: TimeInterval = 0
    var retyped = false
    while waited < 5 {
      chips = visibleChips(in: controller)
      stack = chips.first.flatMap { ancestor(UIStackView.self, of: $0) }
      if let stack, abs(stack.spacing - 10) <= 0.5 { break }
      // 没有词块、读音也还空着，说明这一轮没进引擎；再补一次，之后的等待就能验到「引擎能出东西」。
      if chips.isEmpty, !retyped, waited >= 2, preeditTitle().isEmpty {
        retyped = true
        try typeDigits()
      }
      RunLoop.main.run(until: Date().addingTimeInterval(0.05))
      waited += 0.05
    }
    let title = preeditTitle()
    let first = try XCTUnwrap(chips.first,
                              "九键打 54326464 后 5 秒仍没有词块（补按过一轮：\(retyped)）：读音「\(title)」，"
                              + "方案 \(controller.inputScheme)，本地模式 \(controller.isInLocalMode)，"
                              + "行栈间距 \(stack.map { "\($0.spacing)" } ?? "无")")
    let row = try XCTUnwrap(ancestor(UIStackView.self, of: first))
    XCTAssertEqual(row.spacing, 10, accuracy: 0.5, "皮肤版式确实生效：间距是 0.15em 加 6")
    func width(_ text: String) throws -> CGFloat {
      try XCTUnwrap(chips.first { $0.accessibilityLabel?.hasSuffix("：\(text)") == true }, "候选条上没有 \(text)").bounds.width
    }
    let word = try width("立方米")
    let symbol = try width("㎥")
    XCTAssertLessThan(symbol, 84 - 0.5, "㎥ 不能被皮肤的 3.5em 撑到 84pt")
    XCTAssertGreaterThanOrEqual(symbol, KeyboardViewController.candidateChipMinimumSize.width - 0.5, "触控下限照旧")
    XCTAssertGreaterThan(word, symbol + 20, "词块按内容取宽，三字词明显比一个符号宽：\(word) / \(symbol)")
    controller.viewDidDisappear(false)
  }
}
