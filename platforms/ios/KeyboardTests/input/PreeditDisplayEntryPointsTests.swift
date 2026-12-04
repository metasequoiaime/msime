import UIKit
import XCTest

/// 「编码显示」（内嵌 / 编码栏）在键盘里的两个新入口——工具栏按钮和上下滑动作——改的是同一个值，
/// 与设置 → 候选 里的那一项、功能菜单的「编码栏」图块一致；
/// 以及上下滑动作「上一个输入方式」怎么记最近的方案、怎么在两个方案之间来回切。
@MainActor
final class PreeditDisplayEntryPointsTests: XCTestCase {
  override func setUp() {
    super.setUp()
    enableAllInputSchemes()
    let mode = PreeditDisplayPreference.mode
    let preedit = TouchToolbarLocalPreference.preedit
    let previous = InputSchemePreference.previousScheme
    let table = KeyboardLayoutPreference.defaults.data(forKey: LetterSwipePreference.key)
    let swipeSymbols = KeyboardLayoutPreference.swipeSymbols
    addTeardownBlock {
      PreeditDisplayPreference.mode = mode
      TouchToolbarLocalPreference.preedit = preedit
      InputSchemePreference.previousScheme = previous
      if let table { KeyboardLayoutPreference.defaults.set(table, forKey: LetterSwipePreference.key) }
      else { KeyboardLayoutPreference.defaults.removeObject(forKey: LetterSwipePreference.key) }
      KeyboardLayoutPreference.swipeSymbols = swipeSymbols
    }
    PreeditDisplayPreference.mode = .inline
    TouchToolbarLocalPreference.preedit = false
    KeyboardLayoutPreference.swipeSymbols = true
    KeyboardLayoutPreference.swipeSymbolsDirection = .up
    LetterSwipePreference.reset()
  }

  // MARK: - 工具栏按钮

  /// 「编码显示」按钮跟着本机开关排在工具栏上（缺省开，与常用语、输入方式一样）；在「键盘工具栏」里关掉后不画。
  /// 点一下从内嵌切到编码栏，再点一下切回来，键面上的字跟着变（嵌 / 栏），与 简/繁、全/半 同一套开关样式。
  func testTheToolbarButtonTogglesTheEncodingDisplay() throws {
    TouchToolbarLocalPreference.preedit = false
    let hidden = keyboard()
    XCTAssertTrue(try button("preeditShortcut", in: hidden).isHidden, "关掉后不排进工具栏")

    TouchToolbarLocalPreference.preedit = true
    let controller = keyboard()
    let button = try self.button("preeditShortcut", in: controller)
    XCTAssertFalse(button.isHidden)
    XCTAssertEqual(button.configuration?.title, "嵌")
    XCTAssertEqual(button.accessibilityValue, "内嵌模式")

    button.sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
    XCTAssertEqual(PreeditDisplayPreference.mode, .bar)
    XCTAssertEqual(button.configuration?.title, "栏")
    XCTAssertEqual(button.accessibilityValue, "编码栏模式")

    button.sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
    XCTAssertEqual(PreeditDisplayPreference.mode, .inline)
    XCTAssertEqual(button.configuration?.title, "嵌")
  }

  // MARK: - 上下滑动作

  /// 字母键下滑配成「切换编码显示」：滑一下就在两种模式之间切，与工具栏按钮、设置里的那一项是同一个值。
  func testTheSwipeActionTogglesTheEncodingDisplay() throws {
    LetterSwipePreference.set(LetterSwipeBinding(action: .preeditDisplay), letter: "q", direction: .down)
    let controller = keyboard()
    let q = try key(labelled: "字母 Q", in: controller)
    XCTAssertEqual(q.swipeActions?(.down), .preeditDisplay)

    q.onSwipeAction?(.preeditDisplay, .down)
    XCTAssertEqual(PreeditDisplayPreference.mode, .bar)
    q.onSwipeAction?(.preeditDisplay, .down)
    XCTAssertEqual(PreeditDisplayPreference.mode, .inline)
  }

  /// 「上一个输入方式」切回记下的那个方案；换掉的方案又成了「上一个」，所以再滑一次就滑回来。
  func testThePreviousSchemeSwipeSwitchesBackAndForth() throws {
    InputSchemePreference.previousScheme = .quanpin
    let controller = keyboard(scheme: .shuangpin)
    var q = try key(labelled: "字母 Q", in: controller)

    q.onSwipeAction?(.previousScheme, .down)
    controller.view.layoutIfNeeded()
    XCTAssertEqual(controller.inputScheme, .quanpin, "切回记下的那个方案")
    XCTAssertEqual(InputSchemePreference.previousScheme, .shuangpin, "换掉的方案成了新的「上一个」")

    q = try key(labelled: "字母 Q", in: controller)
    q.onSwipeAction?(.previousScheme, .down)
    controller.view.layoutIfNeeded()
    XCTAssertEqual(controller.inputScheme, .shuangpin, "再滑一次就在两个方案之间来回切")
    XCTAssertEqual(InputSchemePreference.previousScheme, .quanpin)
  }

  /// 记下的方案已经被用户关掉时不乱切：保持当前方案，只给一条提示。
  func testThePreviousSchemeSwipeDoesNothingWhenThatSchemeIsNoLongerOffered() throws {
    let controller = keyboard(scheme: .quanpin)
    InputSchemePreference.previousScheme = .cantonese
    // 粤拼不在这一轮可用的方案里：动作只提示，不换方案。
    let savedEnabled = InputSchemePreference.enabledSchemes
    InputSchemePreference.enabledSchemes = savedEnabled.filter { $0 != .cantonese && $0 != .cantoneseShuangpin }
    addTeardownBlock { InputSchemePreference.enabledSchemes = savedEnabled }
    XCTAssertFalse(InputSchemePreference.offeredSchemes.contains(.cantonese))

    let q = try key(labelled: "字母 Q", in: controller)
    q.onSwipeAction?(.previousScheme, .down)
    XCTAssertEqual(controller.inputScheme, .quanpin)
  }

  // MARK: - 偏好

  /// 「上一个输入方式」存在 App Group 里，键盘扩展重启后仍然有效；清掉就回到没有可切的状态。
  func testThePreviousSchemePersistsInTheAppGroup() {
    InputSchemePreference.previousScheme = .nineKeyShuangpin
    XCTAssertEqual(InputSchemePreference.previousScheme, .nineKeyShuangpin)
    InputSchemePreference.previousScheme = nil
    XCTAssertNil(InputSchemePreference.previousScheme)
  }

  /// 两个新动作在设置页的滑动动作列表里带名字：全名写清楚切的是什么，键面提示用短名。
  func testTheNewSwipeActionsHaveNamesForSettingsAndKeyHints() {
    XCTAssertEqual(LetterSwipeAction.preeditDisplay.title(), "切换编码显示（内嵌 / 编码栏）")
    XCTAssertEqual(LetterSwipeAction.preeditDisplay.shortTitle(), "编码")
    XCTAssertEqual(LetterSwipeAction.previousScheme.title(), "上一个输入方式")
    XCTAssertEqual(LetterSwipeAction.previousScheme.shortTitle(), "上一种")
    XCTAssertTrue(LetterSwipeAction.allCases.contains(.preeditDisplay))
    XCTAssertTrue(LetterSwipeAction.allCases.contains(.previousScheme))
  }

  // MARK: - 辅助

  private func keyboard(scheme: ChineseInputScheme = .quanpin) -> KeyboardViewController {
    let previous = InputSchemePreference.scheme
    addTeardownBlock { InputSchemePreference.scheme = previous }
    InputSchemePreference.scheme = scheme
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: 414, height: KeyboardViewController.defaultKeyboardHeight)
    controller.view.layoutIfNeeded()
    return controller
  }

  private func key(labelled label: String, in controller: UIViewController) throws -> KeyboardKeyButton {
    try XCTUnwrap(nodes(controller.view).first { $0.accessibilityLabel == label } as? KeyboardKeyButton,
                  "No key labelled \(label).")
  }

  private func button(_ identifier: String, in controller: UIViewController) throws -> UIButton {
    try XCTUnwrap(nodes(controller.view).first { $0.accessibilityIdentifier == identifier } as? UIButton,
                  "No button with accessibility identifier \(identifier).")
  }

  private func nodes(_ view: UIView) -> [UIView] { [view] + view.subviews.flatMap(nodes) }
}
