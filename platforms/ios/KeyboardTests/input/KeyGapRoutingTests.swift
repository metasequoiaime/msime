import UIKit
import XCTest

/// 落在键距、行距里的触摸归到最近的键，而不是被 stack view 接住丢掉；候选栏不受影响。
@MainActor
final class KeyGapRoutingTests: XCTestCase {
  private var savedLayout: [String: Any] = [:]
  private let layoutKeys = [KeyboardLayoutPreference.keySpacingKey, KeyboardLayoutPreference.rowSpacingKey]

  override func setUp() {
    super.setUp()
    enableAllInputSchemes()
    // 别的用例改过的键距会留在 App Group 里；这里按默认间距量空隙。
    savedLayout = [:]
    for key in layoutKeys {
      savedLayout[key] = KeyboardLayoutPreference.defaults.object(forKey: key)
      KeyboardLayoutPreference.defaults.removeObject(forKey: key)
    }
  }

  override func tearDown() {
    for key in layoutKeys {
      if let value = savedLayout[key] { KeyboardLayoutPreference.defaults.set(value, forKey: key) }
      else { KeyboardLayoutPreference.defaults.removeObject(forKey: key) }
    }
    super.tearDown()
  }

  // MARK: - 纯几何

  func testNearestPicksTheCloserKeyOnEachSideOfAGap() {
    let left = CGRect(x: 0, y: 0, width: 30, height: 40)
    let right = CGRect(x: 36, y: 0, width: 30, height: 40)
    let reach = KeyGapRouting.reach(spacing: 6, axis: .horizontal, margins: nil)
    XCTAssertEqual(reach, 4)
    XCTAssertEqual(KeyGapRouting.nearest(to: CGPoint(x: 31, y: 20), in: [left, right], reach: reach), 0)
    XCTAssertEqual(KeyGapRouting.nearest(to: CGPoint(x: 35, y: 20), in: [left, right], reach: reach), 1)
    // 正中间一样近，取靠前的那个，结果是确定的。
    XCTAssertEqual(KeyGapRouting.nearest(to: CGPoint(x: 33, y: 20), in: [left, right], reach: reach), 0)
  }

  func testNearestLeavesPointsBeyondReachAlone() {
    let key = CGRect(x: 0, y: 0, width: 30, height: 40)
    XCTAssertNil(KeyGapRouting.nearest(to: CGPoint(x: 35, y: 20), in: [key], reach: 4))
    XCTAssertEqual(KeyGapRouting.nearest(to: CGPoint(x: 34, y: 20), in: [key], reach: 4), 0)
    // 斜角按真实距离算：(3, 3) 离角点约 4.24，超出 4。
    XCTAssertNil(KeyGapRouting.nearest(to: CGPoint(x: 33, y: 43), in: [key], reach: 4))
    XCTAssertNil(KeyGapRouting.nearest(to: .zero, in: [.null, .zero], reach: 10), "空矩形不参与")
  }

  func testReachCoversHalfTheSpacingAndTheWholeMargin() {
    XCTAssertEqual(KeyGapRouting.reach(spacing: 7, axis: .vertical, margins: nil), 4.5)
    // 居中字母行两侧 19pt 的空白整段归最外侧的键。
    let margins = UIEdgeInsets(top: 0, left: 19, bottom: 0, right: 19)
    XCTAssertEqual(KeyGapRouting.reach(spacing: 6, axis: .horizontal, margins: margins), 20)
    XCTAssertEqual(KeyGapRouting.reach(spacing: 6, axis: .vertical, margins: margins), 4)
  }

  func testReturnYieldsItsLeadingEdgeOnlyToAnAdjacentKey() {
    let language = CGRect(x: 0, y: 0, width: 34, height: 44)
    let enter = CGRect(x: 40, y: 0, width: 64, height: 44)
    let yield = KeyGapRouting.returnYield
    XCTAssertGreaterThan(yield, 0)
    XCTAssertLessThan(yield, enter.width / 4, "回车只让出几 pt，不是自己的一大块")
    func yields(_ x: CGFloat, receiver: CGRect = language, y: CGFloat = 20) -> Bool {
      KeyGapRouting.yieldsToLeft(CGPoint(x: x, y: y), yielding: enter, receiver: receiver, spacing: 6, yield: yield)
    }
    XCTAssertTrue(yields(enter.minX))
    XCTAssertTrue(yields(enter.minX + yield - 0.5))
    XCTAssertFalse(yields(enter.minX + yield), "让出的那一段之外仍是回车")
    XCTAssertTrue(yields(enter.minX - 1), "两键之间的键距整段归中/英，靠回车的那一半也是")
    XCTAssertTrue(yields(language.maxX))
    XCTAssertFalse(yields(language.maxX - 1), "中/英自己的键帽不归这里管")
    XCTAssertFalse(yields(enter.minX + 1, y: enter.maxY + 1))
    // 左边隔了不止一个键距，或不在同一行，就不是紧挨着的键。
    XCTAssertFalse(yields(enter.minX + 1, receiver: CGRect(x: 0, y: 0, width: 20, height: 44)))
    XCTAssertFalse(yields(enter.minX + 1, receiver: CGRect(x: 0, y: 50, width: 34, height: 44)))
    XCTAssertFalse(
      KeyGapRouting.yieldsToLeft(CGPoint(x: 41, y: 20), yielding: enter, receiver: language, spacing: 6, yield: 0))
  }

  // MARK: - 真实键盘

  private func controller(_ scheme: ChineseInputScheme) -> KeyboardViewController {
    InputSchemePreference.scheme = scheme
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight)
    controller.viewWillAppear(false)
    controller.view.layoutIfNeeded()
    return controller
  }

  private func descendants(_ view: UIView) -> [UIView] {
    [view] + view.subviews.flatMap { descendants($0) }
  }

  private func key(_ label: String, in controller: KeyboardViewController) throws -> UIButton {
    try XCTUnwrap(
      descendants(controller.view).first { ($0.accessibilityLabel == label || $0.accessibilityIdentifier == label) && !$0.isHidden }
        as? UIButton,
      "no key \(label)")
  }

  private func frame(_ view: UIView, in controller: KeyboardViewController) -> CGRect {
    view.convert(view.bounds, to: controller.view)
  }

  private func hit(_ point: CGPoint, in controller: KeyboardViewController) -> UIView? {
    controller.view.hitTest(point, with: nil)
  }

  func testLetterGapsGoToTheNearestKey() throws {
    let previous = InputSchemePreference.scheme
    defer { InputSchemePreference.scheme = previous }
    let controller = self.controller(.quanpin)
    let q = try key("字母 Q", in: controller), w = try key("字母 W", in: controller)
    let a = try key("字母 A", in: controller), s = try key("字母 S", in: controller)
    let qFrame = frame(q, in: controller), wFrame = frame(w, in: controller), sFrame = frame(s, in: controller)
    XCTAssertGreaterThan(wFrame.minX - qFrame.maxX, 2, "Q 与 W 之间要有空隙才测得到")
    XCTAssertGreaterThan(sFrame.minY - wFrame.maxY, 2, "两行之间要有空隙才测得到")

    // 改动前这些点命中的是行或根 stack view 本身，触摸被丢掉。
    let between = (qFrame.maxX + wFrame.minX) / 2
    XCTAssertTrue(hit(CGPoint(x: between - 1, y: qFrame.midY), in: controller) === q)
    XCTAssertTrue(hit(CGPoint(x: between + 1, y: qFrame.midY), in: controller) === w)
    let rowGap = (wFrame.maxY + sFrame.minY) / 2
    XCTAssertTrue(hit(CGPoint(x: wFrame.midX, y: rowGap - 1), in: controller) === w)
    XCTAssertTrue(hit(CGPoint(x: sFrame.midX, y: rowGap + 1), in: controller) === s)
    // 键内照旧由 UIKit 自己命中。
    XCTAssertTrue(hit(CGPoint(x: qFrame.midX, y: qFrame.midY), in: controller) === q)

    // 第二行两侧的边距归 A：居中字母行默认留出的半个键宽不再是死区。
    let aFrame = frame(a, in: controller)
    if aFrame.minX > 8 {
      XCTAssertTrue(hit(CGPoint(x: aFrame.minX - 3, y: aFrame.midY), in: controller) === a)
    }
  }

  func testSkinSpacingMovesTheKeyboardAndKeepsGapRouting() throws {
    preserveSharedTheme()
    let previous = InputSchemePreference.scheme
    defer { InputSchemePreference.scheme = previous }
    var design = CustomKeyboardSkin()
    XCTAssertTrue(GlobalThemePreference.apply(design))
    let controller = self.controller(.quanpin)
    func height() throws -> CGFloat {
      try XCTUnwrap(controller.view.constraints.first { $0.identifier == "keyboardHeight" }).constant
    }
    func refresh() throws {
      controller.viewWillAppear(false)
      controller.view.frame.size.height = try height()
      controller.view.layoutIfNeeded()
    }
    try refresh()
    let originalQ = frame(try key("字母 Q", in: controller), in: controller)
    let originalHeight = try height()
    let originalKeySpacing = KeyboardLayoutPreference.keySpacing
    let originalRowSpacing = KeyboardLayoutPreference.rowSpacing

    design.iosLayout = KeyboardSkinLayout(keySpacing: 4, rowSpacing: 10, horizontalPadding: 12, verticalPadding: 9)
    XCTAssertTrue(GlobalThemePreference.apply(design))
    try refresh()
    let q = try key("字母 Q", in: controller)
    let w = try key("字母 W", in: controller)
    let s = try key("字母 S", in: controller)
    let qFrame = frame(q, in: controller), wFrame = frame(w, in: controller), sFrame = frame(s, in: controller)
    XCTAssertEqual(wFrame.minX - qFrame.maxX, 4, accuracy: 0.5)
    XCTAssertEqual(sFrame.minY - wFrame.maxY, 10, accuracy: 0.5)
    XCTAssertEqual(qFrame.minX - originalQ.minX, 9, accuracy: 0.5)
    XCTAssertEqual(qFrame.height, originalQ.height, accuracy: 0.5)
    XCTAssertGreaterThan(try height(), originalHeight)
    XCTAssertTrue(hit(CGPoint(x: qFrame.maxX + 1, y: qFrame.midY), in: controller) === q)
    XCTAssertEqual(KeyboardLayoutPreference.keySpacing, originalKeySpacing)
    XCTAssertEqual(KeyboardLayoutPreference.rowSpacing, originalRowSpacing)

    design.iosLayout = nil
    XCTAssertTrue(GlobalThemePreference.apply(design))
    try refresh()
    let restored = frame(try key("字母 Q", in: controller), in: controller)
    XCTAssertEqual(restored.minX, originalQ.minX, accuracy: 0.5)
    XCTAssertEqual(restored.width, originalQ.width, accuracy: 0.5)
    XCTAssertEqual(try height(), originalHeight, accuracy: 0.5)
  }

  func testAPressedKeyKeepsItsLayoutArea() throws {
    let previous = InputSchemePreference.scheme
    defer { InputSchemePreference.scheme = previous }
    let controller = self.controller(.quanpin)
    let w = try key("字母 W", in: controller)
    let wFrame = frame(w, in: controller)
    // 按下动画把键缩到 0.94，UIKit 的默认命中随之缩小；边缘这一圈仍要算这个键的。
    w.transform = CGAffineTransform(scaleX: 0.94, y: 0.94)
    defer { w.transform = .identity }
    XCTAssertTrue(hit(CGPoint(x: wFrame.minX + 0.5, y: wFrame.midY), in: controller) === w)
    XCTAssertTrue(hit(CGPoint(x: wFrame.maxX - 0.5, y: wFrame.midY), in: controller) === w)
  }

  /// 手机和九键的底行里中/英紧挨回车：回车键帽左边 `returnYield` 以内的触摸交给中/英，再往右才是回车。
  func testTheReturnKeyYieldsItsLeadingEdgeToTheLanguageKey() throws {
    let previous = InputSchemePreference.scheme
    defer { InputSchemePreference.scheme = previous }
    for scheme in [ChineseInputScheme.quanpin, .nineKey] {
      let controller = self.controller(scheme)
      let language = try key("bottomLanguageKey", in: controller), enter = try key("returnKey", in: controller)
      let languageFrame = frame(language, in: controller), enterFrame = frame(enter, in: controller)
      XCTAssertGreaterThan(enterFrame.minX, languageFrame.maxX, "\(scheme): 中/英在回车左边")
      XCTAssertLessThanOrEqual(enterFrame.minX - languageFrame.maxX, 7, "\(scheme): 两键之间只隔一个键距")
      let y = enterFrame.midY
      XCTAssertTrue(hit(CGPoint(x: (languageFrame.maxX + enterFrame.minX) / 2 + 1, y: y), in: controller) === language,
        "\(scheme): 键距里靠回车的那一半也归中/英")
      XCTAssertTrue(hit(CGPoint(x: enterFrame.minX + 1, y: y), in: controller) === language, "\(scheme)")
      XCTAssertTrue(
        hit(CGPoint(x: enterFrame.minX + KeyGapRouting.returnYield - 1, y: y), in: controller) === language,
        "\(scheme)")
      XCTAssertTrue(
        hit(CGPoint(x: enterFrame.minX + KeyGapRouting.returnYield + 1, y: y), in: controller) === enter,
        "\(scheme)")
      XCTAssertTrue(hit(CGPoint(x: enterFrame.midX, y: y), in: controller) === enter, "\(scheme)")
      XCTAssertTrue(hit(CGPoint(x: languageFrame.midX, y: y), in: controller) === language, "\(scheme)")
    }
  }

  /// 长按 123 打开符号面板的手势只在字母层开始；符号层里这个键是 ABC，长按仍当作点按。
  func testHoldingTheLayoutToggleOpensSymbolsOnlyFromTheLetters() throws {
    let previous = InputSchemePreference.scheme
    defer { InputSchemePreference.scheme = previous }
    let controller = self.controller(.quanpin)
    let toggle = try key("layoutToggleButton", in: controller)
    let hold = try XCTUnwrap(toggle.gestureRecognizers?.first { $0.name == "layoutToggleSymbolsHold" })
    XCTAssertTrue((hold as? UILongPressGestureRecognizer)?.cancelsTouchesInView ?? false, "长按会取消这次点按，不会再切层")
    XCTAssertTrue(controller.gestureRecognizerShouldBegin(hold))
    toggle.sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
    XCTAssertFalse(controller.gestureRecognizerShouldBegin(hold))
  }

  func testNineKeyGapsGoToTheNearestKey() throws {
    let previous = InputSchemePreference.scheme
    defer { InputSchemePreference.scheme = previous }
    let controller = self.controller(.nineKey)
    let two = try key("nineKey2", in: controller), three = try key("nineKey3", in: controller)
    let five = try key("nineKey5", in: controller), delete = try key("nineKeyDelete", in: controller)
    let twoFrame = frame(two, in: controller), threeFrame = frame(three, in: controller)
    let fiveFrame = frame(five, in: controller), deleteFrame = frame(delete, in: controller)

    let between = (twoFrame.maxX + threeFrame.minX) / 2
    XCTAssertTrue(hit(CGPoint(x: between - 1, y: twoFrame.midY), in: controller) === two)
    XCTAssertTrue(hit(CGPoint(x: between + 1, y: twoFrame.midY), in: controller) === three)
    let rowGap = (twoFrame.maxY + fiveFrame.minY) / 2
    XCTAssertTrue(hit(CGPoint(x: fiveFrame.midX, y: rowGap + 1), in: controller) === five)
    // 网格与右侧删除列之间的空隙同样归最近的键。
    let columnGap = (threeFrame.maxX + deleteFrame.minX) / 2
    XCTAssertTrue(hit(CGPoint(x: columnGap + 1, y: deleteFrame.midY), in: controller) === delete)
  }

  func testCandidateStripIsNotACatchment() throws {
    let previous = InputSchemePreference.scheme
    defer { InputSchemePreference.scheme = previous }
    let controller = self.controller(.quanpin)
    let strip = try XCTUnwrap(descendants(controller.view).first { $0.accessibilityIdentifier == "candidateStrip" })
    let stripFrame = frame(strip, in: controller)
    let q = try key("字母 Q", in: controller)
    let qFrame = frame(q, in: controller)
    // 候选栏里面的点仍然命中候选栏自己的视图。
    let inside = try XCTUnwrap(hit(CGPoint(x: stripFrame.midX, y: stripFrame.midY), in: controller))
    XCTAssertTrue(inside.isDescendant(of: strip))
    // 紧贴候选栏下沿的点离第一行比离候选栏远，不交给第一行的键。
    let justBelowStrip = hit(CGPoint(x: qFrame.midX, y: stripFrame.maxY + 0.5), in: controller)
    XCTAssertFalse(justBelowStrip === q)
  }

  /// 横屏分离式键盘的中缝是死区：点在中缝里什么键也不按，只有紧贴两侧键的半个键距照旧归那个键；行距里正对中缝的地方也一样。
  func testTheSplitKeyboardGapSwallowsTouches() throws {
    let previous = InputSchemePreference.scheme
    let stored = KeyboardLayoutPreference.defaults.object(forKey: KeyboardLayoutPreference.tabletSplitKey)
    defer {
      InputSchemePreference.scheme = previous
      KeyboardLayoutPreference.defaults.set(stored, forKey: KeyboardLayoutPreference.tabletSplitKey)
    }
    InputSchemePreference.scheme = .quanpin
    KeyboardLayoutPreference.tabletSplit = true
    let controller = KeyboardViewController()
    controller.traitOverrides.userInterfaceIdiom = .pad
    controller.traitOverrides.horizontalSizeClass = .regular
    // 没有窗口场景时横屏按 compact 的竖直 size class 判断。
    controller.traitOverrides.verticalSizeClass = .compact
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(
      x: 0, y: 0, width: 1194,
      height: KeyboardViewController.keyboardHeight(.tablet, landscape: true, numberRow: true))
    controller.viewWillAppear(false)
    controller.view.layoutIfNeeded()

    let t = try key("字母 T", in: controller), y = try key("字母 Y", in: controller), h = try key("字母 H", in: controller)
    let tFrame = frame(t, in: controller), yFrame = frame(y, in: controller), hFrame = frame(h, in: controller)
    XCTAssertGreaterThan(yFrame.minX - tFrame.maxX, 200, "the gap is a quarter of the keyboard")
    let middle = (tFrame.maxX + yFrame.minX) / 2
    let gapHit = try XCTUnwrap(hit(CGPoint(x: middle, y: tFrame.midY), in: controller))
    XCTAssertFalse(gapHit is UIControl, "a tap in the gap presses nothing")
    XCTAssertEqual(gapHit.accessibilityIdentifier, "splitKeyboardGap")
    // 中缝两侧的键距：离键半个键距以内仍归那个键，再往里就是死区。
    let spacing = CGFloat(KeyboardLayoutPreference.keySpacing)
    XCTAssertTrue(hit(CGPoint(x: tFrame.maxX + 1, y: tFrame.midY), in: controller) === t)
    XCTAssertTrue(hit(CGPoint(x: yFrame.minX - 1, y: yFrame.midY), in: controller) === y)
    XCTAssertFalse(hit(CGPoint(x: tFrame.maxX + spacing - 0.5, y: tFrame.midY), in: controller) is UIControl)
    XCTAssertFalse(hit(CGPoint(x: tFrame.maxX + spacing + 2, y: tFrame.midY), in: controller) is UIControl)
    // 两排之间正对中缝的行距不交给任何键。
    let rowGap = (tFrame.maxY + hFrame.minY) / 2
    XCTAssertFalse(hit(CGPoint(x: middle, y: rowGap), in: controller) is UIControl)

    // 底部那一排两个空格之间也是死区，两个空格各自照常按下。
    let space = try key("spaceKey", in: controller), splitSpace = try key("splitSpaceKey", in: controller)
    let spaceFrame = frame(space, in: controller), splitSpaceFrame = frame(splitSpace, in: controller)
    XCTAssertFalse(hit(CGPoint(x: (spaceFrame.maxX + splitSpaceFrame.minX) / 2, y: spaceFrame.midY), in: controller) is UIControl)
    XCTAssertTrue(hit(CGPoint(x: spaceFrame.midX, y: spaceFrame.midY), in: controller) === space)
    XCTAssertTrue(hit(CGPoint(x: splitSpaceFrame.midX, y: splitSpaceFrame.midY), in: controller) === splitSpace)
  }

  func testNineKeyHoldWaitsHalfASecond() throws {
    let previous = InputSchemePreference.scheme
    defer { InputSchemePreference.scheme = previous }
    let controller = self.controller(.nineKey)
    for digit in 2...9 {
      let button = try key("nineKey\(digit)", in: controller)
      let hold = try XCTUnwrap(button.gestureRecognizers?.compactMap { $0 as? UILongPressGestureRecognizer }.first)
      XCTAssertEqual(hold.minimumPressDuration, KeyboardViewController.nineKeyHoldDuration)
    }
    XCTAssertEqual(KeyboardViewController.nineKeyHoldDuration, 0.5)
  }
}
