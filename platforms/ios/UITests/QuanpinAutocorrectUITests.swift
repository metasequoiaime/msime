import XCTest

final class QuanpinAutocorrectUITests: XCTestCase {
  /// 四项从原生设置逐项写入，退出 App 后仍可单独读回。
  @MainActor
  func testQuanpinAutocorrectControlsPersistIndependently() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    openInput(app)
    let language = app.buttons["inputLanguage_mandarin"]
    reveal(language, in: app)
    language.tap()
    let quanpin = app.buttons["inputScheme_quanpin"]
    reveal(quanpin, in: app)
    quanpin.tap()

    let neighbor = app.switches["autocorrect_neighbor"]
    let transposition = app.switches["autocorrect_transposition"]
    let missing = app.switches["autocorrect_missing"]
    let extra = app.switches["autocorrect_extra"]
    let controls = [neighbor, transposition, missing, extra]
    reveal(extra, in: app)
    for control in controls { XCTAssertTrue(control.isHittable, control.identifier) }
    for control in controls { set(control, to: true) }
    let image = XCTAttachment(screenshot: app.screenshot())
    image.name = "全拼四项纠错开关"
    image.lifetime = .keepAlways
    add(image)

    set(neighbor, to: false)
    set(transposition, to: false)
    XCTAssertEqual(missing.value as? String, "1")
    XCTAssertEqual(extra.value as? String, "1")
    set(extra, to: false)

    app.terminate()
    app.launch()
    openInput(app)
    reveal(extra, in: app)
    XCTAssertEqual(controls.map { $0.value as? String }, ["0", "0", "1", "0"])
    for control in controls { set(control, to: true) }
  }

  @MainActor
  private func openInput(_ app: XCUIApplication) {
    let settings = app.buttons["inputSettingsLink"]
    reveal(settings, in: app)
    settings.tap()
    XCTAssertTrue(app.navigationBars["输入"].waitForExistence(timeout: 10))
  }

  @MainActor
  private func reveal(_ control: XCUIElement, in app: XCUIApplication) {
    for _ in 0..<10 where !control.isHittable { app.swipeUp(velocity: .slow) }
    XCTAssertTrue(control.isHittable, "\(control.identifier) 不在可触达区域")
  }

  @MainActor
  private func set(_ control: XCUIElement, to enabled: Bool) {
    let value = enabled ? "1" : "0"
    if control.value as? String != value {
      control.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    }
    let written = XCTNSPredicateExpectation(predicate: NSPredicate(format: "value == %@", value), object: control)
    XCTAssertEqual(XCTWaiter.wait(for: [written], timeout: 5), .completed, control.identifier)
  }
}
