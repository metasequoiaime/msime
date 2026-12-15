import XCTest

final class SettingsWebDAVUITests: XCTestCase {
  @MainActor
  func testSignedOutCanSaveAnOfflineConnectionAndStopSync() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.tabBars.buttons["我的"].tap()
    let loginAlert = app.alerts["账号与登录"]
    if loginAlert.waitForExistence(timeout: 3) { loginAlert.buttons["好"].tap() }

    let entry = app.buttons["accountSettingsWebDAV"]
    for _ in 0..<4 where !entry.isHittable { app.swipeUp() }
    XCTAssertTrue(entry.isHittable)
    attach(app.screenshot(), name: "我的同步入口")
    entry.tap()

    let configure = app.buttons["settingsWebDAVConfigure"]
    XCTAssertTrue(configure.waitForExistence(timeout: 5))
    configure.tap()
    let url = app.textFields["settingsWebDAVURL"]
    XCTAssertTrue(url.waitForExistence(timeout: 5))
    url.tap()
    url.typeText("https://dav.example.test")
    let username = app.textFields["settingsWebDAVUsername"]
    username.tap()
    username.typeText("synthetic-user")
    let password = app.secureTextFields["settingsWebDAVPassword"]
    password.tap()
    password.typeText("synthetic-password")
    app.buttons["settingsWebDAVSave"].tap()

    let register = app.buttons["settingsWebDAVRegister"]
    XCTAssertTrue(register.waitForExistence(timeout: 5))
    let sync = app.buttons["settingsWebDAVSyncNow"]
    XCTAssertTrue(sync.exists)
    XCTAssertFalse(sync.isEnabled)
    attach(app.screenshot(), name: "WebDAV 设置同步")

    app.buttons["settingsWebDAVClearConnection"].tap()
    app.alerts["清除 WebDAV 连接？"].buttons["清除"].tap()
    XCTAssertTrue(configure.waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["设置 WebDAV 网盘"].waitForExistence(timeout: 5))
    XCTAssertFalse(register.exists)
  }

  @MainActor
  private func attach(_ screenshot: XCUIScreenshot, name: String) {
    let attachment = XCTAttachment(screenshot: screenshot)
    attachment.name = name
    attachment.lifetime = .keepAlways
    add(attachment)
  }
}
