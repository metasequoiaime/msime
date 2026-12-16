import ObjectiveC
import UIKit
import XCTest

/// 放大拼写编辑条和展开的候选网格不能同时开着。
///
/// 网格装在键区、顶边绑候选栏底边，编辑条也插在候选栏和键区之间；同时开着时编辑条压在网格第一行上，拼写和候选叠成两行字。
/// 两个方向都守住：打开编辑条收起网格，展开网格关上编辑条。
@MainActor
final class SpellingEditorPanelTests: XCTestCase {
  /// `text` 只放已上屏的文字，标记文本另记在 `marked`，取消标记时并进 `text`。
  private final class Document: NSObject, UITextDocumentProxy {
    var text = ""
    var marked = ""
    var documentContextBeforeInput: String? { text }
    var documentContextAfterInput: String? { nil }
    var selectedText: String? { nil }
    var documentInputMode: UITextInputMode? { nil }
    var documentIdentifier = UUID()
    var hasText: Bool { !text.isEmpty }
    func insertText(_ inserted: String) { marked = ""; text += inserted }
    func deleteBackward() { if !text.isEmpty { text.removeLast() } }
    func adjustTextPosition(byCharacterOffset offset: Int) {}
    func setMarkedText(_ markedText: String, selectedRange: NSRange) { marked = markedText }
    func unmarkText() { text += marked; marked = "" }
  }

  /// 展开网格、选掉「我」：剩下的 `shi` 留在组字里，已选的那一段让读音位置成为可点的编辑入口。
  func testOpeningTheSpellingEditorClosesTheCandidateGrid() throws {
    let controller = try keyboard()
    type("woshi", in: controller)
    try button("expandCandidates", in: controller).sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
    XCTAssertNotNil(panel(in: controller))

    try panelCandidate("我", in: controller).sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
    XCTAssertNotNil(panel(in: controller), "只选掉一段、组字还在时网格留着")

    let preedit = try button("preeditButton", in: controller)
    XCTAssertFalse(preedit.isHidden, "已选的那一段要画在候选栏上，才能点开编辑条")
    XCTAssertEqual(preedit.accessibilityLabel, "编辑拼写")
    preedit.sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()

    XCTAssertNil(panel(in: controller), "编辑条打开时网格已经收起，两层不叠在一起")
    XCTAssertFalse(try editor(in: controller).isHidden)
  }

  /// 反向：编辑条开着时展开网格，编辑条让位，网格独占键区。
  func testExpandingTheGridClosesTheSpellingEditor() throws {
    let controller = try keyboard()
    type("woshi", in: controller)
    try button("expandCandidates", in: controller).sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
    try panelCandidate("我", in: controller).sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
    // 先收起网格，再单独打开编辑条。
    try button("expandCandidates", in: controller).sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
    XCTAssertNil(panel(in: controller))
    try button("preeditButton", in: controller).sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
    let bar = try editor(in: controller)
    XCTAssertFalse(bar.isHidden)

    try button("expandCandidates", in: controller).sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()

    XCTAssertNotNil(panel(in: controller))
    XCTAssertTrue(bar.isHidden, "网格展开时编辑条已经关上")
  }

  // MARK: - 辅助

  private func keyboard() throws -> KeyboardViewController {
    enableAllInputSchemes()
    let previous = InputSchemePreference.scheme
    addTeardownBlock { InputSchemePreference.scheme = previous }
    InputSchemePreference.scheme = .quanpin
    try attach(Document())
    let controller = KeyboardViewController()
    // 编辑条打开时键盘长高一行，窗口留出这段高度，约束不会因为挤不下而报冲突。
    let size = CGSize(width: 390, height: KeyboardViewController.defaultKeyboardHeight + 120)
    let window = UIWindow(frame: CGRect(origin: .zero, size: size))
    window.rootViewController = controller
    window.isHidden = false
    addTeardownBlock { window.isHidden = true }
    controller.view.frame = window.bounds
    controller.viewWillAppear(false)
    controller.view.layoutIfNeeded()
    return controller
  }

  private func type(_ letters: String, in controller: KeyboardViewController) {
    for letter in letters {
      (descendants(controller.view).first { $0.accessibilityLabel == "字母 \(String(letter).uppercased())" } as? UIButton)?
        .sendActions(for: .primaryActionTriggered)
    }
    controller.view.layoutIfNeeded()
  }

  private func descendants(_ view: UIView) -> [UIView] { [view] + view.subviews.flatMap { descendants($0) } }

  private func button(_ identifier: String, in controller: KeyboardViewController) throws -> UIButton {
    try XCTUnwrap(descendants(controller.view).first { $0.accessibilityIdentifier == identifier } as? UIButton,
                  "No button with accessibility identifier \(identifier).")
  }

  private func panel(in controller: KeyboardViewController) -> UIView? {
    descendants(controller.view).first { $0.accessibilityIdentifier == "candidatePanel" }
  }

  private func editor(in controller: KeyboardViewController) throws -> UIView {
    try XCTUnwrap(descendants(controller.view).first { $0.accessibilityIdentifier == "compositionEditorBar" },
                  "No composition editor bar in the keyboard.")
  }

  /// 网格只实例化可见格子：先滚到这个词条在完整答案里的位置，再取那个格子。读屏名称是「候选词 N：我」，标注接在后面。
  private func panelCandidate(_ word: String, in controller: KeyboardViewController) throws -> UIButton {
    let answer = try controller.session.allCandidates()
    let rows = try XCTUnwrap(answer["candidates"] as? [[String: Any]])
    let position = try XCTUnwrap(rows.firstIndex { ($0["text"] as? String) == word },
                                 "the answer has no candidate spelled \(word)")
    let panel = try XCTUnwrap(self.panel(in: controller))
    if let collection = descendants(panel).compactMap({ $0 as? UICollectionView }).first {
      collection.scrollToItem(at: IndexPath(item: position, section: 0), at: .centeredVertically, animated: false)
      collection.layoutIfNeeded()
    }
    return try XCTUnwrap(descendants(panel).compactMap { $0 as? UIButton }.first { button in
      guard button.accessibilityIdentifier?.hasPrefix("panelCandidate-") == true,
            let label = button.accessibilityLabel,
            let colon = label.firstIndex(of: "：") else { return false }
      let spoken = label[label.index(after: colon)...]
      return spoken == word || spoken.hasPrefix(word + "，")
    }, "the grid has no entry spelled \(word)")
  }

  /// 用例期间让 `textDocumentProxy` 返回内存里的文档。
  private func attach(_ document: Document) throws {
    try replace(#selector(getter: UIInputViewController.textDocumentProxy), with: { (_: AnyObject) -> AnyObject in document } as @convention(block) (AnyObject) -> AnyObject)
  }

  private func replace(_ selector: Selector, with block: Any) throws {
    let inherited = try XCTUnwrap(class_getInstanceMethod(UIInputViewController.self, selector))
    let original = method_getImplementation(inherited)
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
