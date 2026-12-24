import UIKit
import XCTest

@MainActor
final class InputDiagnosticPolicyTests: XCTestCase {
  func testFailedLearningStaysOffTheCandidateStrip() {
    XCTAssertNil(InputDiagnosticPolicy.displayText(nil))
    // 回车上屏的原文进不了英文词库。
    XCTAssertNil(InputDiagnosticPolicy.displayText("English word could not be learned."))
    XCTAssertNil(InputDiagnosticPolicy.displayText("Unable to persist nine-key candidate position."))
  }

  func testUnavailableLocalDataIsReportedInChinese() {
    XCTAssertEqual(InputDiagnosticPolicy.displayText("Emoji database is unavailable."), "表情数据不可用")
    XCTAssertEqual(InputDiagnosticPolicy.displayText("Quick phrase database could not be queried."), "快捷短语查询失败")
  }

  func testOtherDiagnosticsAreUnchanged() {
    for text in ["一次最多输入 48 个按键，请先选择候选", "输入运行时尚未准备完成。", "database is locked"] {
      XCTAssertEqual(InputDiagnosticPolicy.displayText(text), text)
    }
  }

  func testTheKeyboardShowsTheFilteredText() throws {
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight)
    controller.viewWillAppear(false)
    addTeardownBlock { controller.viewDidDisappear(false) }
    func descendants(_ view: UIView) -> [UIView] { [view] + view.subviews.flatMap(descendants) }
    let label = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "diagnosticLabel" } as? UILabel)

    controller.render(MetasequoiaInputSnapshot(isHandled: true, diagnosticText: "Emoji database is unavailable."))
    XCTAssertFalse(label.isHidden)
    XCTAssertEqual(label.text, "表情数据不可用")

    controller.render(MetasequoiaInputSnapshot(isHandled: true, diagnosticText: "English word could not be learned."))
    XCTAssertTrue(label.isHidden, "候选条仍显示：\(label.text ?? "")")
  }
}
