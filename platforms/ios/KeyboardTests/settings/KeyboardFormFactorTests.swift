import XCTest
import UIKit

/// iPhone 与 iPad 键盘的区分。
///
/// iPad 不等于平板键盘:浮动键盘和窄窗口是 compact 宽度,系统键盘在那里也画手机布局,这个键盘要跟着同一条规则走。
final class KeyboardFormFactorTests: XCTestCase {
  func testOnlyARegularWidthIPadGetsTheTabletKeyboard() {
    XCTAssertEqual(KeyboardFormFactor.resolve(idiom: .pad, horizontalSizeClass: .regular), .tablet)
    XCTAssertEqual(KeyboardFormFactor.resolve(idiom: .pad, horizontalSizeClass: .unspecified), .tablet)
    XCTAssertEqual(KeyboardFormFactor.resolve(idiom: .pad, horizontalSizeClass: .compact), .phone)
    XCTAssertEqual(KeyboardFormFactor.resolve(idiom: .phone, horizontalSizeClass: .regular), .phone)
    XCTAssertEqual(KeyboardFormFactor.resolve(idiom: .phone, horizontalSizeClass: .compact), .phone)
  }

  /// 键盘高度按设计稿的方式由各部分累加：上内边距（手机 2，iPad 6）、下内边距 4，顶栏，顶栏下方的间隙（手机 4，iPad 9），以及各排键和排间距。手机的上边距和间隙比设计稿的 6 和 11 小，见 `KeyboardFormFactor.padding`。
  func testHeightsAreBuiltFromTheDesignMetrics() {
    let phone = KeyboardFormFactor.phone, tablet = KeyboardFormFactor.tablet
    XCTAssertEqual(phone.padding, NSDirectionalEdgeInsets(top: 2, leading: 3, bottom: 4, trailing: 3))
    XCTAssertEqual(tablet.padding, NSDirectionalEdgeInsets(top: 6, leading: 8, bottom: 4, trailing: 8))
    XCTAssertEqual(phone.topRowGap, 4)
    XCTAssertEqual(tablet.topRowGap, 9)
    XCTAssertEqual(phone.keyHeight(landscape: false, handwriting: false), 44)
    XCTAssertEqual(phone.keyHeight(landscape: false, handwriting: false, letterKeys: true), 44)
    XCTAssertEqual(phone.keyHeight(landscape: true, handwriting: false, letterKeys: true), 34)
    XCTAssertEqual(phone.keyHeight(landscape: false, handwriting: true), 44)
    XCTAssertEqual(phone.keyHeight(landscape: true, handwriting: false), 34)
    XCTAssertEqual(phone.keyHeight(landscape: true, handwriting: true), 40)
    XCTAssertEqual(tablet.keyHeight(landscape: false, handwriting: false), 54)
    XCTAssertGreaterThan(tablet.keyHeight(landscape: true, handwriting: false), 54)
    // 手机键盘：2 + 50 + 4 + 4 × 44 + 3 × 7 + 4。
    XCTAssertEqual(phone.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: false, handwriting: false), 257)
    XCTAssertEqual(phone.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: false, handwriting: false, numberRow: true), 257,
                   "a phone has no digit row")
    // 更宽的排间距加在键盘总高上，而不是从键高里扣。
    XCTAssertEqual(phone.keyboardHeight(topRow: 50, rowSpacing: 10, landscape: false, handwriting: false), 266)
    // 26 键和其他键面同为 44pt 键帽，外框不再按 52pt 补偿：2 + 50 + 4 + 4 × 44 + 3 × 11 + 4。
    XCTAssertEqual(phone.keyboardHeight(topRow: 50, rowSpacing: 11, landscape: false, handwriting: false, letterKeys: true), 269)
    XCTAssertEqual(phone.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: false, handwriting: false, letterKeys: true),
                   phone.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: false, handwriting: false))
    XCTAssertEqual(phone.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: true, handwriting: false, letterKeys: true),
                   phone.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: true, handwriting: false))
    // 数字行是整整一排键，平板加一排的高度而不是压扁字母。
    let portrait = tablet.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: false, handwriting: false)
    // 6 + 50 + 9 + 4 × 54 + 3 × 7 + 4，再加数字行这第五排 54pt 键及其 7pt 间距。
    XCTAssertEqual(portrait, 306)
    XCTAssertEqual(tablet.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: false, handwriting: false, numberRow: true), 367)
    XCTAssertGreaterThan(tablet.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: true, handwriting: false), portrait)
    // 竖屏手写多一排键：手机 257 + 44 + 7，iPad 306 + 54 + 7；横屏不加，仍按手写横屏的 40pt 键排四排：2 + 50 + 4 + 4 × 40 + 3 × 7 + 4。
    XCTAssertEqual(phone.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: false, handwriting: true), 308)
    XCTAssertEqual(tablet.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: false, handwriting: true), 367)
    XCTAssertEqual(phone.keyboardHeight(topRow: 50, rowSpacing: 7, landscape: true, handwriting: true), 241)
    // 「显示方式」为隐藏、顶栏收起时，它下面的间隔也一起去掉：2 + 4 × 44 + 3 × 7 + 4，与键区实际占的高度相同，按键不会被多出的 4pt 拉高。
    XCTAssertEqual(phone.keyboardHeight(topRow: 0, rowSpacing: 7, landscape: false, handwriting: false), 203)
    XCTAssertEqual(tablet.keyboardHeight(topRow: 0, rowSpacing: 7, landscape: false, handwriting: false), 247)
    XCTAssertTrue(KeyboardFormFactor.tablet.canShowFullKeys)
    XCTAssertFalse(KeyboardFormFactor.phone.canShowFullKeys)
  }

  /// 默认排间距下画出的布局：手机 26 键为 44pt和 iPad 54pt 键（dc.html `keyH`），带或不带 iPad 数字行，四周的内边距，以及顶栏下方的间隙。
  @MainActor
  func testDesignKeyHeights() throws {
    enableAllInputSchemes()
    let defaults = KeyboardLayoutPreference.defaults
    let keys = [KeyboardLayoutPreference.rowSpacingKey, KeyboardLayoutPreference.heightAdjustmentKey, KeyboardLayoutPreference.tabletFullKeysKey]
    let stored = keys.map { defaults.object(forKey: $0) }
    let previousScheme = InputSchemePreference.scheme
    defer {
      for (key, value) in zip(keys, stored) { defaults.set(value, forKey: key) }
      InputSchemePreference.scheme = previousScheme
    }
    keys.forEach { defaults.removeObject(forKey: $0) }
    KeyboardLayoutPreference.rowSpacing = 7
    // 字母布局，也就是带 iPad 数字行的那种。
    InputSchemePreference.scheme = .quanpin

    func layout(tablet: Bool, width: CGFloat) throws -> (key: CGRect, strip: CGRect, space: CGRect, height: CGFloat) {
      let controller = KeyboardViewController()
      if tablet {
        controller.traitOverrides.userInterfaceIdiom = .pad
        controller.traitOverrides.horizontalSizeClass = .regular
      }
      controller.loadViewIfNeeded()
      let height = try XCTUnwrap(controller.view.constraints.first { $0.identifier == "keyboardHeight" }).constant
      controller.view.frame = CGRect(x: 0, y: 0, width: width, height: height)
      controller.view.layoutIfNeeded()
      // iPad 键盘的 ⌫ 位于第一排末尾（`TabletLetterLayout`）。
      let delete = try key(tablet ? "tabletDeleteKey" : "letterDeleteKey", in: controller)
      let strip = try view("candidateStrip", in: controller)
      let space = try key("spaceKey", in: controller)
      return (delete.convert(delete.bounds, to: controller.view), strip.convert(strip.bounds, to: controller.view),
              space.convert(space.bounds, to: controller.view), height)
    }
    let phone = try layout(tablet: false, width: 393)
    XCTAssertEqual(phone.height, KeyboardViewController.defaultKeyboardHeight)
    // 排间距直接使用存储的 7pt。
    XCTAssertEqual(phone.space.minY - phone.key.maxY, 7, accuracy: 0.5)
    XCTAssertEqual(phone.key.height, 44, accuracy: 0.5)
    XCTAssertEqual(phone.space.height, 44, accuracy: 0.5)
    XCTAssertEqual(phone.strip.minY, 2, accuracy: 0.5)
    XCTAssertEqual(phone.strip.minX, 3, accuracy: 0.5)
    XCTAssertEqual(phone.strip.maxX, 393 - 3, accuracy: 0.5)
    // 键区上下不再垫补偿留白，底行紧贴下内边距。
    XCTAssertEqual(phone.space.maxY, phone.height - KeyboardFormFactor.phone.padding.bottom, accuracy: 0.5)
    let withRow = try layout(tablet: true, width: 820)
    XCTAssertEqual(withRow.key.height, 54, accuracy: 0.5)
    XCTAssertEqual(withRow.strip.minX, 8, accuracy: 0.5)
    KeyboardLayoutPreference.tabletFullKeys = false
    let plain = try layout(tablet: true, width: 820)
    XCTAssertEqual(plain.key.height, 54, accuracy: 0.5)
    XCTAssertEqual(withRow.height - plain.height, 61, accuracy: 0.5, "the digit row adds a 54pt row and its 7pt gap")
  }

  /// #8210：原字母页的第五排在数字与扩展符号页保留，借用网格不影响源方案。
  @MainActor
  func testNumberAndSymbolPagesRetainTheFifthRow() throws {
    enableAllInputSchemes()
    let stored = KeyboardLayoutPreference.defaults.object(forKey: KeyboardLayoutPreference.tabletFullKeysKey)
    let previousScheme = InputSchemePreference.scheme
    defer {
      KeyboardLayoutPreference.defaults.set(stored, forKey: KeyboardLayoutPreference.tabletFullKeysKey)
      InputSchemePreference.scheme = previousScheme
    }
    KeyboardLayoutPreference.tabletFullKeys = true
    InputSchemePreference.scheme = .quanpin
    let controller = tabletController()
    func layout() throws -> CGFloat {
      let height = try XCTUnwrap(controller.view.constraints.first { $0.identifier == "keyboardHeight" }).constant
      controller.view.frame.size.height = height
      controller.view.layoutIfNeeded()
      return height
    }
    let height = try layout()
    let digitHeight = try key("numberRowKey1", in: controller).bounds.height
    try key("layoutToggleButton", in: controller).sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(try layout(), height, accuracy: 0.5)
    XCTAssertFalse(try view("symbolExtraRow", in: controller).isHidden)
    XCTAssertEqual(try key("symbolExtraKey7", in: controller).configuration?.title, "‰")
    XCTAssertEqual(try key("symbolExtraKey7", in: controller).bounds.height, digitHeight, accuracy: 0.5)
    try key("numberPadMoreSymbols", in: controller).sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(try layout(), height, accuracy: 0.5)
    XCTAssertEqual(try key("symbolExtraKey0", in: controller).configuration?.title, "1")
    XCTAssertEqual(try key("symbolExtraKey9", in: controller).configuration?.title, "0")
    try key("symbolLayerToggle", in: controller).sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(try layout(), height, accuracy: 0.5)
    try key("layoutToggleButton", in: controller).sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(try layout(), height, accuracy: 0.5)
    // 英文的 123 同样打开数字九宫格，补充行补的是 ASCII 的括号、货币和上标；#+= 页补 1–0。
    try key("bottomLanguageKey", in: controller).sendActions(for: .primaryActionTriggered)
    try key("layoutToggleButton", in: controller).sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(try layout(), height, accuracy: 0.5)
    XCTAssertFalse(try key("nineKey1", in: controller).isHidden)
    XCTAssertEqual(try key("symbolExtraKey0", in: controller).configuration?.title, "(")
    XCTAssertEqual(try key("symbolExtraKey9", in: controller).configuration?.title, "³")
    try key("numberPadMoreSymbols", in: controller).sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(try layout(), height, accuracy: 0.5)
    XCTAssertEqual(try key("symbolExtraKey0", in: controller).configuration?.title, "1")
    XCTAssertEqual(InputSchemePreference.scheme, .quanpin)
  }

  @MainActor
  func testExtraSymbolRowRequiresTheSourceNumberRow() throws {
    enableAllInputSchemes()
    let stored = KeyboardLayoutPreference.defaults.object(forKey: KeyboardLayoutPreference.tabletFullKeysKey)
    let previousScheme = InputSchemePreference.scheme
    defer {
      KeyboardLayoutPreference.defaults.set(stored, forKey: KeyboardLayoutPreference.tabletFullKeysKey)
      InputSchemePreference.scheme = previousScheme
    }
    for fullKeys in [true, false] {
      KeyboardLayoutPreference.tabletFullKeys = fullKeys
      for scheme in [ChineseInputScheme.quanpin, .nineKey, .fourteenKey, .handwriting] {
        InputSchemePreference.scheme = scheme
        let tablet = tabletController()
        try key("layoutToggleButton", in: tablet).sendActions(for: .primaryActionTriggered)
        XCTAssertEqual(try view("symbolExtraRow", in: tablet).isHidden, !fullKeys || scheme != .quanpin, scheme.rawValue)
      }
    }
    KeyboardLayoutPreference.tabletFullKeys = true
    InputSchemePreference.scheme = .quanpin
    for compactPad in [true, false] {
      let phone = KeyboardViewController()
      phone.traitOverrides.userInterfaceIdiom = compactPad ? .pad : .phone
      phone.traitOverrides.horizontalSizeClass = .compact
      phone.loadViewIfNeeded()
      try key("layoutToggleButton", in: phone).sendActions(for: .primaryActionTriggered)
      XCTAssertTrue(try view("symbolExtraRow", in: phone).isHidden)
    }
  }

  /// 不论操作行上方显示哪几排，第一排键都位于顶栏下方设计稿规定的间隙处。
  @MainActor
  func testTheKeysStartTheDesignGapUnderTheTopRow() throws {
    enableAllInputSchemes()
    let previous = InputSchemePreference.scheme
    defer { InputSchemePreference.scheme = previous }
    for scheme in [ChineseInputScheme.quanpin, .nineKey] {
      InputSchemePreference.scheme = scheme
      let controller = KeyboardViewController()
      controller.loadViewIfNeeded()
      controller.view.frame = CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight)
      controller.view.layoutIfNeeded()
      let strip = try view("candidateStrip", in: controller)
      let first = scheme == .nineKey
        ? try key("nineKey1", in: controller)
        : try XCTUnwrap(descendants(controller.view).first { $0.accessibilityLabel == "字母 Q" })
      XCTAssertEqual(first.convert(first.bounds, to: controller.view).minY - strip.convert(strip.bounds, to: controller.view).maxY,
                     KeyboardFormFactor.phone.topRowGap,
                     accuracy: 0.5, "\(scheme)")
    }
  }

  /// iPad 全尺寸键盘有数字行和 Tab 键，可以在设置里关掉；手机（以及 iPad 的窄键盘）始终没有。
  func testTabletCarriesTheDigitRowAndTabUnlessTurnedOff() throws {
    enableAllInputSchemes()
    let stored = KeyboardLayoutPreference.defaults.object(forKey: KeyboardLayoutPreference.tabletFullKeysKey)
    let previousScheme = InputSchemePreference.scheme
    defer {
      KeyboardLayoutPreference.defaults.set(stored, forKey: KeyboardLayoutPreference.tabletFullKeysKey)
      InputSchemePreference.scheme = previousScheme
    }
    // 数字行属于字母布局；别的测试留下的九键方案没有数字行。
    InputSchemePreference.scheme = .quanpin
    KeyboardLayoutPreference.defaults.removeObject(forKey: KeyboardLayoutPreference.tabletFullKeysKey)
    XCTAssertTrue(KeyboardLayoutPreference.tabletFullKeys, "on by default")

    let phone = KeyboardViewController()
    phone.loadViewIfNeeded()
    phone.view.frame = CGRect(x: 0, y: 0, width: 440, height: 292)
    phone.view.layoutIfNeeded()
    XCTAssertTrue(try view("numberRow", in: phone).isHidden)
    XCTAssertTrue(try key("tabKey", in: phone).isHidden)

    let tablet = tabletController()
    let numberRow = try view("numberRow", in: tablet)
    XCTAssertFalse(numberRow.isHidden)
    XCTAssertFalse(try key("tabKey", in: tablet).isHidden)
    XCTAssertEqual(try key("numberRowKey0", in: tablet).configuration?.title, "0")
    let tab = try key("tabKey", in: tablet)
    let firstRow = try XCTUnwrap(tab.superview as? UIStackView)
    XCTAssertEqual(firstRow.arrangedSubviews.first, tab, "Tab comes before Q")
    XCTAssertGreaterThan(tab.bounds.width, firstRow.arrangedSubviews[1].bounds.width * 1.3)
    let withRow = try XCTUnwrap(tablet.view.constraints.first { $0.identifier == "keyboardHeight" }).constant

    KeyboardLayoutPreference.tabletFullKeys = false
    let plain = tabletController()
    XCTAssertTrue(try view("numberRow", in: plain).isHidden)
    XCTAssertTrue(try key("tabKey", in: plain).isHidden)
    let withoutRow = try XCTUnwrap(plain.view.constraints.first { $0.identifier == "keyboardHeight" }).constant
    XCTAssertGreaterThan(withRow, withoutRow)
  }

  /// iPad 的 26 键沿用设计稿的 pad 排布（`TabletLetterLayout`）：第一排以 1.3 宽的 ⌫ 结尾，第二排缩进 2.5% 开始、以 1.75 宽的 return 结尾，第三排在 z–m 和 ，。两端各有一个 1.4 宽的 ⇧，底排是 123 1.5 | 中 1.2 | space 6.4 | 123 1.5 | ⌄ 1.2，没有自己的 return 和 ，。手机保持原有排布。
  @MainActor
  func testTabletLettersFollowTheIPadRows() throws {
    enableAllInputSchemes()
    let stored = KeyboardLayoutPreference.defaults.object(forKey: KeyboardLayoutPreference.tabletFullKeysKey)
    let previousScheme = InputSchemePreference.scheme
    let previousQuanpinShift = KeyboardLayoutPreference.quanpinShift
    defer {
      KeyboardLayoutPreference.defaults.set(stored, forKey: KeyboardLayoutPreference.tabletFullKeysKey)
      InputSchemePreference.scheme = previousScheme
      KeyboardLayoutPreference.quanpinShift = previousQuanpinShift
    }
    InputSchemePreference.scheme = .quanpin
    // 这里验证 iPad 的分词键布局，显式关闭默认开启的 Shift 保留开关。
    KeyboardLayoutPreference.quanpinShift = false
    KeyboardLayoutPreference.defaults.removeObject(forKey: KeyboardLayoutPreference.tabletFullKeysKey)
    let tablet = tabletController()
    func letterKey(_ letter: String) throws -> UIButton {
      try XCTUnwrap(descendants(tablet.view).first { $0.accessibilityLabel == "字母 \(letter)" } as? UIButton, letter)
    }
    let q = try letterKey("Q"), p = try letterKey("P"), a = try letterKey("A"), l = try letterKey("L"), z = try letterKey("Z")
    let shot = XCTAttachment(image: UIGraphicsImageRenderer(bounds: tablet.view.bounds).image { tablet.view.layer.render(in: $0.cgContext) })
    shot.name = "iPad 26-key keyboard"
    shot.lifetime = .keepAlways
    add(shot)

    let delete = try key("tabletDeleteKey", in: tablet)
    XCTAssertFalse(delete.isHidden)
    XCTAssertTrue(try key("letterDeleteKey", in: tablet).isHidden)
    XCTAssertEqual(delete.superview, p.superview)
    XCTAssertGreaterThan(frame(delete, in: tablet).minX, frame(p, in: tablet).maxX)
    XCTAssertEqual(delete.bounds.width, q.bounds.width * TabletLetterLayout.deleteWeight, accuracy: 0.5)

    let enter = try key("tabletReturnKey", in: tablet)
    XCTAssertFalse(enter.isHidden)
    XCTAssertTrue(try key("returnKey", in: tablet).isHidden, "the bottom row has no return")
    XCTAssertEqual(enter.superview, l.superview)
    XCTAssertGreaterThan(frame(enter, in: tablet).minX, frame(l, in: tablet).maxX)
    XCTAssertEqual(enter.bounds.width, a.bounds.width * TabletLetterLayout.returnWeight, accuracy: 0.5)
    XCTAssertEqual(enter.accessibilityLabel, try key("returnKey", in: tablet).accessibilityLabel, "both returns draw the same face")
    let keysWidth = tablet.view.bounds.width - 2 * KeyboardFormFactor.tablet.padding.leading
    let rowStart = try XCTUnwrap(a.superview).convert(CGPoint.zero, to: tablet.view).x
    XCTAssertEqual(frame(a, in: tablet).minX - rowStart, keysWidth * TabletLetterLayout.middleRowLeadingInset, accuracy: 0.5)

    let leftShift = try key("shiftButton", in: tablet)
    let rightShift = try key("rightShiftButton", in: tablet)
    XCTAssertFalse(rightShift.isHidden)
    XCTAssertEqual(rightShift.superview, z.superview)
    XCTAssertGreaterThan(frame(rightShift, in: tablet).minX, try frame(key("letterRowPeriodKey", in: tablet), in: tablet).maxX)
    for shift in [leftShift, rightShift] {
      XCTAssertEqual(shift.configuration?.title, "分词")
      XCTAssertNil(shift.configuration?.image)
      XCTAssertEqual(shift.accessibilityLabel, "拼音分词")
      XCTAssertEqual(shift.bounds.width, z.bounds.width * TabletLetterLayout.shiftWeight, accuracy: 0.5)
    }

    let toggle = try key("layoutToggleButton", in: tablet)
    let language = try key("bottomLanguageKey", in: tablet)
    let space = try key("spaceKey", in: tablet)
    let layer = try key("tabletLayerKey", in: tablet)
    let dismiss = try key("dismissKeyboardKey", in: tablet)
    for bottomKey in [toggle, language, space, layer, dismiss] { XCTAssertFalse(bottomKey.isHidden, bottomKey.accessibilityIdentifier ?? "") }
    XCTAssertTrue(try key("quickPunctuationKey", in: tablet).isHidden)
    XCTAssertTrue(try key("bottomPeriodKey", in: tablet).isHidden)
    XCTAssertEqual(layer.configuration?.title, "123")
    XCTAssertEqual(dismiss.configuration?.title, TabletLetterLayout.dismissFace)
    let unit = space.bounds.width / TabletLetterLayout.spaceWeight
    XCTAssertEqual(toggle.bounds.width, unit * TabletLetterLayout.layerWeight, accuracy: 0.5)
    XCTAssertEqual(language.bounds.width, unit * TabletLetterLayout.languageWeight, accuracy: 0.5)
    XCTAssertEqual(layer.bounds.width, unit * TabletLetterLayout.layerWeight, accuracy: 0.5)
    XCTAssertEqual(dismiss.bounds.width, unit * TabletLetterLayout.dismissWeight, accuracy: 0.5)
    XCTAssertGreaterThan(frame(layer, in: tablet).minX, frame(space, in: tablet).maxX)
    XCTAssertGreaterThan(frame(dismiss, in: tablet).minX, frame(layer, in: tablet).maxX)

    // 任一 ⇧ 都会切换大小写，两个 ⇧ 都显示当前状态。
    rightShift.sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(leftShift.accessibilityValue, rightShift.accessibilityValue)
    XCTAssertEqual(leftShift.configuration?.image, rightShift.configuration?.image)

    // 第二个 123 打开符号层，符号层的底排会带回 return。
    layer.sendActions(for: .primaryActionTriggered)
    tablet.view.layoutIfNeeded()
    XCTAssertTrue(layer.isHidden)
    XCTAssertTrue(dismiss.isHidden)
    XCTAssertFalse(try key("returnKey", in: tablet).isHidden)
    XCTAssertTrue(KeyboardViewController.usesTabletBottomRow(formFactor: .tablet, letterRows: true))
    XCTAssertFalse(KeyboardViewController.usesTabletBottomRow(formFactor: .tablet, letterRows: false))
    XCTAssertFalse(KeyboardViewController.usesTabletBottomRow(formFactor: .phone, letterRows: true))

    let phone = KeyboardViewController()
    phone.loadViewIfNeeded()
    phone.view.frame = CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight)
    phone.view.layoutIfNeeded()
    for identifier in ["tabletDeleteKey", "tabletReturnKey", "rightShiftButton", "tabletLayerKey", "dismissKeyboardKey"] {
      XCTAssertTrue(try key(identifier, in: phone).isHidden, identifier)
    }
    for identifier in ["letterDeleteKey", "returnKey"] {
      XCTAssertFalse(try key(identifier, in: phone).isHidden, identifier)
    }
    XCTAssertEqual(try key("shiftButton", in: phone).bounds.width, 44, accuracy: 0.5)
    // 第三排字母与第一排等宽，⇧ 和 ⌫ 仍是 44pt，多出的宽度变成 ⇧ 与 Z、M 与 ⌫ 之间的空隙。
    let phoneQ = try frame(letter("q", in: phone), in: phone)
    let phoneZ = try frame(letter("z", in: phone), in: phone)
    let phoneM = try frame(letter("m", in: phone), in: phone)
    XCTAssertEqual(phoneZ.width, phoneQ.width, accuracy: 0.5, "third-row letters match the first row")
    XCTAssertEqual(try key("letterDeleteKey", in: phone).bounds.width, 44, accuracy: 0.5)
    let phoneShift = try frame(key("shiftButton", in: phone), in: phone)
    let phoneDelete = try frame(key("letterDeleteKey", in: phone), in: phone)
    XCTAssertEqual(phoneZ.minX - phoneShift.maxX, phoneDelete.minX - phoneM.maxX, accuracy: 0.5, "the two gaps are equal")
    XCTAssertGreaterThan(phoneZ.minX - phoneShift.maxX, CGFloat(KeyboardLayoutPreference.keySpacing),
                         "the gap is wider than a key gap")
    // A phone-form keyboard narrow enough that the spacers collapse to zero (one-handed mode, the iPad floating keyboard) still keeps a key gap between ⇧ and Z and between M and ⌫.
    phone.view.frame.size.width = 260
    phone.view.layoutIfNeeded()
    let narrowShift = try frame(key("shiftButton", in: phone), in: phone)
    let narrowDelete = try frame(key("letterDeleteKey", in: phone), in: phone)
    let narrowZ = try frame(letter("z", in: phone), in: phone)
    let narrowM = try frame(letter("m", in: phone), in: phone)
    XCTAssertGreaterThanOrEqual(narrowZ.minX - narrowShift.maxX, CGFloat(KeyboardLayoutPreference.keySpacing) - 0.5,
                                "⇧ never sits closer to Z than a key gap")
    XCTAssertGreaterThanOrEqual(narrowDelete.minX - narrowM.maxX, CGFloat(KeyboardLayoutPreference.keySpacing) - 0.5,
                                "M never sits closer to ⌫ than a key gap")
  }

  /// Tab 在组字时对应桌面端的 `navigation.tab` 翻页，默认开。
  func testTabFollowsTheSharedPagingSwitch() {
    XCTAssertTrue(KeyboardViewController.tabShowsMoreCandidates(nil))
    XCTAssertTrue(KeyboardViewController.tabShowsMoreCandidates(["navigation": ["tab": true]]))
    XCTAssertFalse(KeyboardViewController.tabShowsMoreCandidates(["navigation": ["tab": false]]))
  }

  /// The App's iPad switch writes `navigation.tab` and leaves the other paging keys where they were.
  func testTheIPadSwitchWritesOnlyTheTabPagingKey() throws {
    let state = FileManager.default.temporaryDirectory
      .appendingPathComponent("msime-tab-\(UUID().uuidString)", isDirectory: true)
    defer { try? FileManager.default.removeItem(at: state) }
    _ = MetasequoiaInputSessionBridge(stateRoot: state)
    let before = try XCTUnwrap(MetasequoiaInputSessionBridge.loadSharedPreferences(stateRoot: state)?["navigation"] as? [String: Any])

    XCTAssertTrue(KeyboardLayoutPreference.saveTabShowsMoreCandidates(false, stateRoot: state))
    let stored = MetasequoiaInputSessionBridge.loadSharedPreferences(stateRoot: state)
    XCTAssertFalse(KeyboardLayoutPreference.tabShowsMoreCandidates(stored))
    let after = try XCTUnwrap(stored?["navigation"] as? [String: Any])
    XCTAssertEqual(Set(after.keys), Set(before.keys))
    for (name, value) in before where name != "tab" {
      XCTAssertEqual(after[name] as? NSObject, value as? NSObject, name)
    }
  }

  // MARK: - 横屏分离式键盘

  /// 只有平板形态（regular 宽度的 iPad）横屏且开关打开时才分；手机、iPad 的浮动键盘和窄窗口（compact 宽度）以及竖屏都不分。
  func testSplitKeyboardAppliesOnlyToALandscapeTabletWithTheSwitchOn() {
    for idiom in [UIUserInterfaceIdiom.pad, .phone] {
      for sizeClass in [UIUserInterfaceSizeClass.regular, .compact, .unspecified] {
        for landscape in [true, false] {
          for enabled in [true, false] {
            let formFactor = KeyboardFormFactor.resolve(idiom: idiom, horizontalSizeClass: sizeClass)
            let expected = idiom == .pad && sizeClass != .compact && landscape && enabled
            XCTAssertEqual(
              KeyboardSplitLayout.isActive(formFactor: formFactor, landscape: landscape, enabled: enabled), expected,
              "idiom \(idiom.rawValue) size \(sizeClass.rawValue) landscape \(landscape) enabled \(enabled)")
          }
        }
      }
    }
    // 手机和竖屏不去读开关。
    XCTAssertFalse(KeyboardSplitLayout.isActive(formFactor: .phone, landscape: true, enabled: { XCTFail("read"); return true }()))
    XCTAssertFalse(KeyboardSplitLayout.isActive(formFactor: .tablet, landscape: false, enabled: { XCTFail("read"); return true }()))
  }

  // MARK: - iPhone 横屏分离式键盘（#10224）

  /// 分开后第一排字母键的宽度按中缝四分之一、十个键距算；iPhone 只在它不窄于 36pt 时分。键盘根两侧各留 3pt，键距默认 6。宽度是键盘视图的宽度：全面屏 iPhone 横屏时系统在两侧留出地球键和听写键的栏，XR 真机上键盘视图约 662pt，不是屏幕的 896pt。
  func testPhoneSplitNeedsThirtySixPointLetterKeys() {
    XCTAssertEqual(KeyboardSplitLayout.phoneMinimumLetterKeyWidth, 36)
    let inset = KeyboardFormFactor.phone.padding.leading + KeyboardFormFactor.phone.padding.trailing
    XCTAssertEqual(inset, 6)
    // 边界两侧：543pt 的一排是 35.925pt，544pt 是 36pt。
    XCTAssertEqual(KeyboardSplitLayout.phoneLetterKeyWidth(rowWidth: 543, keySpacing: 6), 35.925, accuracy: 0.001)
    XCTAssertEqual(KeyboardSplitLayout.phoneLetterKeyWidth(rowWidth: 544, keySpacing: 6), 36, accuracy: 0.001)
    func active(_ width: CGFloat, spacing: CGFloat = 6) -> Bool {
      KeyboardSplitLayout.phoneIsActive(idiom: .phone, formFactor: .phone, landscape: true,
                                        rowWidth: width - inset, keySpacing: spacing, enabled: true)
    }
    XCTAssertFalse(active(549), "543pt row, 35.925pt keys")
    XCTAssertTrue(active(550), "544pt row, 36pt keys")
    // XR 真机横屏的键盘视图约 662pt，分开后字母键 44.4pt：以前的 50pt 门槛让它永远不分。
    XCTAssertEqual(KeyboardSplitLayout.phoneLetterKeyWidth(rowWidth: 662 - inset, keySpacing: 6), 44.4, accuracy: 0.001)
    XCTAssertTrue(active(662), "iPhone XR keyboard view")
    // 没有刘海的 SE 横屏键盘占满 667pt，同样分；键距调到最小 3pt 时键更宽，照样分。
    XCTAssertTrue(active(667), "iPhone SE")
    XCTAssertTrue(active(662, spacing: 3))
  }

  /// 只有 iPhone 横屏、开关打开时分：iPad 的浮动键盘和窄窗口虽是手机形态也不分，竖屏不分；不分的时候不去读开关。
  func testPhoneSplitAppliesOnlyToALandscapeIPhoneWithItsSwitchOn() {
    XCTAssertTrue(KeyboardSplitLayout.phoneIsActive(
      idiom: .phone, formFactor: .phone, landscape: true, rowWidth: 846, keySpacing: 6, enabled: true))
    XCTAssertFalse(KeyboardSplitLayout.phoneIsActive(
      idiom: .phone, formFactor: .phone, landscape: true, rowWidth: 846, keySpacing: 6, enabled: false))
    XCTAssertFalse(KeyboardSplitLayout.phoneIsActive(
      idiom: .phone, formFactor: .phone, landscape: false, rowWidth: 846, keySpacing: 6, enabled: { XCTFail("read"); return true }()))
    XCTAssertFalse(KeyboardSplitLayout.phoneIsActive(
      idiom: .pad, formFactor: .phone, landscape: true, rowWidth: 846, keySpacing: 6, enabled: { XCTFail("read"); return true }()))
    XCTAssertFalse(KeyboardSplitLayout.phoneIsActive(
      idiom: .pad, formFactor: .tablet, landscape: true, rowWidth: 1188, keySpacing: 6, enabled: { XCTFail("read"); return true }()))
    XCTAssertFalse(KeyboardSplitLayout.phoneIsActive(
      idiom: .phone, formFactor: .phone, landscape: true, rowWidth: 543, keySpacing: 6, enabled: { XCTFail("read"); return true }()))
  }

  /// iPhone 的开关单独存，默认关；App 那一页的「恢复默认」把它和 iPad 的开关一起还原。
  func testPhoneSplitSwitchDefaultsOffAndResetsWithTheAppPage() throws {
    let defaults = KeyboardLayoutPreference.defaults
    let stored = defaults.object(forKey: KeyboardLayoutPreference.phoneLandscapeSplitKey)
    let storedDuplicates = defaults.object(forKey: KeyboardLayoutPreference.splitLetterDuplicatesKey)
    defer {
      defaults.set(stored, forKey: KeyboardLayoutPreference.phoneLandscapeSplitKey)
      defaults.set(storedDuplicates, forKey: KeyboardLayoutPreference.splitLetterDuplicatesKey)
    }
    defaults.removeObject(forKey: KeyboardLayoutPreference.phoneLandscapeSplitKey)
    defaults.removeObject(forKey: KeyboardLayoutPreference.splitLetterDuplicatesKey)
    XCTAssertFalse(KeyboardLayoutPreference.splitLetterDuplicates)
    KeyboardLayoutPreference.splitLetterDuplicates = true
    XCTAssertEqual(KeyboardLayoutPreference.phoneLandscapeSplitKey, "keyboard.phone.landscapeSplit")
    XCTAssertNotEqual(KeyboardLayoutPreference.phoneLandscapeSplitKey, KeyboardLayoutPreference.tabletSplitKey)
    XCTAssertFalse(KeyboardLayoutPreference.phoneLandscapeSplit, "off by default")
    KeyboardLayoutPreference.phoneLandscapeSplit = true
    XCTAssertEqual(defaults.object(forKey: KeyboardLayoutPreference.phoneLandscapeSplitKey) as? Bool, true)
    KeyboardLayoutPreference.resetToDefaults()
    XCTAssertTrue(KeyboardLayoutPreference.phoneLandscapeSplit, "the keyboard's spacing panel does not show this switch")
    XCTAssertTrue(KeyboardLayoutPreference.splitLetterDuplicates)

    let state = FileManager.default.temporaryDirectory
      .appendingPathComponent("msime-phone-split-\(UUID().uuidString)", isDirectory: true)
    defer { try? FileManager.default.removeItem(at: state) }
    _ = MetasequoiaInputSessionBridge(stateRoot: state)
    let geometry = [KeyboardLayoutPreference.keySpacingKey, KeyboardLayoutPreference.rowSpacingKey,
                    KeyboardLayoutPreference.heightAdjustmentKey]
    let storedGeometry = geometry.map { defaults.object(forKey: $0) }
    defer { for (key, value) in zip(geometry, storedGeometry) { defaults.set(value, forKey: key) } }
    XCTAssertTrue(KeyboardLayoutPreference.saveSplitLetterDuplicates(true, stateRoot: state))
    let document = MetasequoiaInputSessionBridge.loadSharedPreferences(stateRoot: state)
    XCTAssertEqual(document?[KeyboardLayoutPreference.splitLetterDuplicatesDocumentKey] as? Bool, true)
    XCTAssertTrue(KeyboardLayoutPreference.resetGeometry(stateRoot: state))
    XCTAssertFalse(KeyboardLayoutPreference.phoneLandscapeSplit)
    XCTAssertFalse(KeyboardLayoutPreference.splitLetterDuplicates)
    let reset = MetasequoiaInputSessionBridge.loadSharedPreferences(stateRoot: state)
    XCTAssertNil(reset?[KeyboardLayoutPreference.splitLetterDuplicatesDocumentKey])
  }

  /// iPhone 横屏打开开关：三排字母和底行从中间分开，中缝是键区宽度的四分之一，第三排在 v 和 b 之间分（iPad 才有的 ，。 不算）；右半多一个同样宽的空格，键盘高度不变，字母键不窄于 50pt。开关关着时与原来一样是整块键盘。
  @MainActor
  func testLandscapeIPhoneSplitsWhenItsSwitchIsOn() throws {
    try withSplitPreferences(scheme: .quanpin) {
      KeyboardLayoutPreference.tabletSplit = true
      let whole = splitTestController(idiom: .phone, horizontalSizeClass: .compact, landscape: true, width: 852)
      let wholeHeight = try XCTUnwrap(whole.view.constraints.first { $0.identifier == "keyboardHeight" }).constant
      XCTAssertTrue(visibleGaps(in: whole).isEmpty, "the iPad switch does nothing on an iPhone")
      XCTAssertTrue(try key("splitSpaceKey", in: whole).isHidden)

      KeyboardLayoutPreference.phoneLandscapeSplit = true
      let split = splitTestController(idiom: .phone, horizontalSizeClass: .compact, landscape: true, width: 852)
      let rowWidth = split.view.bounds.width - 2 * KeyboardFormFactor.phone.padding.leading
      let gap = rowWidth * KeyboardSplitLayout.gapRatio
      XCTAssertEqual(visibleGaps(in: split).count, 4, "three letter rows and the bottom row; no number row in phone landscape")
      for (left, right) in [("t", "y"), ("g", "h"), ("v", "b")] {
        let leftFrame = try frame(letter(left, in: split), in: split)
        let rightFrame = try frame(letter(right, in: split), in: split)
        XCTAssertEqual(rightFrame.minX - leftFrame.maxX, gap, accuracy: 1, "\(left) | \(right)")
      }
      XCTAssertGreaterThanOrEqual(try frame(letter("q", in: split), in: split).width,
                                  KeyboardSplitLayout.phoneMinimumLetterKeyWidth - 0.5)
      XCTAssertLessThan(try frame(key("shiftButton", in: split), in: split).maxX,
                        try frame(letter("v", in: split), in: split).minX)
      XCTAssertGreaterThan(try frame(key("letterDeleteKey", in: split), in: split).minX,
                           try frame(letter("b", in: split), in: split).maxX)
      XCTAssertTrue(try key("letterRowCommaKey", in: split).isHidden)

      let space = try frame(key("spaceKey", in: split), in: split)
      let splitSpace = try key("splitSpaceKey", in: split)
      XCTAssertFalse(splitSpace.isHidden)
      XCTAssertEqual(frame(splitSpace, in: split).minX - space.maxX, gap, accuracy: 1)
      XCTAssertEqual(frame(splitSpace, in: split).width, space.width, accuracy: 0.5)
      XCTAssertGreaterThanOrEqual(space.width, 44)

      let splitHeight = try XCTUnwrap(split.view.constraints.first { $0.identifier == "keyboardHeight" }).constant
      XCTAssertEqual(splitHeight, wholeHeight, "the keyboard keeps its height")

      // 转回竖屏：整块键盘；再转回横屏又分开。
      split.traitOverrides.verticalSizeClass = .regular
      relayout(split)
      XCTAssertTrue(visibleGaps(in: split).isEmpty)
      split.traitOverrides.verticalSizeClass = .compact
      relayout(split)
      XCTAssertEqual(visibleGaps(in: split).count, 4)
    }
  }

  /// 开关开着，键盘视图窄得分开后字母键不到 36pt 时 iPhone 横屏仍是整块键盘；真机上的键盘视图（XR 约 662pt、SE 667pt）都够宽，照样分。iPad 的浮动键盘（手机形态但不是 iPhone）也不分。
  @MainActor
  func testNarrowIPhonesAndTheIPadFloatingKeyboardStayWhole() throws {
    try withSplitPreferences(scheme: .quanpin) {
      KeyboardLayoutPreference.phoneLandscapeSplit = true
      let narrow = splitTestController(idiom: .phone, horizontalSizeClass: .compact, landscape: true, width: 540)
      XCTAssertTrue(visibleGaps(in: narrow).isEmpty)
      XCTAssertTrue(try key("splitSpaceKey", in: narrow).isHidden)
      for width: CGFloat in [662, 667] {
        let controller = splitTestController(idiom: .phone, horizontalSizeClass: .compact, landscape: true, width: width)
        XCTAssertEqual(visibleGaps(in: controller).count, 4, "\(width)")
      }
      let floating = splitTestController(idiom: .pad, horizontalSizeClass: .compact, landscape: true, width: 852)
      XCTAssertTrue(visibleGaps(in: floating).isEmpty)
    }
  }

  /// iPad 不受 iPhone 开关影响：只开 iPhone 的开关不分，只开 iPad 的照样分，第三排仍在 b 和 n 之间分（zxcvb | nm，。）。
  @MainActor
  func testIPadSplitIgnoresThePhoneSwitch() throws {
    try withSplitPreferences(scheme: .quanpin) {
      KeyboardLayoutPreference.phoneLandscapeSplit = true
      let phoneOnly = splitTestController()
      XCTAssertTrue(visibleGaps(in: phoneOnly).isEmpty)
      KeyboardLayoutPreference.tabletSplit = true
      let split = splitTestController()
      XCTAssertEqual(visibleGaps(in: split).count, 5)
      let gap = (split.view.bounds.width - 2 * KeyboardFormFactor.tablet.padding.leading) * KeyboardSplitLayout.gapRatio
      let b = try frame(letter("b", in: split), in: split)
      XCTAssertEqual(try frame(letter("n", in: split), in: split).minX - b.maxX, gap, accuracy: 1)
    }
  }

  /// 26 键字母方案分，九键、全拼 14 键和 18 键、笔画、假名九键、注音大千和手写不分；英文和本地输入模式画的是字母，照样分。
  func testOnlyTheLetterLayoutsSplit() {
    let unsplit: Set<ChineseInputScheme> = [.nineKey, .nineKeyShuangpin, .fourteenKey, .eighteenKey, .stroke, .japaneseNineKey, .zhuyin, .handwriting]
    for scheme in ChineseInputScheme.allCases {
      XCTAssertEqual(KeyboardSplitLayout.splitsLayout(scheme: scheme, chinese: true, localMode: false),
                     !unsplit.contains(scheme), scheme.rawValue)
      XCTAssertTrue(KeyboardSplitLayout.splitsLayout(scheme: scheme, chinese: false, localMode: false), scheme.rawValue)
      XCTAssertTrue(KeyboardSplitLayout.splitsLayout(scheme: scheme, chinese: true, localMode: true), scheme.rawValue)
    }
  }

  /// 每排从中间分，奇数时左半多一个：qwert | yuiop、asdfg | hjkl(;)、zxcvb | nm，。、12345 | 67890。中缝视图减去两侧的键距，两半之间正好空出四分之一。
  func testSplitPointAndGapWidth() {
    XCTAssertEqual(KeyboardSplitLayout.leftKeyCount(10), 5)
    XCTAssertEqual(KeyboardSplitLayout.leftKeyCount(9), 5)
    XCTAssertEqual(KeyboardSplitLayout.leftKeyCount(7), 4)
    XCTAssertEqual(KeyboardSplitLayout.leftKeyCount(1), 1)
    XCTAssertEqual(KeyboardSplitLayout.leftKeyCount(0), 0)
    XCTAssertEqual(KeyboardSplitLayout.gapRatio, 0.25)
    XCTAssertEqual(KeyboardSplitLayout.gapViewWidth(rowWidth: 1184, keySpacing: 6), 284)
    XCTAssertEqual(KeyboardSplitLayout.gapViewWidth(rowWidth: 10, keySpacing: 6), 0)
  }

  /// 开关默认关；App 那一页的「恢复默认」把它和间距、高度一起还原，键盘里间距面板的 `resetToDefaults` 不碰它。
  func testSplitSwitchDefaultsOffAndResetsWithTheAppPage() throws {
    let defaults = KeyboardLayoutPreference.defaults
    let stored = defaults.object(forKey: KeyboardLayoutPreference.tabletSplitKey)
    defer { defaults.set(stored, forKey: KeyboardLayoutPreference.tabletSplitKey) }
    defaults.removeObject(forKey: KeyboardLayoutPreference.tabletSplitKey)
    XCTAssertEqual(KeyboardLayoutPreference.tabletSplitKey, "keyboard.tablet.split")
    XCTAssertFalse(KeyboardLayoutPreference.tabletSplit, "off by default")

    KeyboardLayoutPreference.tabletSplit = true
    XCTAssertTrue(KeyboardLayoutPreference.tabletSplit)
    XCTAssertEqual(defaults.object(forKey: KeyboardLayoutPreference.tabletSplitKey) as? Bool, true)
    KeyboardLayoutPreference.resetToDefaults()
    XCTAssertTrue(KeyboardLayoutPreference.tabletSplit, "the keyboard's spacing panel does not show this switch")

    let state = FileManager.default.temporaryDirectory
      .appendingPathComponent("msime-split-\(UUID().uuidString)", isDirectory: true)
    defer { try? FileManager.default.removeItem(at: state) }
    _ = MetasequoiaInputSessionBridge(stateRoot: state)
    let geometry = [KeyboardLayoutPreference.keySpacingKey, KeyboardLayoutPreference.rowSpacingKey,
                    KeyboardLayoutPreference.heightAdjustmentKey]
    let storedGeometry = geometry.map { defaults.object(forKey: $0) }
    defer { for (key, value) in zip(geometry, storedGeometry) { defaults.set(value, forKey: key) } }
    XCTAssertTrue(KeyboardLayoutPreference.resetGeometry(stateRoot: state))
    XCTAssertNil(defaults.object(forKey: KeyboardLayoutPreference.tabletSplitKey))
    XCTAssertFalse(KeyboardLayoutPreference.tabletSplit)
  }

  /// iPad 横屏打开开关后，数字行、三排字母和底部那一排都从中间分开，两半之间空出键区宽度的四分之一；右半多一个同样宽的空格，键盘高度不变。
  @MainActor
  func testLandscapeTabletSplitsEveryRowAroundAQuarterWideGap() throws {
    try withSplitPreferences(scheme: .quanpin) {
      KeyboardLayoutPreference.tabletSplit = false
      let whole = splitTestController()
      let wholeHeight = try XCTUnwrap(whole.view.constraints.first { $0.identifier == "keyboardHeight" }).constant
      XCTAssertTrue(visibleGaps(in: whole).isEmpty)
      XCTAssertTrue(try key("splitSpaceKey", in: whole).isHidden)

      KeyboardLayoutPreference.tabletSplit = true
      let split = splitTestController()
      let rowWidth = split.view.bounds.width - 2 * KeyboardFormFactor.tablet.padding.leading
      let gap = rowWidth * KeyboardSplitLayout.gapRatio
      XCTAssertEqual(visibleGaps(in: split).count, 5, "number row, three letter rows and the bottom row")
      for (left, right) in [("t", "y"), ("g", "h"), ("b", "n")] {
        let leftFrame = try frame(letter(left, in: split), in: split)
        let rightFrame = try frame(letter(right, in: split), in: split)
        XCTAssertEqual(rightFrame.minX - leftFrame.maxX, gap, accuracy: 1, "\(left) | \(right)")
      }
      let five = try frame(key("numberRowKey5", in: split), in: split)
      let six = try frame(key("numberRowKey6", in: split), in: split)
      XCTAssertEqual(six.minX - five.maxX, gap, accuracy: 1)
      // 逗号句号、删除留在右半外沿，Shift 和 Tab 留在左半外沿。
      XCTAssertGreaterThan(try frame(key("letterRowCommaKey", in: split), in: split).minX, five.maxX + gap)
      XCTAssertLessThan(try frame(key("shiftButton", in: split), in: split).maxX, five.maxX)
      XCTAssertLessThan(try frame(key("tabKey", in: split), in: split).maxX, five.maxX)

      let space = try frame(key("spaceKey", in: split), in: split)
      let splitSpace = try key("splitSpaceKey", in: split)
      XCTAssertFalse(splitSpace.isHidden)
      let splitSpaceFrame = frame(splitSpace, in: split)
      XCTAssertEqual(splitSpaceFrame.minX - space.maxX, gap, accuracy: 1)
      XCTAssertEqual(splitSpaceFrame.width, space.width, accuracy: 0.5)
      XCTAssertGreaterThanOrEqual(space.width, 44)
      XCTAssertEqual(splitSpace.accessibilityLabel, "空格")

      let splitHeight = try XCTUnwrap(split.view.constraints.first { $0.identifier == "keyboardHeight" }).constant
      XCTAssertEqual(splitHeight, wholeHeight, "the keyboard keeps its height")
    }
  }

  @MainActor
  func testHiddenLanguageKeyExpandsBothTabletSpacesWithoutMovingTheSplitGap() throws {
    let previous = KeyboardLayoutPreference.hideLanguageKey
    defer { KeyboardLayoutPreference.hideLanguageKey = previous }
    try withSplitPreferences(scheme: .quanpin) {
      KeyboardLayoutPreference.tabletSplit = true
      KeyboardLayoutPreference.hideLanguageKey = false
      let original = splitTestController()
      let originalSpace = try frame(key("spaceKey", in: original), in: original)
      KeyboardLayoutPreference.hideLanguageKey = true
      let expanded = splitTestController()
      XCTAssertTrue(try key("bottomLanguageKey", in: expanded).isHidden)
      let space = try frame(key("spaceKey", in: expanded), in: expanded)
      let right = try frame(key("splitSpaceKey", in: expanded), in: expanded)
      let rowWidth = expanded.view.bounds.width - 2 * KeyboardFormFactor.tablet.padding.leading
      XCTAssertGreaterThan(space.width, originalSpace.width)
      XCTAssertEqual(right.width, space.width, accuracy: 0.5)
      XCTAssertEqual(right.minX - space.maxX, rowWidth * KeyboardSplitLayout.gapRatio, accuracy: 1)
      XCTAssertGreaterThanOrEqual(space.width, 44)
    }
  }

  /// 竖屏、手机、iPad 的浮动键盘（compact 宽度）都不分，开关开着也一样。
  @MainActor
  func testPortraitPhonesAndFloatingKeyboardsStayWhole() throws {
    try withSplitPreferences(scheme: .quanpin) {
      KeyboardLayoutPreference.tabletSplit = true
      for (idiom, sizeClass, landscape) in [
        (UIUserInterfaceIdiom.pad, UIUserInterfaceSizeClass.regular, false),
        (.pad, .compact, true),
        (.phone, .compact, true),
      ] {
        let controller = splitTestController(idiom: idiom, horizontalSizeClass: sizeClass, landscape: landscape)
        XCTAssertTrue(visibleGaps(in: controller).isEmpty, "\(idiom.rawValue) \(sizeClass.rawValue) \(landscape)")
        XCTAssertTrue(try key("splitSpaceKey", in: controller).isHidden)
      }
    }
  }

  /// 九键、全拼 14 键、笔画、手写、注音大千和假名九键横屏也不分。注音和笔画要有各自的语言词库才会出现，没有暂存词库的运行跳过这两个。
  @MainActor
  func testNonLetterLayoutsStayWhole() throws {
    for scheme in [ChineseInputScheme.nineKey, .fourteenKey, .stroke, .handwriting, .zhuyin, .japaneseNineKey] {
      try withSplitPreferences(scheme: scheme) {
        guard InputSchemePreference.scheme == scheme else { return }
        KeyboardLayoutPreference.tabletSplit = true
        let controller = splitTestController()
        XCTAssertTrue(visibleGaps(in: controller).isEmpty, scheme.rawValue)
        XCTAssertTrue(try key("splitSpaceKey", in: controller).isHidden, scheme.rawValue)
      }
    }
  }

  /// 旋转、开关在键盘显示时改变、切到 123 符号页、关掉数字行、微软双拼多出 `;`：分离状态都跟着当前情况走。
  @MainActor
  func testSplitFollowsRotationTheSwitchAndTheLayer() throws {
    try withSplitPreferences(scheme: .microsoft) {
      KeyboardLayoutPreference.tabletSplit = true
      let controller = splitTestController()
      let gap = (controller.view.bounds.width - 2 * KeyboardFormFactor.tablet.padding.leading) * KeyboardSplitLayout.gapRatio
      XCTAssertFalse(try key("splitSpaceKey", in: controller).isHidden)
      // 微软双拼的 `;` 归右半，g | h 的位置不变。
      let semicolon = try key("microsoftFinalKey", in: controller)
      XCTAssertFalse(semicolon.isHidden)
      let g = try frame(letter("g", in: controller), in: controller)
      XCTAssertEqual(try frame(letter("h", in: controller), in: controller).minX - g.maxX, gap, accuracy: 1)
      XCTAssertEqual(frame(semicolon, in: controller).width, try frame(letter("h", in: controller), in: controller).width, accuracy: 0.5)

      // 转到竖屏：iPad 旋转时 size class 不变，靠布局时重新核对。
      controller.traitOverrides.verticalSizeClass = .regular
      relayout(controller)
      XCTAssertTrue(visibleGaps(in: controller).isEmpty)
      XCTAssertTrue(try key("splitSpaceKey", in: controller).isHidden)
      controller.traitOverrides.verticalSizeClass = .compact
      relayout(controller)
      XCTAssertEqual(visibleGaps(in: controller).count, 5)

      // 开关在键盘显示时被关掉，下一次布局就收起中缝。
      KeyboardLayoutPreference.tabletSplit = false
      relayout(controller)
      XCTAssertTrue(visibleGaps(in: controller).isEmpty)
      KeyboardLayoutPreference.tabletSplit = true
      relayout(controller)
      XCTAssertEqual(visibleGaps(in: controller).count, 5)

      // 中文和英文的 123 都打开数字九宫格，保持完整网格不分；英文 #+= 页仍分开，补充行按 12345 | 67890 分。
      try key("layoutToggleButton", in: controller).sendActions(for: .primaryActionTriggered)
      controller.view.layoutIfNeeded()
      XCTAssertTrue(visibleGaps(in: controller).isEmpty)
      XCTAssertFalse(try key("nineKey1", in: controller).isHidden)
      try key("layoutToggleButton", in: controller).sendActions(for: .primaryActionTriggered)
      try key("bottomLanguageKey", in: controller).sendActions(for: .primaryActionTriggered)
      try key("layoutToggleButton", in: controller).sendActions(for: .primaryActionTriggered)
      controller.view.layoutIfNeeded()
      XCTAssertTrue(visibleGaps(in: controller).isEmpty, "the English number pad is not split either")
      XCTAssertFalse(try key("nineKey1", in: controller).isHidden)
      try key("numberPadMoreSymbols", in: controller).sendActions(for: .primaryActionTriggered)
      controller.view.layoutIfNeeded()
      XCTAssertEqual(visibleGaps(in: controller).count, 5, "补充行、三行英文符号与底行均保留中缝")
      let five = try frame(titled("5", in: controller), in: controller)
      let six = try frame(titled("6", in: controller), in: controller)
      XCTAssertEqual(six.minX - five.maxX, gap, accuracy: 1)
      try key("layoutToggleButton", in: controller).sendActions(for: .primaryActionTriggered)
      controller.view.layoutIfNeeded()

      try key("bottomLanguageKey", in: controller).sendActions(for: .primaryActionTriggered)

      // 关掉数字行与 Tab 键后字母照样分开。
      KeyboardLayoutPreference.tabletFullKeys = false
      let plain = splitTestController()
      XCTAssertTrue(try view("numberRow", in: plain).isHidden)
      XCTAssertEqual(visibleGaps(in: plain).count, 4, "three letter rows and the bottom row")
      let t = try frame(letter("t", in: plain), in: plain)
      XCTAssertEqual(try frame(letter("y", in: plain), in: plain).minX - t.maxX, gap, accuracy: 1)
    }
  }

  @MainActor
  func testSplitDuplicatesUseTheRightEdgeOfTheGapAndFollowOrientation() throws {
    let keyName = KeyboardLayoutPreference.splitLetterDuplicatesDocumentKey
    let previous = MetasequoiaInputSessionBridge.loadSharedPreferences()?[keyName] as? Bool ?? false
    defer { KeyboardLayoutPreference.saveSplitLetterDuplicates(previous) }
    try withSplitPreferences(scheme: .shuangpin) {
      KeyboardLayoutPreference.phoneLandscapeSplit = true
      KeyboardLayoutPreference.tabletSplit = true
      for idiom in [UIUserInterfaceIdiom.phone, .pad] {
        XCTAssertTrue(KeyboardLayoutPreference.saveSplitLetterDuplicates(false))
        let phone = idiom == .phone
        let sizeClass: UIUserInterfaceSizeClass = phone ? .compact : .regular
        let controller = splitTestController(idiom: idiom, horizontalSizeClass: sizeClass, width: phone ? 662 : nil)
        controller.view.frame.size.height = KeyboardViewController.keyboardHeight(
          phone ? .phone : .tablet, landscape: true, numberRow: !phone)
        controller.viewWillAppear(false)
        relayout(controller)
        let originalG = try letter("g", in: controller)
        let originalV = try letter("v", in: controller)
        let g = try key("splitDuplicate.g", in: controller)
        let v = try key("splitDuplicate.v", in: controller)
        let beforeWidth = frame(originalG, in: controller).width
        XCTAssertTrue(g.isHidden)
        XCTAssertTrue(v.isHidden)
        XCTAssertTrue(KeyboardLayoutPreference.saveSplitLetterDuplicates(true))
        relayout(controller)

        for (original, copy, next) in [(originalG, g, "h"), (originalV, v, "b")] {
          let originalFrame = frame(original, in: controller)
          let duplicateFrame = frame(copy, in: controller)
          let nextFrame = try frame(letter(next, in: controller), in: controller)
          XCTAssertFalse(copy.isHidden)
          XCTAssertEqual(original.configuration?.title, copy.configuration?.title)
          XCTAssertEqual(original.accessibilityLabel, copy.accessibilityLabel)
          XCTAssertEqual(originalFrame.width, duplicateFrame.width, accuracy: 0.5)
          XCTAssertGreaterThan(duplicateFrame.minX, originalFrame.maxX)
          XCTAssertEqual(nextFrame.minX - duplicateFrame.maxX, CGFloat(KeyboardLayoutPreference.keySpacing), accuracy: 1)
          XCTAssertTrue(controller.view.hitTest(CGPoint(x: duplicateFrame.midX, y: duplicateFrame.midY), with: nil) === copy)
        }
        XCTAssertEqual(frame(originalG, in: controller).width, beforeWidth, accuracy: 0.5)

        let area = try XCTUnwrap(descendants(controller.view).first { $0 is KeyAreaStackView } as? KeyAreaStackView)
        let data = try XCTUnwrap(controller.keyGeometryExport)
        let geometry = try XCTUnwrap(try JSONSerialization.jsonObject(with: data) as? [String: Any])
        let duplicates = try XCTUnwrap(geometry["duplicates"] as? [[Any]])
        XCTAssertEqual(duplicates.compactMap { $0.first as? String }, ["g", "v"])
        XCTAssertEqual((geometry["keys"] as? [[Double]])?.count, 26)
        for (entry, copy) in zip(duplicates, [g, v]) {
          let duplicateFrame = KeyAreaStackView.layoutFrame(of: copy, in: area)
          let touchKey = try XCTUnwrap(copy as? KeyboardKeyButton)
          let extent = try XCTUnwrap(entry[1] as? Double)
          XCTAssertEqual(extent, Double(duplicateFrame.midX), accuracy: 0.1)
          touchKey.touchDownLocation = CGPoint(x: duplicateFrame.midX, y: duplicateFrame.midY)
          touchKey.sendActions(for: .primaryActionTriggered)
        }
        let preedit = try key("preeditButton", in: controller).accessibilityValue ?? ""
        XCTAssertEqual(preedit.filter { $0.isASCII && $0.isLetter }, "gv")
        XCTAssertEqual(controller.touchCharacterCount, 2)
        XCTAssertEqual(controller.keyGeometryRegistration.id, 1)

        controller.traitOverrides.verticalSizeClass = .regular
        relayout(controller)
        XCTAssertTrue(g.isHidden)
        XCTAssertTrue(v.isHidden)
        XCTAssertTrue(visibleGaps(in: controller).isEmpty)
      }
    }
  }

  @MainActor
  func testSplitDuplicatesKeepTheSemicolonAndLeaveTheNumberLayerWhole() throws {
    let keyName = KeyboardLayoutPreference.splitLetterDuplicatesDocumentKey
    let previous = MetasequoiaInputSessionBridge.loadSharedPreferences()?[keyName] as? Bool ?? false
    defer { KeyboardLayoutPreference.saveSplitLetterDuplicates(previous) }
    try withSplitPreferences(scheme: .microsoft) {
      KeyboardLayoutPreference.tabletSplit = true
      XCTAssertTrue(KeyboardLayoutPreference.saveSplitLetterDuplicates(true))
      let controller = splitTestController()
      XCTAssertFalse(try key("microsoftFinalKey", in: controller).isHidden)
      XCTAssertFalse(try key("splitDuplicate.g", in: controller).isHidden)
      XCTAssertFalse(try key("splitDuplicate.v", in: controller).isHidden)
      try key("layoutToggleButton", in: controller).sendActions(for: .primaryActionTriggered)
      relayout(controller)
      XCTAssertTrue(try key("splitDuplicate.v", in: controller).isHidden)
      XCTAssertTrue(visibleGaps(in: controller).isEmpty)
    }
  }

  @MainActor
  private func withSplitPreferences(scheme: ChineseInputScheme, _ body: () throws -> Void) throws {
    enableAllInputSchemes()
    let defaults = KeyboardLayoutPreference.defaults
    let keys = [KeyboardLayoutPreference.tabletSplitKey, KeyboardLayoutPreference.phoneLandscapeSplitKey,
                KeyboardLayoutPreference.splitLetterDuplicatesKey,
                KeyboardLayoutPreference.tabletFullKeysKey,
                KeyboardLayoutPreference.keySpacingKey, KeyboardLayoutPreference.rowSpacingKey]
    let stored = keys.map { defaults.object(forKey: $0) }
    let previousScheme = InputSchemePreference.scheme
    defer {
      for (key, value) in zip(keys, stored) { defaults.set(value, forKey: key) }
      InputSchemePreference.scheme = previousScheme
    }
    keys.forEach { defaults.removeObject(forKey: $0) }
    InputSchemePreference.scheme = scheme
    try body()
  }

  /// 测试里的控制器没有窗口场景，横屏用 compact 的竖直 size class 模拟（见 `KeyboardViewController.isLandscape`）。
  @MainActor
  private func splitTestController(
    idiom: UIUserInterfaceIdiom = .pad, horizontalSizeClass: UIUserInterfaceSizeClass = .regular, landscape: Bool = true,
    width explicitWidth: CGFloat? = nil
  ) -> KeyboardViewController {
    let controller = KeyboardViewController()
    controller.traitOverrides.userInterfaceIdiom = idiom
    controller.traitOverrides.horizontalSizeClass = horizontalSizeClass
    controller.traitOverrides.verticalSizeClass = landscape ? .compact : .regular
    controller.loadViewIfNeeded()
    let width: CGFloat = explicitWidth ?? (idiom == .phone ? 852 : (landscape ? 1194 : 834))
    let height = KeyboardViewController.keyboardHeight(.tablet, landscape: true, numberRow: true)
    controller.view.frame = CGRect(x: 0, y: 0, width: width, height: height)
    controller.view.layoutIfNeeded()
    return controller
  }

  private func relayout(_ controller: KeyboardViewController) {
    controller.view.setNeedsLayout()
    controller.view.layoutIfNeeded()
    controller.view.layoutIfNeeded()
  }

  /// 正在显示的中缝：自己和所在的那一排都没有隐藏。
  private func visibleGaps(in controller: KeyboardViewController) -> [UIView] {
    descendants(controller.view).filter {
      $0.accessibilityIdentifier == "splitKeyboardGap" && !$0.isHidden && $0.superview?.isHidden == false
    }
  }

  private func letter(_ lowercase: String, in controller: KeyboardViewController) throws -> UIButton {
    try titled(lowercase, in: controller)
  }

  /// 键面是 `title`（不分大小写）而且整条父链都没隐藏的那个键。
  private func titled(_ title: String, in controller: KeyboardViewController) throws -> UIButton {
    try XCTUnwrap(descendants(controller.view).first { view in
      guard let button = view as? UIButton, button.configuration?.title?.lowercased() == title else { return false }
      var node: UIView? = button
      while let current = node, current !== controller.view {
        if current.isHidden { return false }
        node = current.superview
      }
      return true
    } as? UIButton, "no visible key \(title)")
  }

  private func frame(_ view: UIView, in controller: KeyboardViewController) -> CGRect {
    view.convert(view.bounds, to: controller.view)
  }

  private func tabletController() -> KeyboardViewController {
    let tablet = KeyboardViewController()
    tablet.traitOverrides.userInterfaceIdiom = .pad
    tablet.traitOverrides.horizontalSizeClass = .regular
    tablet.loadViewIfNeeded()
    tablet.view.frame = CGRect(x: 0, y: 0, width: 1032, height: 440)
    tablet.view.layoutIfNeeded()
    return tablet
  }

  private func view(_ identifier: String, in controller: KeyboardViewController) throws -> UIView {
    try XCTUnwrap(descendants(controller.view).first { $0.accessibilityIdentifier == identifier })
  }

  /// 手机上第三排没有逗号句号;平板上有,并且中文模式下键面是中文标点。
  func testTabletLetterRowCarriesCommaAndFullStop() throws {
    let phone = KeyboardViewController()
    phone.loadViewIfNeeded()
    phone.view.frame = CGRect(x: 0, y: 0, width: 440, height: 292)
    phone.view.layoutIfNeeded()
    XCTAssertTrue(try key("letterRowCommaKey", in: phone).isHidden)
    XCTAssertTrue(try key("letterRowPeriodKey", in: phone).isHidden)

    let tablet = KeyboardViewController()
    tablet.traitOverrides.userInterfaceIdiom = .pad
    tablet.traitOverrides.horizontalSizeClass = .regular
    tablet.loadViewIfNeeded()
    tablet.view.frame = CGRect(x: 0, y: 0, width: 1032, height: 380)
    tablet.view.layoutIfNeeded()
    let comma = try key("letterRowCommaKey", in: tablet)
    XCTAssertFalse(comma.isHidden)
    XCTAssertFalse(try key("letterRowPeriodKey", in: tablet).isHidden)
    XCTAssertEqual(comma.configuration?.title, "，")

    let phoneHeight = try XCTUnwrap(phone.view.constraints.first { $0.identifier == "keyboardHeight" }).constant
    let tabletHeight = try XCTUnwrap(tablet.view.constraints.first { $0.identifier == "keyboardHeight" }).constant
    XCTAssertGreaterThan(tabletHeight, phoneHeight)
  }

  private func key(_ identifier: String, in controller: KeyboardViewController) throws -> UIButton {
    try XCTUnwrap(descendants(controller.view).first { $0.accessibilityIdentifier == identifier } as? UIButton)
  }

  private func descendants(_ view: UIView) -> [UIView] {
    [view] + view.subviews.flatMap { descendants($0) }
  }
}
