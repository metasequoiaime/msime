import UIKit
import XCTest

/// 云候选、AI 候选晚到时候选条留在用户滑到的地方；用户自己的输入照旧回到开头。
@MainActor
final class CandidateScrollAnchorTests: XCTestCase {
  private let words = ["合成词甲", "合成词乙", "合成词丙", "合成词丁", "合成词戊", "合成词己", "合成词庚", "合成词辛", "合成词壬"]

  override func setUp() {
    super.setUp()
    enableAllInputSchemes()
  }

  private func nodes(_ view: UIView) -> [UIView] { [view] + view.subviews.flatMap { nodes($0) } }

  private func keyboard() -> KeyboardViewController {
    let previous = InputSchemePreference.scheme
    InputSchemePreference.scheme = .quanpin
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: 320, height: KeyboardViewController.defaultKeyboardHeight)
    controller.viewWillAppear(false)
    addTeardownBlock {
      controller.viewDidDisappear(false)
      InputSchemePreference.scheme = previous
    }
    return controller
  }

  private func snapshot(_ words: [String], sources: [Int]? = nil, preedit: String = "hecheng") -> MetasequoiaInputSnapshot {
    MetasequoiaInputSnapshot(
      isHandled: true, preedit: preedit, reading: preedit, candidates: words,
      candidateSources: sources ?? words.map { _ in 0 }, candidatePageCount: 1,
      editingText: preedit, caretPosition: preedit.utf8.count)
  }

  private func chip(showing word: String, in controller: KeyboardViewController) throws -> UIButton {
    try XCTUnwrap(nodes(controller.view).compactMap { $0 as? UIButton }.first {
      $0.accessibilityIdentifier?.hasPrefix("candidate-") == true && !$0.isHidden
        && $0.accessibilityLabel?.contains(word) == true
    })
  }

  private func strip(of controller: KeyboardViewController) throws -> UIScrollView {
    try XCTUnwrap(nodes(controller.view).compactMap { $0 as? CandidateScrollView }.first)
  }

  /// 画出九个候选，把第三个滑到可视区左边、露出大半。
  private func scrolledKeyboard() throws -> (KeyboardViewController, UIScrollView, CGFloat) {
    let controller = keyboard()
    controller.render(snapshot(words))
    controller.view.layoutIfNeeded()
    let scroll = try strip(of: controller)
    let third = try chip(showing: words[2], in: controller)
    scroll.setContentOffset(CGPoint(x: third.convert(third.bounds, to: scroll).minX + 8, y: 0), animated: false)
    XCTAssertGreaterThan(scroll.contentOffset.x, 8, "候选条要滑得动，这项测试才有意义")
    return (controller, scroll, third.convert(third.bounds, to: controller.view).minX)
  }

  func testALateCandidateInFrontLeavesTheVisibleOneInPlace() throws {
    let (controller, _, left) = try scrolledKeyboard()
    controller.renderLateCandidates(snapshot(["合成云词"] + words, sources: [2] + words.map { _ in 0 }))
    controller.view.layoutIfNeeded()
    let third = try chip(showing: words[2], in: controller)
    XCTAssertEqual(third.accessibilityIdentifier, "candidate-4")
    XCTAssertEqual(third.convert(third.bounds, to: controller.view).minX, left, accuracy: 1)
  }

  func testALateListWithoutTheVisibleCandidateStartsOver() throws {
    let (controller, scroll, _) = try scrolledKeyboard()
    controller.renderLateCandidates(snapshot(words.filter { $0 != words[2] }))
    controller.view.layoutIfNeeded()
    XCTAssertEqual(scroll.contentOffset.x, 0, accuracy: 0.5)
  }

  func testTypingStillReturnsToTheStart() throws {
    let (controller, scroll, _) = try scrolledKeyboard()
    controller.renderLateCandidates(snapshot(words))
    XCTAssertGreaterThan(scroll.contentOffset.x, 8, "候选没变时留在原处")
    controller.render(snapshot(words, preedit: "hechengc"))
    XCTAssertEqual(scroll.contentOffset.x, 0, accuracy: 0.5)
  }

  func testAStripAtTheStartShowsTheLateCandidate() throws {
    let controller = keyboard()
    controller.render(snapshot(words))
    controller.view.layoutIfNeeded()
    controller.renderLateCandidates(snapshot(["合成云词"] + words, sources: [2] + words.map { _ in 0 }))
    XCTAssertEqual(try strip(of: controller).contentOffset.x, 0, accuracy: 0.5)
  }
}
