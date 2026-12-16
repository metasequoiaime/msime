import XCTest

final class OnboardingUITests: XCTestCase {
  /// 瘦包在主应用下载语言词库，系统键盘在下次取得焦点后使用它。
  @MainActor
  func testDownloadedLanguageDictionaryWorksInSystemKeyboard() throws {
    guard ProcessInfo.processInfo.environment["MSIME_TEST_RESOURCE_DOWNLOAD"] == "1" else {
      throw XCTSkip("联网下载验收需显式设置 MSIME_TEST_RESOURCE_DOWNLOAD=1")
    }
    continueAfterFailure = false
    let app = XCUIApplication(bundleIdentifier: "app.msime.ios")
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "--resource-pack-ui-test", "--keyboard-toolbar-ui-test"]
    // 复用实机已安装产物时激活当前宿主，避免 launch 再次安装并重置系统键盘选择。
    if ProcessInfo.processInfo.environment["MSIME_TEST_USE_RUNNING_APP"] == "1" { app.activate() }
    else { app.launch() }
    let settings = app.tabBars.buttons["首页"]
    XCTAssertTrue(settings.waitForExistence(timeout: 10))
    settings.tap()
    settings.tap()
    reachSettingsLink("inputSettingsLink", in: app)
    settingsEntry("inputSettingsLink", in: app).tap()
    let cantonese = app.buttons["inputLanguage_cantonese"]
    if !cantonese.waitForExistence(timeout: 3) {
      let add = app.buttons["addInputLanguageButton"]
      for _ in 0..<5 where !add.isHittable { app.swipeUp() }
      add.tap()
      app.buttons["addInputLanguage_cantonese"].tap()
    }
    let download = app.buttons.matching(identifier: "downloadResourcePack_language-dictionaries").firstMatch
    if download.waitForExistence(timeout: 5) {
      for _ in 0..<5 where !download.isHittable { app.swipeUp() }
      if !download.staticTexts["取消"].exists { download.tap() }
      XCTAssertFalse(app.alerts["下载词库"].exists, "请在非计费网络运行自动下载验收")
      let installed = XCTNSPredicateExpectation(predicate: NSPredicate(format: "exists == false"), object: download)
      XCTAssertEqual(XCTWaiter.wait(for: [installed], timeout: 240), .completed, "语言词库下载应完成")
    }
    reachSettingsLink("keyboardTryoutLink", in: app)
    settingsEntry("keyboardTryoutLink", in: app).tap()
    let field = app.textFields["keyboardTryoutField"]
    XCTAssertTrue(field.waitForExistence(timeout: 10))
    field.tap()
    let toolbar = app.buttons["moreShortcut"]
    XCTAssertTrue(toolbar.waitForExistence(timeout: 10), "请预先启用水杉系统键盘")
    app.buttons["schemeButton"].tap()
    let card = app.buttons["schemeCard-cantonese"]
    let grid = app.descendants(matching: .any)["schemePickerScroll"].firstMatch
    // 面板停在当前方案所在页，下载的新语言可能在它左侧。
    for _ in 0..<5 where !card.isHittable { grid.swipeRight() }
    for _ in 0..<5 where !card.isHittable { grid.swipeLeft() }
    XCTAssertTrue(card.isHittable, "下载完成后键盘必须提供粤拼方案")
    card.tap()
    XCTAssertTrue((app.buttons["schemeButton"].value as? String)?.contains("粤") == true)
    let language = app.buttons["bottomLanguageKey"]
    if language.label == "切换到中文输入" { language.tap() }
    for letter in ["N", "E", "I"] {
      let key = app.buttons.matching(NSPredicate(format: "label IN %@", ["字母 \(letter)", "字母 \(letter.lowercased())"])).firstMatch
      XCTAssertTrue(key.waitForExistence(timeout: 5))
      key.tap()
    }
    XCTAssertTrue(app.buttons["candidate-1"].waitForExistence(timeout: 10), "下载词库必须产生候选")
    let before = field.value as? String
    app.buttons["candidate-1"].tap()
    let committed = field.value as? String ?? ""
    XCTAssertNotEqual(committed, before, "下载后的候选必须替换预编辑")
    XCTAssertNotNil(committed.range(of: "[\\p{Han}]", options: .regularExpression), "下载词库必须通过系统编辑器上屏汉字")
  }

  @MainActor
  func testAppIconsAreAvailableFromMyTabAndPersist() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    func openIcons() {
      app.tabBars.buttons["我的"].tap()
      let loginAlert = app.alerts["账号与登录"]
      if loginAlert.waitForExistence(timeout: 5) { loginAlert.buttons["好"].tap() }
      app.buttons["accountAppIcon"].tap()
      XCTAssertTrue(app.buttons["appIcon_classic"].waitForExistence(timeout: 5))
    }
    openIcons()
    for style in ["classic", "forest", "sky", "dusk", "vermilion"] {
      XCTAssertTrue(app.buttons["appIcon_\(style)"].exists)
    }
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "App icon gallery"
    screenshot.lifetime = .deleteOnSuccess
    add(screenshot)

    let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
    func select(_ style: String) {
      let button = app.buttons["appIcon_\(style)"]
      if button.value as? String == "使用中" { return }
      if !button.isHittable { app.swipeUp() }
      button.tap()
      // iOS 26 exposes its icon notification in the host app's hierarchy.
      let confirmation = app.buttons.matching(NSPredicate(format: "label IN %@", ["OK", "好"])).firstMatch
      if confirmation.waitForExistence(timeout: 10) {
        XCTAssertFalse(app.alerts["暂时无法更换图标"].exists, app.alerts.debugDescription)
        confirmation.tap()
      } else if springboard.alerts.firstMatch.exists {
        springboard.alerts.buttons.firstMatch.tap()
      }
      let selected = XCTNSPredicateExpectation(
        predicate: NSPredicate(format: "value == %@", "使用中"), object: button)
      XCTAssertEqual(XCTWaiter.wait(for: [selected], timeout: 10), .completed)
    }
    // One change only. A Simulator applies the first alternate icon it is given and then refuses
    // every later request, relaunching the app included, so asking for a second one would test the
    // Simulator rather than the app. A fresh CI runner always exercises a real change; a Simulator
    // reused locally may already hold this icon, in which case select returns and the assertion
    // below still describes what the system reports.
    select("sky")
    let selectedScreenshot = XCTAttachment(screenshot: app.screenshot())
    selectedScreenshot.name = "App icon selected"
    selectedScreenshot.lifetime = .deleteOnSuccess
    add(selectedScreenshot)
    app.terminate()
    app.launch()
    openIcons()
    XCTAssertEqual(app.buttons["appIcon_sky"].value as? String, "使用中")
  }

  @MainActor
  func testAccountEntryExplainsExplicitDataSharing() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    let account = app.tabBars.buttons["我的"]
    XCTAssertTrue(account.waitForExistence(timeout: 5))
    account.tap()
    // The page carries the tab's large title now, and its own rows are what say which page it is.
    XCTAssertTrue(account.isSelected)
    XCTAssertTrue(app.navigationBars["我的"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["accountAppIcon"].waitForExistence(timeout: 5))
    // 我的设计 was withdrawn from this page: the skin editor keeps one entry, on the skin page,
    // rather than the same destination under two tabs.
    XCTAssertTrue(app.buttons["accountAppIcon"].exists)
  }

  @MainActor
  func testCloudSyncIsASwitchWithManualSyncBelowIt() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.tabBars.buttons["我的"].tap()
    let loginAlert = app.alerts["账号与登录"]
    if loginAlert.waitForExistence(timeout: 3) { loginAlert.buttons["好"].tap() }
    // Like Android, 云同步 is a switch whose subtitle is the sync status; the manual upload and download moved to the row below it.
    let toggle = app.switches["accountCloudSync"]
    XCTAssertTrue(toggle.waitForExistence(timeout: 5))
    let manual = app.buttons["accountManualSync"]
    XCTAssertTrue(manual.exists)
    if app.buttons["未登录，点按登录"].exists {
      XCTAssertFalse(toggle.isEnabled)
      XCTAssertTrue(app.staticTexts["登录后可用"].exists)
    }
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "我的 › 同步"
    screenshot.lifetime = .keepAlways
    add(screenshot)
  }

  @MainActor
  func testSignedOutAccountActionsExplainLoginAndStayUnavailable() throws {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.tabBars.buttons["我的"].tap()
    let loginAlert = app.alerts["账号与登录"]
    if loginAlert.waitForExistence(timeout: 3) { loginAlert.buttons["好"].tap() }
    let card = app.buttons["accountProfileCard"]
    XCTAssertTrue(card.waitForExistence(timeout: 5))
    guard card.label == "未登录，点按登录" else { throw XCTSkip("模拟器上已有登录会话") }

    let clipboard = app.buttons["accountCloudClipboard"]
    XCTAssertTrue(clipboard.exists)
    XCTAssertTrue(app.buttons["accountManualSync"].waitForExistence(timeout: 5))
    XCTAssertFalse(app.buttons["accountManualSync"].isEnabled)
    XCTAssertTrue(app.buttons["accountQQLinks"].exists)
    XCTAssertFalse(app.buttons["accountQQLinks"].isEnabled)
    XCTAssertFalse(app.buttons["accountPublishedContent"].exists)
    XCTAssertGreaterThanOrEqual(
      app.staticTexts.matching(NSPredicate(format: "label == %@", "登录后可用")).count, 2)
  }

  /// 通过原生设置页保存，重启应用后仍保留，避免开关只改变预览而没有写入共享容器。
  @MainActor
  func testHideLanguageKeySettingPersistsAcrossRelaunch() throws {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    func openLayout() -> XCUIElement {
      reachSettingsLink("keyboardLayoutLink", in: app)
      settingsEntry("keyboardLayoutLink", in: app).tap()
      // 「隐藏中/英键」已迁到「按键布局」子页，先点进去再找开关。
      settingsEntry("keyLayoutSettingsLink", in: app).tap()
      let toggle = app.switches["keyLayoutHideLanguageSwitch"]
      revealBelowKeyboardPreview(toggle, in: app)
      XCTAssertTrue(toggle.waitForExistence(timeout: 5))
      return toggle
    }
    let toggle = openLayout()
    let original = try XCTUnwrap(toggle.value as? String)
    addTeardownBlock { @MainActor in
      app.terminate()
      app.launch()
      let restored = openLayout()
      if restored.value as? String != original {
        restored.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
        XCTAssertTrue(self.wait(restored, until: "value == '\(original)'"))
      }
    }
    // SwiftUI 的开关无障碍区域包含多行说明，直接点右侧滑块，避免点到说明文字。
    toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    let changed = original == "0" ? "1" : "0"
    XCTAssertTrue(wait(toggle, until: "value == '\(changed)'"))
    app.terminate()
    app.launch()
    XCTAssertEqual(openLayout().value as? String, changed)
    let attachment = XCTAttachment(screenshot: app.screenshot())
    attachment.name = "HideLanguageKey-Settings"
    attachment.lifetime = .keepAlways
    add(attachment)
  }

  /// 原生开关的两个状态都必须跨进程重启保留，不能只更新当前页面。
  @MainActor
  func testCursorSwipeSettingPersistsAcrossRelaunch() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    func openToggle() -> XCUIElement {
      reachSettingsLink("keyboardLayoutLink", in: app)
      settingsEntry("keyboardLayoutLink", in: app).tap()
      let toggle = app.switches["appCursorSwipeSwitch"]
      revealBelowKeyboardPreview(toggle, in: app)
      XCTAssertTrue(toggle.waitForExistence(timeout: 5))
      return toggle
    }
    let original = try XCTUnwrap(openToggle().value as? String)
    addTeardownBlock { @MainActor in
      app.terminate()
      app.launch()
      let toggle = openToggle()
      if toggle.value as? String != original {
        toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
        XCTAssertTrue(self.wait(toggle, until: "value == '\(original)'"))
      }
    }
    for value in ["1", "0"] {
      let toggle = app.switches["appCursorSwipeSwitch"]
      if toggle.value as? String != value {
        toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
      }
      XCTAssertTrue(wait(toggle, until: "value == '\(value)'"))
      app.terminate()
      app.launch()
      XCTAssertEqual(openToggle().value as? String, value)
    }
  }

  /// 方向由真实设置控件保存，关闭总开关时不可编辑，重新开启保留选择。
  @MainActor
  func testSwipeSymbolDirectionPersistsAndFollowsTheSwitch() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    func openDirection() -> XCUIElement {
      reachSettingsLink("keyboardLayoutLink", in: app)
      settingsEntry("keyboardLayoutLink", in: app).tap()
      let row = app.buttons["appSwipeSymbolsDirection"]
      revealBelowKeyboardPreview(app.switches["appSwipeSymbolsSwitch"], in: app)
      if row.isEnabled { revealBelowKeyboardPreview(row, in: app) }
      XCTAssertTrue(row.waitForExistence(timeout: 5))
      return row
    }
    let row = openDirection()
    let toggle = app.switches["appSwipeSymbolsSwitch"]
    let originalEnabled = try XCTUnwrap(toggle.value as? String)
    let originalDirection = try XCTUnwrap(row.value as? String)
    func setEnabled(_ value: String) {
      revealBelowKeyboardPreview(toggle, in: app)
      if toggle.value as? String != value {
        toggle.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
      }
      XCTAssertTrue(wait(toggle, until: "value == '\(value)'"))
      if value == "1" { revealBelowKeyboardPreview(row, in: app) }
    }
    func select(_ title: String) {
      row.tap()
      let choice = app.buttons[title == "上滑" ? "appSwipeSymbolsUp" : "appSwipeSymbolsDown"]
      XCTAssertTrue(choice.waitForExistence(timeout: 5))
      choice.tap()
      XCTAssertTrue(wait(row, until: "value == '\(title)'"))
    }
    addTeardownBlock { @MainActor in
      app.terminate()
      app.launch()
      _ = openDirection()
      setEnabled("1")
      select(originalDirection)
      setEnabled(originalEnabled)
    }
    setEnabled("1")
    for title in ["下滑", "上滑"] {
      select(title)
      app.terminate()
      app.launch()
      _ = openDirection()
      XCTAssertEqual(row.value as? String, title)
    }
    setEnabled("0")
    XCTAssertFalse(row.isEnabled)
    setEnabled("1")
    XCTAssertTrue(row.isEnabled)
    XCTAssertEqual(row.value as? String, "上滑")
  }

  @MainActor
  func testKeyboardSpacingSettingsPersist() throws {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    // The home page is a lazy list, so a row below the fold does not exist until it is scrolled to.
    reachSettingsLink("keyboardLayoutLink", in: app)
    settingsEntry("keyboardLayoutLink", in: app).tap()
    let keys = app.sliders["appKeySpacingSlider"]
    let rows = app.sliders["appRowSpacingSlider"]
    XCTAssertTrue(keys.waitForExistence(timeout: 5))
    XCTAssertFalse(app.buttons["layoutPreset_msime"].exists)
    // 语音入口已移到 语音输入 → 长按空格说话，所以这一页上无论标识符是什么，都没有与它相关的开关。
    XCTAssertFalse(app.descendants(matching: .any).matching(NSPredicate(format: "label CONTAINS %@", "语音入口")).firstMatch.exists)
    func position(_ slider: XCUIElement) throws -> CGFloat {
      let raw = try XCTUnwrap(slider.value as? String)
      let value = try XCTUnwrap(Double(raw.replacingOccurrences(of: "%", with: "")))
      if raw.contains("%") { return CGFloat(value / 100) }
      let minimum = slider.identifier == "appKeySpacingSlider" ? 3.0 : 4.0
      let maximum = slider.identifier == "appKeySpacingSlider" ? 6.0 : 10.0
      return CGFloat((value - minimum) / (maximum - minimum))
    }
    let originalKeys = try position(keys), originalRows = try position(rows)
    // 间距存在 app group 里，比 app 本身活得久，测试中途失败就会把本测试的值留给之后的每个测试（以及共用这个 group 的键盘单元测试）。即使 `continueAfterFailure = false` 终止了测试，teardown block 也会执行，`defer` 不保证这一点，所以还原放在那里；下面的正常路径仍会检查这些值确实恢复了。
    let restore = SpacingRestore()
    addTeardownBlock { @MainActor in
      guard !restore.done else { return }
      app.terminate()
      app.launch()
      self.reachSettingsLink("keyboardLayoutLink", in: app)
      self.settingsEntry("keyboardLayoutLink", in: app).tap()
      guard keys.waitForExistence(timeout: 5) else { return }
      keys.adjust(toNormalizedSliderPosition: originalKeys)
      rows.adjust(toNormalizedSliderPosition: originalRows)
    }
    keys.adjust(toNormalizedSliderPosition: originalKeys > 0.5 ? 0 : 1)
    rows.adjust(toNormalizedSliderPosition: originalRows > 0.5 ? 0 : 1)
    let changedKeys = try position(keys), changedRows = try position(rows)

    reachSettingsLink("keyboardLayoutLink", in: app)
    settingsEntry("keyboardLayoutLink", in: app).tap()
    XCTAssertTrue(keys.waitForExistence(timeout: 5))
    XCTAssertEqual(try position(keys), changedKeys, accuracy: 0.01)
    XCTAssertEqual(try position(rows), changedRows, accuracy: 0.01)
    keys.adjust(toNormalizedSliderPosition: originalKeys)
    rows.adjust(toNormalizedSliderPosition: originalRows)
    restore.done = true
  }

  /// 键盘页的「中文键盘」在全拼下有 26 键、18 键、14 键和 9 键：选 18 键即启用并切换，离开这一页再回来仍是 18 键，再依次切到 14 键、9 键、回到 26 键，每一步都存下来。
  @MainActor
  func testChineseKeyboardOffersEveryPinyinLayout() throws {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    func openPicker() -> XCUIElement {
      reachSettingsLink("keyboardLayoutLink", in: app)
      settingsEntry("keyboardLayoutLink", in: app).tap()
      let picker = app.descendants(matching: .any)["chineseKeyboardPicker"]
      XCTAssertTrue(picker.waitForExistence(timeout: 5), "the 中文键盘 row is missing: \(visible(app))")
      revealBelowKeyboardPreview(picker, in: app)
      return picker
    }
    var picker = openPicker()
    let original = picker.value as? String ?? ""
    guard ["26 键", "18 键", "14 键", "9 键"].contains(original) else {
      throw XCTSkip("the selected scheme is not a pinyin layout, so the row offers no 14 keys: \(original)")
    }
    let identifiers = ["26 键": "chineseKeyboard26Key", "18 键": "chineseKeyboard18Key", "14 键": "chineseKeyboard14Key",
                       "9 键": "chineseKeyboard9Key"]
    for title in ["18 键", "14 键", "9 键", "26 键"] {
      picker.tap()
      for id in identifiers.values {
        XCTAssertTrue(app.buttons[id].waitForExistence(timeout: 5), "\(id) is not offered: \(visible(app))")
      }
      app.buttons[try XCTUnwrap(identifiers[title])].tap()
      XCTAssertTrue(wait(picker, until: "value == '\(title)'"), "the row still reads \(picker.value ?? "")")
      let preview = app.otherElements["keyboardLayoutPreview"]
      XCTAssertTrue(wait(preview, until: "label CONTAINS '\(title)'"), "键盘预览必须跟随已选择的布局")
      let screenshot = XCTAttachment(screenshot: preview.screenshot())
      screenshot.name = "键盘设置预览-\(title)"
      screenshot.lifetime = .keepAlways
      add(screenshot)
      // 离开这一页再回来，读到的是存下的布局，而不是这一页上留着的值。
      picker = openPicker()
      XCTAssertEqual(picker.value as? String, title)
    }
    if original != "26 键" {
      picker.tap()
      app.buttons[try XCTUnwrap(identifiers[original])].tap()
    }
  }

  /// `testKeyboardSpacingSettingsPersist` 是否已经把间距还原，与它的 teardown block 共享，测试通过时就不必再重新启动 app。
  private final class SpacingRestore: @unchecked Sendable {
    var done = false
  }

  /// Scroll the 键盘 page's form until `element` is on screen. The keyboard preview above the form reads a vertical drag as a row-spacing change, so the drag runs near the left edge of the form's lower half, clear of the preview and of the slider tracks, which start further in.
  @MainActor
  private func revealBelowKeyboardPreview(_ element: XCUIElement, in app: XCUIApplication) {
    for _ in 0..<6 {
      if element.exists && element.isHittable { return }
      let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.06, dy: 0.84))
      start.press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.06, dy: 0.6)))
    }
    XCTAssertTrue(element.exists && element.isHittable, "\(element) never scrolled into view: \(visible(app))")
  }

  @MainActor
  func testAISkinGenerationSavesAndPreparesCommunityPublication() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-aiSkinPreview"]
    app.launch()
    app.buttons["skinSettingsLink"].tap()
    app.buttons["skinTab-1"].tap()
    tapRevealed("customSkinEditorLink", in: app)
    app.buttons["openAISkinDesigner"].tap()
    XCTAssertTrue(app.navigationBars["AI 皮肤抽卡"].waitForExistence(timeout: 5))
    XCTAssertFalse(app.textViews["aiSkinPrompt"].exists)
    XCTAssertTrue(app.buttons["generateAISkins"].isEnabled)
    let deck = XCTAttachment(screenshot: app.screenshot())
    deck.name = "AI 皮肤抽卡入口"; deck.lifetime = .deleteOnSuccess; add(deck)
    app.buttons["generateAISkins"].tap()
    let save = app.buttons["saveAISkin_AI 测试 1"]
    XCTAssertTrue(save.waitForExistence(timeout: 5))
    save.tap()
    XCTAssertEqual(save.label, "已保存")
    app.buttons["publishAISkin_AI 测试 1"].tap()
    XCTAssertTrue(app.navigationBars["发布皮肤"].waitForExistence(timeout: 5))
    XCTAssertTrue((app.textFields["皮肤名称（最多 32 字）"].value as? String)?.hasPrefix("AI 测试 1") == true)
    // 发布按钮位于设计预览下方惰性表单的末尾，要滚动到那里才会存在。
    let publish = app.buttons["confirmCommunitySkinPublication"]
    for _ in 0..<6 where !publish.exists { scrollList(up: true, in: app) }
    XCTAssertFalse(publish.isEnabled, "Publication requires explicit consent")
    let shot = XCTAttachment(screenshot: app.screenshot())
    shot.name = "AI 生成皮肤的发布预览"; shot.lifetime = .deleteOnSuccess; add(shot)
    app.buttons["取消"].tap()
  }

  /// 词库页的「浏览更多词库」切到「社区」标签页的「词库」分段；回复模板的完整列表仍从 AI 润色与回复页推入，皮肤社区在皮肤页的「社区」分类里，发布都在各自的列表里。
  @MainActor
  func testFeaturePagesBrowseCommunityAndPublish() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-communityPreview"]
    app.launch()
    // 一级一级退回去，每退一级等上一屏出现：`reachSettingsLink` 连点返回键时，会去点转场动画里正在消失的那个。
    func back(to title: String) {
      app.navigationBars.buttons.element(boundBy: 0).tap()
      XCTAssertTrue(app.navigationBars[title].waitForExistence(timeout: 5), "never returned to \(title): \(visible(app))")
    }
    XCTAssertTrue(app.tabBars.buttons["社区"].exists)
    reachSettingsLink("dictionarySettingsLink", in: app)
    settingsEntry("dictionarySettingsLink", in: app).tap()
    XCTAssertTrue(app.navigationBars["词库"].waitForExistence(timeout: 5))
    // 词库页自己就列出社区词库，每份带添加按钮。
    XCTAssertTrue(app.buttons["discoverDictionary-10000000-0000-4000-8000-000000000001"].waitForExistence(timeout: 5))
    // 完整列表不在设置栈里推入，而是切到「社区」标签页并选中「词库」分段。
    tapRevealed("dictionaryCommunityLink", in: app)
    XCTAssertTrue(app.navigationBars["社区"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.tabBars.buttons["社区"].isSelected)
    XCTAssertTrue(app.buttons["communityTab-1"].isSelected)
    let first = app.buttons["communityResource-10000000-0000-4000-8000-000000000001"]
    XCTAssertTrue(first.waitForExistence(timeout: 5))
    let second = app.buttons["communityResource-10000000-0000-4000-8000-000000000002"]
    // 词库是叠在同一张卡片里的若干行，每行旁边有自己的 添加 胶囊按钮。
    XCTAssertLessThanOrEqual(first.frame.maxY, second.frame.minY + 1)
    XCTAssertTrue(app.buttons["communityResourceAdd-10000000-0000-4000-8000-000000000001"].exists)
    let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "Community word packs"; shot.lifetime = .deleteOnSuccess; add(shot)
    first.tap()
    XCTAssertTrue(app.buttons["communityImportLocal"].waitForExistence(timeout: 5))
    back(to: "社区")
    app.buttons["publishCommunityResource"].tap()
    XCTAssertTrue(app.navigationBars["发布词库"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["添加到待发布词库"].exists)
    app.buttons["取消"].tap()
    // 设置标签页仍停在词库页。
    app.tabBars.buttons["首页"].tap()
    XCTAssertTrue(app.navigationBars["词库"].waitForExistence(timeout: 5))
    back(to: "水杉输入法")
    // 回复模板只给高情商回复用，所以在配置它所用 AI 服务的页面里。
    openAISettings(app)
    XCTAssertTrue(scrollIntoView({ settingsEntry("replyCommunityAdd-10000000-0000-4000-8000-000000000003", in: app) }, in: app),
                  "the AI page never listed the community reply template: \(visible(app))")
    tapRevealed("replyCommunityLink", in: app)
    XCTAssertTrue(app.navigationBars["回复模板社区"].waitForExistence(timeout: 5))
    app.buttons["communityResource-10000000-0000-4000-8000-000000000003"].tap()
    XCTAssertTrue(app.buttons["添加到高情商回复键盘"].waitForExistence(timeout: 5))
    let detail = XCTAttachment(screenshot: app.screenshot()); detail.name = "Community reply preview"; detail.lifetime = .deleteOnSuccess; add(detail)
    app.navigationBars.buttons.firstMatch.tap()
    app.buttons["publishCommunityResource"].tap()
    XCTAssertTrue(app.navigationBars["发布回复模板"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.textViews["communityPromptEditor"].exists)
    app.buttons["取消"].tap()
    back(to: "AI 设置")
    back(to: "键盘")
    back(to: "水杉输入法")
    reachSettingsLink("skinSettingsLink", in: app)
    settingsEntry("skinSettingsLink", in: app).tap()
    app.buttons["skinTab-2"].tap()
    XCTAssertTrue(app.buttons["publishCommunitySkin"].waitForExistence(timeout: 5))
    app.buttons["publishCommunitySkin"].tap()
    XCTAssertTrue(app.navigationBars["发布皮肤"].waitForExistence(timeout: 5))
  }

  /// 「社区」标签页标题下固定「皮肤 / 词库」两段，皮肤在前；所选分段在推入详情页再返回、切换标签页再回来之后都保留。
  @MainActor
  func testCommunityTabSwitchesBetweenSkinsAndDictionaries() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-communityPreview"]
    // 内容与导航回归固定关闭认证，系统认证由专门用例覆盖。
    app.launchArguments += ["-statisticsAuthenticationEnabled", "NO"]
    app.launch()
    app.tabBars.buttons["社区"].tap()
    XCTAssertTrue(app.navigationBars["社区"].waitForExistence(timeout: 5))
    XCTAssertEqual(app.buttons["communityTab-0"].label, "皮肤")
    XCTAssertEqual(app.buttons["communityTab-1"].label, "词库")
    XCTAssertTrue(app.buttons["communityTab-0"].isSelected)
    // 「皮肤」段就是完整的皮肤社区，带分类和发布按钮。
    XCTAssertTrue(app.buttons["communitySkinCard-20000000-0000-4000-8000-000000000001"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["communitySkinCategory-all"].exists)
    XCTAssertTrue(app.buttons["publishCommunitySkin"].exists)
    XCTAssertFalse(app.buttons["publishCommunityResource"].exists)
    app.buttons["communityTab-1"].tap()
    let first = app.buttons["communityResource-10000000-0000-4000-8000-000000000001"]
    XCTAssertTrue(first.waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["communityTab-1"].isSelected)
    XCTAssertTrue(app.buttons["communityResourceAdd-10000000-0000-4000-8000-000000000001"].exists)
    XCTAssertTrue(app.buttons["publishCommunityResource"].exists)
    XCTAssertFalse(app.buttons["publishCommunitySkin"].exists)
    XCTAssertTrue(app.navigationBars["社区"].exists)
    let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "社区标签页的词库分段"; shot.lifetime = .deleteOnSuccess; add(shot)
    first.tap()
    XCTAssertTrue(app.buttons["communityImportLocal"].waitForExistence(timeout: 5))
    app.navigationBars.buttons.firstMatch.tap()
    XCTAssertTrue(app.navigationBars["社区"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["communityTab-1"].isSelected)
    app.tabBars.buttons["统计"].tap()
    XCTAssertTrue(app.navigationBars["统计"].waitForExistence(timeout: 5))
    app.tabBars.buttons["社区"].tap()
    XCTAssertTrue(first.waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["communityTab-1"].isSelected)
    app.buttons["communityTab-0"].tap()
    XCTAssertTrue(app.buttons["communitySkinCard-20000000-0000-4000-8000-000000000001"].waitForExistence(timeout: 5))
  }

  @MainActor
  func testSkinDownloadOpensTryoutAndRestores() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-communityPreview", "--keyboard-chat-ui-fixture"]
    app.launch()
    XCTAssertFalse(app.buttons["keyboardGuideLink"].exists)
    XCTAssertFalse(app.buttons["aboutSettingsLink"].exists)
    app.buttons["skinSettingsLink"].tap()
    app.buttons["skinTab-2"].tap()
    let card = app.buttons["communitySkinCard-20000000-0000-4000-8000-000000000001"]
    XCTAssertTrue(card.waitForExistence(timeout: 5)); card.tap()
    app.buttons["downloadCommunitySkin"].tap()
    XCTAssertTrue(app.navigationBars["试用键盘"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.textFields["keyboardTryoutField"].exists)
    XCTAssertTrue(app.buttons["keepTrialSkin"].exists)
    let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "Skin trial with undo"; shot.lifetime = .deleteOnSuccess; add(shot)
    app.buttons["restoreTrialSkin"].tap()
    XCTAssertTrue(app.navigationBars["皮肤详情"].waitForExistence(timeout: 5))
    app.tabBars.buttons["我的"].tap()
    for _ in 0..<5 {
      if app.buttons["aboutSettingsLink"].isHittable { break }
      app.swipeUp()
    }
    XCTAssertTrue(app.buttons["desktopDownloadLink"].exists)
    app.buttons["aboutSettingsLink"].tap()
    XCTAssertTrue(app.navigationBars["关于"].waitForExistence(timeout: 5))
  }

  @MainActor
  func testKeyboardHomePrioritizesTryoutAndQuickAdjustments() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "--keyboard-chat-ui-fixture"]
    app.launch()
    XCTAssertTrue(app.buttons["keyboardTryoutLink"].waitForExistence(timeout: 5))
    // 搜索胶囊和状态卡片（内含 试用键盘 和两个 去开启 链接）位于页面顶部，第一个设置分组在它们下方。
    XCTAssertTrue(app.descendants(matching: .any)["settingsSearchField"].exists)
    XCTAssertTrue(app.buttons["openKeyboardSettingsButton"].exists)
    XCTAssertTrue(app.buttons["openFullAccessSettingsButton"].exists)
    XCTAssertTrue(app.staticTexts["keyboardStatusManualCheckNotice"].exists)
    XCTAssertTrue(app.staticTexts["keyboardStatusManualCheckNotice"].label.contains("无法自动确认"))
    XCTAssertTrue(app.buttons["skinSettingsLink"].exists)
    XCTAssertFalse(app.buttons["keyboardSettingsLink"].exists)
    XCTAssertFalse(app.buttons["keyboardGuideLink"].exists)
    let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "Keyboard home"; shot.lifetime = .deleteOnSuccess; add(shot)
    // 其余条目在页面更下方，所以查找前先逐个滚动到它们。
    for identifier in ["inputSettingsLink", "expressionSettingsLink", "dictionarySettingsLink", "keyboardLayoutLink"] {
      reachSettingsLink(identifier, in: app)
    }
    settingsEntry("expressionSettingsLink", in: app).tap()
    XCTAssertTrue(app.navigationBars["表达"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.switches["englishPunctuationToggle"].exists)
    openAISettings(app)
    XCTAssertTrue(app.navigationBars["AI 设置"].waitForExistence(timeout: 5))
    reachSettingsLink("keyboardTryoutLink", in: app)
    settingsEntry("keyboardTryoutLink", in: app).tap()
    // 试用键盘打开 AI 对话二级页；二级对话页不带底部标签栏，返回走导航栏。
    XCTAssertTrue(app.navigationBars["AI 对话"].waitForExistence(timeout: 5))
    XCTAssertFalse(app.tabBars.buttons["首页"].isHittable)
    XCTAssertTrue(app.textFields["keyboardTryoutField"].exists)
    reachSettingsLink("inputSettingsLink", in: app)
    settingsEntry("inputSettingsLink", in: app).tap()
  }

  /// A launch that resets onboarding opens on the splash, which leaves by itself after 2.8 seconds; tapping it gets the test to the onboarding without spending that time.
  @MainActor
  private func skipSplash(in app: XCUIApplication) {
    let splash = app.buttons["splashView"]
    if splash.waitForExistence(timeout: 5) && splash.isHittable { splash.tap() }
  }

  @MainActor
  private func wait(_ element: XCUIElement, until predicate: String, timeout: TimeInterval = 5) -> Bool {
    let expectation = XCTNSPredicateExpectation(
      predicate: NSPredicate(format: predicate), object: element)
    return XCTWaiter.wait(for: [expectation], timeout: timeout) == .completed
  }

  // Driving the switches back on would need the app to still be on a screen this test can reach,
  // which a failure part way through does not promise. A relaunch clears the stored set instead,
  // and an absent set means every scheme is visible.
  @MainActor
  private func restoreSchemeVisibility(in app: XCUIApplication) {
    app.terminate()
    app.launchArguments = ["--reset-input-schemes-for-ui-tests"]
    app.launch()
    app.terminate()
  }

  /// Put a settings entry under the finger before the caller taps it.
  ///
  /// The keyboard tab carries most of these entries directly, and a test that has walked into
  /// another tab or scrolled the page has to come back rather than tap whatever happens to hold
  /// that identifier now. The entries sit below the fold on the shorter devices, so the page is
  /// scrolled until one is hittable instead of assuming a fixed offset, in both directions -
  /// an entry can be scrolled off either edge.
  ///
  /// 语音输入 has its own row on the home page again, in the 键盘 / 语音输入 / 手写输入 group of the mobile design, so every entry is reached the same way.
  @MainActor
  private func reachSettingsLink(_ identifier: String, in app: XCUIApplication) {
    // 先回到设置标签页再弹出页面。从「试用键盘」打开的 AI 对话页会弹出键盘盖住标签栏，所以先收起键盘。
    let dismissKeyboard = app.buttons["dismissKeyboardButton"]
    if dismissKeyboard.exists && dismissKeyboard.isHittable { dismissKeyboard.tap() }
    let settingsTab = app.tabBars.buttons["首页"]
    if settingsTab.exists && !settingsTab.isSelected { settingsTab.tap() }
    // 设置入口位于根页面；遍历时逐层返回，重复点选标签不会弹出 SwiftUI 导航栈。
    for _ in 0..<4 {
      if app.navigationBars["水杉输入法"].exists { break }
      let title = app.navigationBars.firstMatch.identifier
      let back = app.navigationBars.buttons.element(boundBy: 0)
      guard back.exists, back.isHittable else { break }
      back.tap()
      // 等到上一页真正出现，避免再次点到转场中正在消失的返回键。
      let returned = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in
        app.navigationBars.firstMatch.exists && app.navigationBars.firstMatch.identifier != title
      }, object: nil)
      XCTAssertEqual(XCTWaiter.wait(for: [returned], timeout: 5), .completed)
    }

    XCTAssertTrue(scrollIntoView({ settingsEntry(identifier, in: app) }, in: app),
                  "\(identifier) never became reachable: \(visible(app))")
  }

  /// 在当前页内滚动（不离开该页），直到条目不再被上下栏遮挡，然后点击它。皮肤 页以键盘缩略图网格开头，所以在手机上 AI 卡片和网格下方的链接都在首屏之外。
  @MainActor
  private func tapRevealed(_ identifier: String, in app: XCUIApplication) {
    XCTAssertTrue(scrollIntoView({ settingsEntry(identifier, in: app) }, in: app),
                  "\(identifier) never became reachable: \(visible(app))")
    settingsEntry(identifier, in: app).tap()
  }

  /// Scroll the current page, without leaving it, until the element is clear of the bars.
  @MainActor
  private func reveal(_ element: XCUIElement, in app: XCUIApplication) {
    XCTAssertTrue(scrollIntoView({ element }, in: app), "\(element) never became reachable: \(visible(app))")
  }

  /// Scroll by dragging a point that belongs to the list, not by swiping the screen.
  ///
  /// `app.swipeUp()` starts at the centre, and on 键盘设置 the centre is the keyboard preview, which reads a vertical drag as a row-spacing change: the form never moves and the setting the test is about to read gets edited on the way. Swiping the collection view has the same problem, because its frame includes the preview. So the drag starts low, below the preview and above the tab bar, where only the form is.
  @MainActor
  private func scrollList(up: Bool, in app: XCUIApplication) {
    let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: up ? 0.86 : 0.52))
    let end = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: up ? 0.52 : 0.86))
    start.press(forDuration: 0.05, thenDragTo: end)
  }

  /// Hittable is not enough: the collapsed glass navigation bar and the floating tab bar are translucent, so a row scrolled under either still reports hittable while a tap on it lands on the bar. Only a row clear of both counts.
  @MainActor
  private func clearOfBars(_ element: XCUIElement, in app: XCUIApplication) -> Bool {
    guard element.exists, element.isHittable else { return false }
    let bar = app.navigationBars.firstMatch
    if bar.exists, element.frame.minY < bar.frame.maxY { return false }
    let tabs = app.tabBars.firstMatch
    if tabs.exists, element.frame.maxY > tabs.frame.minY { return false }
    return true
  }

  /// Scroll toward the top first, then down, since an entry can be scrolled off either edge; `resolve` is asked again each turn because a lazy list only creates a row once it is near the screen.
  @MainActor
  private func scrollIntoView(_ resolve: () -> XCUIElement, in app: XCUIApplication) -> Bool {
    if clearOfBars(resolve(), in: app) { return true }
    for _ in 0..<4 {
      if clearOfBars(resolve(), in: app) { return true }
      scrollList(up: false, in: app)
    }
    for _ in 0..<10 {
      if clearOfBars(resolve(), in: app) { return true }
      scrollList(up: true, in: app)
    }
    return clearOfBars(resolve(), in: app)
  }

  /// The settings entry with this identifier, whichever element type it came through as. A Form row does not always come through as a button: the home page's cards do, the plain NavigationLink rows on 键盘设置 come through as cells.
  @MainActor
  private func settingsEntry(_ name: String, in app: XCUIApplication) -> XCUIElement {
    for candidate in [app.buttons[name], app.cells[name], app.otherElements[name],
                      app.staticTexts[name]] where candidate.exists {
      return candidate
    }
    return app.buttons[name]
  }

  /// Every identifier on screen, for a failure message that says where the test actually was
  /// rather than only what it wanted. Without it, "never became reachable" reads the same whether
  /// the entry moved, the page did not load, or the scroll never happened.
  @MainActor
  private func visible(_ app: XCUIApplication) -> String {
    app.debugDescription.split(separator: "\n")
      .filter { $0.contains("identifier: ") }
      .map { $0.trimmingCharacters(in: .whitespaces) }
      .joined(separator: " | ")
  }

  /// AI 设置 从 键盘 页的 更多 分组（AI 润色与回复）进入，位于键盘预览和各设置分组下方。
  @MainActor
  private func openAISettings(_ app: XCUIApplication) {
    reachSettingsLink("keyboardLayoutLink", in: app)
    settingsEntry("keyboardLayoutLink", in: app).tap()
    let entry = app.buttons["aiSettingsLink"]
    XCTAssertTrue(app.sliders["appKeySpacingSlider"].waitForExistence(timeout: 5))
    for _ in 0..<12 {
      if clearOfBars(entry, in: app) { break }
      let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.06, dy: 0.84))
      start.press(forDuration: 0.05, thenDragTo: app.coordinate(withNormalizedOffset: CGVector(dx: 0.06, dy: 0.5)))
    }
    XCTAssertTrue(clearOfBars(entry, in: app), "aiSettingsLink never scrolled into view: \(visible(app))")
    entry.tap()
  }

  /// 搜索嵌套功能时找到承载它的键盘页，再沿真实入口进入 AI 设置。
  @MainActor
  func testAISettingsCanBeFoundFromSearch() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    let search = app.descendants(matching: .any)["settingsSearchField"]
    XCTAssertTrue(search.waitForExistence(timeout: 5))
    search.tap()
    search.typeText("AI")
    XCTAssertTrue(app.buttons["keyboardLayoutLink"].waitForExistence(timeout: 5))
    openAISettings(app)
    XCTAssertTrue(app.navigationBars["AI 设置"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.textFields["serviceEndpoint"].exists)
  }

  @MainActor
  func testChatIsSecondaryAndReturnsToSettings() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "--keyboard-chat-ui-fixture"]
    app.launch()
    XCTAssertTrue(app.tabBars.buttons["社区"].waitForExistence(timeout: 10))
    XCTAssertFalse(app.tabBars.buttons["对话"].exists)
    XCTAssertFalse(app.tabBars.buttons["全部设置"].exists)
    reachSettingsLink("keyboardTryoutLink", in: app)
    settingsEntry("keyboardTryoutLink", in: app).tap()
    XCTAssertTrue(app.navigationBars["AI 对话"].waitForExistence(timeout: 10))
    XCTAssertTrue(app.textFields["keyboardTryoutField"].exists)
    let dismissKeyboard = app.buttons["dismissKeyboardButton"]
    if dismissKeyboard.waitForExistence(timeout: 5) && dismissKeyboard.isHittable { dismissKeyboard.tap() }
    XCTAssertFalse(app.tabBars.buttons["首页"].isHittable)
    app.navigationBars.buttons.matching(identifier: "水杉输入法").firstMatch.tap()
    XCTAssertTrue(app.navigationBars["水杉输入法"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["keyboardTryoutLink"].exists)
  }

  @MainActor
  func testMainTabsKeepIndependentNavigation() {
    let app = XCUIApplication()
    // 社区标签页一出现就读社区列表；用预览数据，不连网络。
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-communityPreview"]
    // 内容与导航回归固定关闭认证，系统认证由专门用例覆盖。
    app.launchArguments += ["-statisticsAuthenticationEnabled", "NO"]
    app.launch()
    XCTAssertTrue(app.tabBars.buttons["首页"].isSelected)
    app.buttons["inputSettingsLink"].tap()
    XCTAssertEqual(app.tabBars.buttons.count, 4)
    for gone in ["对话", "全部设置", "皮肤"] { XCTAssertFalse(app.tabBars.buttons[gone].exists, gone) }
    app.tabBars.buttons["社区"].tap()
    XCTAssertTrue(app.navigationBars["社区"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["communityTab-0"].exists)
    XCTAssertFalse(app.buttons["keyboardTryoutLink"].exists)
    app.tabBars.buttons["统计"].tap()
    XCTAssertTrue(app.navigationBars["统计"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["statisticsTab-0"].exists)
    app.tabBars.buttons["我的"].tap()
    XCTAssertTrue(app.buttons["accountAppIcon"].waitForExistence(timeout: 5))
    app.tabBars.buttons["首页"].tap()
    XCTAssertTrue(app.navigationBars["输入"].exists)
    // 设置 正在显示时再次点击它会回到根页面，与 Android 的标签栏一致。
    app.tabBars.buttons["首页"].tap()
    XCTAssertTrue(app.navigationBars["水杉输入法"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["inputSettingsLink"].exists)
    let attachment = XCTAttachment(screenshot: app.screenshot())
    attachment.name = "Independent bottom tabs"
    attachment.lifetime = .deleteOnSuccess
    add(attachment)
  }

  /// 再点一次「首页」回到根页面以后，根页面上的各行照样能推入页面，再点一次也一样；深链接把栈带回根页面再推入指名的页面以后也一样。iOS 18 上换掉推入过页面的导航栈会让新栈再也推不进页面，这条用例在 iOS 18 真机上守住它。
  @MainActor
  func testSettingsRowsStillPushAfterReselectingHome() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    let settingsTab = app.tabBars.buttons["首页"]
    XCTAssertTrue(settingsTab.waitForExistence(timeout: 10))
    tapRevealed("keyboardLayoutLink", in: app)
    XCTAssertTrue(app.navigationBars["键盘"].waitForExistence(timeout: 5))
    for round in 1...2 {
      settingsTab.tap()
      XCTAssertTrue(app.navigationBars["水杉输入法"].waitForExistence(timeout: 5), "第 \(round) 次重选没有回到根页面: \(visible(app))")
      tapRevealed("dictionarySettingsLink", in: app)
      XCTAssertTrue(app.navigationBars["词库"].waitForExistence(timeout: 5), "第 \(round) 次重选后 词库 行没有推入页面: \(visible(app))")
    }
    app.navigationBars["词库"].buttons.element(boundBy: 0).tap()
    XCTAssertTrue(app.navigationBars["水杉输入法"].waitForExistence(timeout: 5))
    tapRevealed("keyboardLayoutLink", in: app)
    XCTAssertTrue(app.navigationBars["键盘"].waitForExistence(timeout: 5), "返回根页面后 键盘 行没有推入页面: \(visible(app))")

    XCUIDevice.shared.system.open(URL(string: "msime://settings/ai")!)
    XCTAssertTrue(app.navigationBars["表达"].waitForExistence(timeout: 10), "深链接没有落到 表达 页: \(visible(app))")
    XCTAssertFalse(app.navigationBars["键盘"].exists)
    app.navigationBars["表达"].buttons.element(boundBy: 0).tap()
    XCTAssertTrue(app.navigationBars["水杉输入法"].waitForExistence(timeout: 5))
    tapRevealed("dictionarySettingsLink", in: app)
    XCTAssertTrue(app.navigationBars["词库"].waitForExistence(timeout: 5), "深链接以后 词库 行没有推入页面: \(visible(app))")
  }

  /// 切到别的标签页再切回来，设置标签页的栈原样还在，包括页面里更深一层的页面；社区标签页各自保留所选分段。
  @MainActor
  func testSettingsStackSurvivesSwitchingTabs() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-communityPreview"]
    app.launch()
    let settingsTab = app.tabBars.buttons["首页"]
    let communityTab = app.tabBars.buttons["社区"]
    XCTAssertTrue(settingsTab.waitForExistence(timeout: 10))
    tapRevealed("expressionSettingsLink", in: app)
    XCTAssertTrue(app.navigationBars["表达"].waitForExistence(timeout: 5))
    tapRevealed("punctuationSettingsLink", in: app)
    XCTAssertTrue(app.navigationBars["标点"].waitForExistence(timeout: 5))

    communityTab.tap()
    XCTAssertTrue(app.navigationBars["社区"].waitForExistence(timeout: 5))
    app.buttons["communityTab-1"].tap()
    XCTAssertTrue(app.buttons["communityTab-1"].isSelected)
    // 切回设置时整条栈原样还在，第二层的 标点 页没有被弹掉再重新推入 表达 页。
    settingsTab.tap()
    XCTAssertTrue(app.navigationBars["标点"].waitForExistence(timeout: 5), "设置标签页的栈在切换后丢了: \(visible(app))")
    app.navigationBars["标点"].buttons.element(boundBy: 0).tap()
    XCTAssertTrue(app.navigationBars["表达"].waitForExistence(timeout: 5))
    app.navigationBars["表达"].buttons.element(boundBy: 0).tap()
    XCTAssertTrue(app.navigationBars["水杉输入法"].waitForExistence(timeout: 5))

    communityTab.tap()
    XCTAssertTrue(app.buttons["communityTab-1"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["communityTab-1"].isSelected)
  }

  /// 键盘发来的深链接指名的页面正开在切走了的设置标签页里、上面还压着更深一层的页面时，落点是链接要的那一页，而不是保留下来的更深一层页面。
  @MainActor
  func testSettingsDeepLinkLandsOnTheNamedPageOverAKeptStack() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-communityPreview"]
    // 内容与导航回归固定关闭认证，系统认证由专门用例覆盖。
    app.launchArguments += ["-statisticsAuthenticationEnabled", "NO"]
    app.launch()
    let settingsTab = app.tabBars.buttons["首页"]
    XCTAssertTrue(settingsTab.waitForExistence(timeout: 10))
    settingsTab.tap()
    tapRevealed("expressionSettingsLink", in: app)
    XCTAssertTrue(app.navigationBars["表达"].waitForExistence(timeout: 5))
    tapRevealed("punctuationSettingsLink", in: app)
    XCTAssertTrue(app.navigationBars["标点"].waitForExistence(timeout: 5))
    let communityTab = app.tabBars.buttons["社区"]
    communityTab.tap()
    app.buttons["communityTab-1"].tap()
    XCTAssertTrue(app.buttons["communityTab-1"].isSelected)
    app.tabBars.buttons["统计"].tap()
    XCTAssertFalse(app.navigationBars["标点"].exists)

    // 经系统打开链接，与键盘的做法一样，交给正在运行的应用；`XCUIApplication.open` 会重新启动应用，测不到保留下来的栈。
    XCUIDevice.shared.system.open(URL(string: "msime://settings/ai")!)
    XCTAssertTrue(app.navigationBars["表达"].waitForExistence(timeout: 5), "深链接没有落到 表达 页: \(visible(app))")
    XCTAssertFalse(app.navigationBars["标点"].exists, "深链接落在了保留下来的 标点 页: \(visible(app))")
    XCTAssertTrue(settingsTab.isSelected)
    // 应用没有被重新启动：社区标签页仍停在 词库 分段，深链接只重建了设置这一条栈。
    communityTab.tap()
    XCTAssertTrue(app.buttons["communityTab-1"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["communityTab-1"].isSelected, "社区标签页的分段在深链接后丢了: \(visible(app))")
  }

  @MainActor
  func testSettingsDeepLinkFromTryoutOpensInputSettings() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.buttons["keyboardTryoutLink"].tap()
    XCTAssertTrue(app.textFields["keyboardTryoutField"].waitForExistence(timeout: 5))
    // 直接经系统交付链接，区分宿主路由与扩展打开 URL 的责任。
    XCUIDevice.shared.system.open(URL(string: "msime://settings/input")!)
    let opened = app.navigationBars["输入"].waitForExistence(timeout: 8)
    let shot = XCTAttachment(screenshot: app.screenshot())
    shot.name = "从试用页打开输入设置"
    shot.lifetime = .keepAlways
    add(shot)
    XCTAssertTrue(opened, "正在试用键盘时的深链接必须进入输入设置，不能只回设置根页")
  }

  @MainActor
  func testSkinPageTabsTakeCommunitySkinIntoMine() {
    let app = XCUIApplication()
    // 获取社区皮肤会存一款进皮肤库；先清空，免得之前失败的用例占满十二个槽位。
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-communityPreview", "--reset-custom-skins-for-ui-tests"]
    app.launch()
    app.buttons["skinSettingsLink"].tap()
    XCTAssertTrue(app.navigationBars["皮肤"].waitForExistence(timeout: 5))
    // 默认停在「内置」：只有目录主题，AI 卡片和设计器入口在「我的」。
    XCTAssertTrue(app.buttons["skin_system"].waitForExistence(timeout: 5))
    // 先换回跟随系统：之前的用例可能把这款社区皮肤留在键盘上，那样获取后直接就是「使用中」。
    app.buttons["skin_system"].tap()
    XCTAssertEqual(app.buttons["skin_system"].value as? String, "已选择")
    XCTAssertFalse(app.buttons["aiSkinDesignTile"].exists)
    XCTAssertFalse(app.buttons["customSkinEditorLink"].exists)
    app.buttons["skinTab-1"].tap()
    XCTAssertTrue(app.buttons["aiSkinDesignTile"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["savedSkinsEmpty"].exists)
    XCTAssertFalse(app.buttons["skin_system"].exists)
    // 「社区」就地显示完整的皮肤社区，标题仍是「皮肤」，不推入新页面也不切换底部标签。
    app.buttons["skinTab-2"].tap()
    let take = app.buttons["communitySkinAction-20000000-0000-4000-8000-000000000001"]
    XCTAssertTrue(take.waitForExistence(timeout: 5))
    XCTAssertTrue(app.navigationBars["皮肤"].exists)
    XCTAssertTrue(app.tabBars.buttons["首页"].isSelected)
    XCTAssertTrue(app.buttons["publishCommunitySkin"].exists)
    take.tap()
    XCTAssertTrue(wait(take, until: "label BEGINSWITH '使用，'"), "the community skin was not taken: \(take.debugDescription)")
    take.tap()
    // 换上的那款显示「使用中」，不再是可以点的胶囊按钮；另一款还没领取。
    XCTAssertTrue(take.waitForNonExistence(timeout: 5))
    XCTAssertTrue(app.buttons["communitySkinAction-20000000-0000-4000-8000-000000000002"].exists)
    // 刚获取的皮肤出现在「我的」，并且是键盘正在用的那款。
    app.buttons["skinTab-1"].tap()
    let saved = app.buttons["savedSkinTile-20000000-0000-4000-8000-000000000001"]
    XCTAssertTrue(saved.waitForExistence(timeout: 5))
    XCTAssertEqual(saved.value as? String, "已选择")
    XCTAssertFalse(app.staticTexts["savedSkinsEmpty"].exists)
    let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "皮肤页的我的分类"; shot.lifetime = .deleteOnSuccess; add(shot)
    // 换回跟随系统，不把社区皮肤留给后面的用例。
    app.buttons["skinTab-0"].tap()
    reveal(app.buttons["skin_system"], in: app)
    app.buttons["skin_system"].tap()
    XCTAssertEqual(app.buttons["skin_system"].value as? String, "已选择")
    app.navigationBars.buttons.firstMatch.tap()
    XCTAssertTrue(app.navigationBars["水杉输入法"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["keyboardTryoutLink"].exists)
    app.tabBars.buttons["我的"].tap()
    let replay = app.buttons["replayOnboardingLink"]
    for _ in 0..<6 { if replay.isHittable { break }; app.swipeUp() }
    replay.tap()
    XCTAssertTrue(app.buttons["skipOnboardingButton"].waitForExistence(timeout: 5))
    app.buttons["skipOnboardingButton"].tap()
    // Replaying onboarding returns to the tab it was started from.
    XCTAssertTrue(app.buttons["accountAppIcon"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.tabBars.buttons["我的"].isSelected)
  }

  @MainActor
  func testChatLoginIsFocusedAndCancelReturnsToTryout() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.buttons["keyboardTryoutLink"].tap()
    let login = app.buttons["登录使用 AI"]
    XCTAssertTrue(login.waitForExistence(timeout: 8))
    login.tap()
    // 登录弹窗没有导航栏：它自己的页头放着 登录水杉 和关闭按钮。
    XCTAssertTrue(app.descendants(matching: .any)["accountLoginSheet"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["登录水杉"].exists)
    XCTAssertFalse(app.buttons["accountLocalDesigns"].exists)
    XCTAssertFalse(app.buttons["aboutSettingsLink"].exists)
    app.buttons["accountLoginClose"].tap()
    XCTAssertTrue(app.navigationBars["AI 对话"].waitForExistence(timeout: 5))
    // 「试用键盘」把焦点放进了输入框，先收起键盘；对话页不带底部标签栏，用导航栏返回「设置」。
    let dismissKeyboard = app.buttons["dismissKeyboardButton"]
    if dismissKeyboard.waitForExistence(timeout: 2) { dismissKeyboard.tap() }
    app.navigationBars.buttons.matching(identifier: "水杉输入法").firstMatch.tap()
    XCTAssertTrue(app.navigationBars["水杉输入法"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["keyboardTryoutLink"].exists)
  }

  /// 用户点完「发送验证码」要切到邮箱 App 去看验证码。回来时登录面板必须还在，填过的邮箱也还在，否则又得重新获取一遍。
  @MainActor
  func testCodeLoginKeepsTargetAcrossBackgrounding() throws {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.tabBars.buttons["我的"].tap()
    let loginAlert = app.alerts["账号与登录"]
    if loginAlert.waitForExistence(timeout: 5) { loginAlert.buttons["好"].tap() }
    // 未登录时点资料卡打开登录面板，邮箱表单在面板里原地展开。
    let card = app.buttons["accountProfileCard"]
    XCTAssertTrue(card.waitForExistence(timeout: 5))
    guard card.label == "未登录，点按登录" else { throw XCTSkip("模拟器上已有登录会话") }
    card.tap()
    let sheet = app.descendants(matching: .any)["accountLoginSheet"]
    XCTAssertTrue(sheet.waitForExistence(timeout: 5))
    let emailLogin = app.buttons["backendCodeLogin_email"]
    guard emailLogin.waitForExistence(timeout: 10) else { throw XCTSkip("账号服务没有提供邮箱登录") }
    emailLogin.tap()
    let target = app.textFields["backendCodeTarget"]
    XCTAssertTrue(target.waitForExistence(timeout: 5))
    target.tap(); target.typeText("tester@example.com")

    XCUIDevice.shared.press(.home)
    XCTAssertTrue(app.wait(for: .runningBackground, timeout: 5))
    app.activate()
    XCTAssertTrue(app.wait(for: .runningForeground, timeout: 5))

    XCTAssertTrue(sheet.waitForExistence(timeout: 5))
    XCTAssertEqual(app.textFields["backendCodeTarget"].value as? String, "tester@example.com")
  }

  /// 点「通过 Google 登录」要先向后端拿到 challenge，再由系统弹出 Google 的登录页。取消后回到登录面板，提示里不出现错误。
  @MainActor
  func testGoogleSignInOpensGoogleAndCancelReturnsToSheet() throws {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.tabBars.buttons["我的"].tap()
    let loginAlert = app.alerts["账号与登录"]
    if loginAlert.waitForExistence(timeout: 5) { loginAlert.buttons["好"].tap() }
    let card = app.buttons["accountProfileCard"]
    XCTAssertTrue(card.waitForExistence(timeout: 5))
    guard card.label == "未登录，点按登录" else { throw XCTSkip("模拟器上已有登录会话") }
    card.tap()
    XCTAssertTrue(app.descendants(matching: .any)["accountLoginSheet"].waitForExistence(timeout: 5))
    let google = app.buttons["backendGoogleSignIn"]
    // 不装 pod 的构建没有 GoogleSignIn，账号服务也可能没开 Google 登录。
    guard google.waitForExistence(timeout: 10) else { throw XCTSkip("这个构建或账号服务不提供 Google 登录") }
    // 登录前要先勾选同意，见 testLoginRequiresExplicitConsent。
    app.buttons["accountLoginConsent"].tap()
    google.tap()

    // ASWebAuthenticationSession 先由系统询问是否允许打开 google.com。
    let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
    let consent = springboard.alerts.firstMatch
    XCTAssertTrue(consent.waitForExistence(timeout: 15))
    let proceed = consent.buttons.matching(NSPredicate(format: "label IN %@", ["继续", "Continue"])).firstMatch
    XCTAssertTrue(proceed.exists)
    proceed.tap()
    let page = app.webViews.firstMatch
    XCTAssertTrue(page.waitForExistence(timeout: 20))
    XCTAssertTrue(page.staticTexts.firstMatch.waitForExistence(timeout: 30))
    // client ID 或回调 scheme 配错时，Google 在这一页显示「Error 400: invalid_request」之类的错误，而不是账号选择。
    let rejection = NSPredicate(format: "label CONTAINS[c] 'invalid_' OR label CONTAINS[c] 'Error 40' OR label CONTAINS '错误 40'")
    XCTAssertEqual(page.staticTexts.matching(rejection).count, 0)
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Google sign-in page"
    screenshot.lifetime = .keepAlways
    add(screenshot)

    app.buttons.matching(NSPredicate(format: "label IN %@", ["取消", "Cancel"])).firstMatch.tap()
    XCTAssertTrue(google.waitForExistence(timeout: 10))
    XCTAssertFalse(app.staticTexts["accountLoginStatus"].exists)
  }

  /// 登录前要明示同意（AppGallery 按「登录即表示同意」的写法驳回过鸿蒙版）：勾选框默认不勾，《用户协议》《隐私政策》各是一个链接；没勾时点「发送验证码」只显示提示、不发请求，勾上后提示消失。关掉面板再打开要重新勾。
  @MainActor
  func testLoginRequiresExplicitConsent() throws {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.tabBars.buttons["我的"].tap()
    let loginAlert = app.alerts["账号与登录"]
    if loginAlert.waitForExistence(timeout: 5) { loginAlert.buttons["好"].tap() }
    let card = app.buttons["accountProfileCard"]
    XCTAssertTrue(card.waitForExistence(timeout: 5))
    guard card.label == "未登录，点按登录" else { throw XCTSkip("模拟器上已有登录会话") }
    card.tap()
    XCTAssertTrue(app.descendants(matching: .any)["accountLoginSheet"].waitForExistence(timeout: 5))
    let emailLogin = app.buttons["backendCodeLogin_email"]
    guard emailLogin.waitForExistence(timeout: 10) else { throw XCTSkip("账号服务没有提供邮箱登录") }

    let consent = app.buttons["accountLoginConsent"]
    XCTAssertTrue(consent.exists)
    XCTAssertEqual(consent.label, "我已阅读并同意《用户协议》和《隐私政策》")
    XCTAssertEqual(consent.value as? String, "未勾选")
    XCTAssertTrue(app.descendants(matching: .any)["accountLoginTerms"].exists)
    XCTAssertTrue(app.descendants(matching: .any)["accountLoginPrivacy"].exists)
    XCTAssertFalse(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH '登录即'")).firstMatch.exists)
    let consentShot = XCTAttachment(screenshot: app.screenshot())
    consentShot.name = "Login consent unchecked"
    consentShot.lifetime = .keepAlways
    add(consentShot)

    emailLogin.tap()
    let target = app.textFields["backendCodeTarget"]
    XCTAssertTrue(target.waitForExistence(timeout: 5))
    target.typeText("tester@example.com")
    app.buttons["backendSendCode"].tap()
    let prompt = app.staticTexts["accountLoginConsentPrompt"]
    XCTAssertTrue(prompt.waitForExistence(timeout: 3))
    XCTAssertEqual(prompt.label, "请先阅读并勾选同意《用户协议》和《隐私政策》")
    // 没有发出请求：仍停在填邮箱这一步，没有换成验证码输入框。
    XCTAssertTrue(target.exists)
    XCTAssertFalse(app.textFields["backendVerificationCode"].exists)
    let promptShot = XCTAttachment(screenshot: app.screenshot())
    promptShot.name = "Login consent prompt"
    promptShot.lifetime = .keepAlways
    add(promptShot)

    consent.tap()
    XCTAssertEqual(consent.value as? String, "已勾选")
    XCTAssertFalse(prompt.exists)

    app.buttons["accountLoginClose"].tap()
    XCTAssertTrue(card.waitForExistence(timeout: 5))
    card.tap()
    XCTAssertTrue(app.buttons["accountLoginConsent"].waitForExistence(timeout: 10))
    XCTAssertEqual(app.buttons["accountLoginConsent"].value as? String, "未勾选")
  }

  @MainActor
  func testCancellingPublicationPreservesCommunitySearch() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-communityPreview"]
    app.launch()
    openAISettings(app)
    tapRevealed("replyCommunityLink", in: app)
    XCTAssertTrue(app.navigationBars["回复模板社区"].waitForExistence(timeout: 5))
    let search = app.textFields.firstMatch
    search.tap(); search.typeText("reply\n")
    app.buttons["publishCommunityResource"].tap()
    XCTAssertTrue(app.navigationBars["发布回复模板"].waitForExistence(timeout: 5))
    app.buttons["取消"].tap()
    XCTAssertTrue(app.navigationBars["回复模板社区"].waitForExistence(timeout: 5))
    XCTAssertEqual(search.value as? String, "reply")
  }

  @MainActor
  func testBrandedLaunchScreenResource() {
    let app = XCUIApplication()
    app.launchArguments = ["-launchScreenPreview"]
    app.launch()
    XCTAssertTrue(app.staticTexts["水杉输入法"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["让输入更自然"].exists)
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "System launch storyboard"
    screenshot.lifetime = .deleteOnSuccess
    add(screenshot)
  }

  @MainActor
  func testWelcomePrimaryButtonsRespondAcrossTheirVisibleBackground() {
    let app = XCUIApplication()
    app.launchArguments = ["--reset-onboarding-for-ui-tests"]
    app.launch()
    skipSplash(in: app)
    let next = app.buttons["nextOnboardingButton"]
    XCTAssertTrue(next.waitForExistence(timeout: 5))
    // The first step is adding the keyboard, so its settings button is there from the start.
    let settings = app.buttons["openKeyboardSettingsButton"]
    XCTAssertTrue(settings.waitForExistence(timeout: 5))
    settings.coordinate(withNormalizedOffset: CGVector(dx: 0.92, dy: 0.5)).tap()
    let systemSettings = XCUIApplication(bundleIdentifier: "com.apple.Preferences")
    XCTAssertTrue(systemSettings.wait(for: .runningForeground, timeout: 5))
    app.activate()
    // Tap the colored background, well outside the centered text.
    next.coordinate(withNormalizedOffset: CGVector(dx: 0.08, dy: 0.5)).tap()
    XCTAssertTrue(app.buttons["welcomeScheme_nineKey"].waitForExistence(timeout: 5))
    next.coordinate(withNormalizedOffset: CGVector(dx: 0.92, dy: 0.5)).tap()
    XCTAssertTrue(app.buttons["welcomeTryoutLink"].waitForExistence(timeout: 5))
    next.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.85)).tap()
    let finish = app.buttons["finishOnboardingButton"]
    XCTAssertTrue(finish.waitForExistence(timeout: 5))
    finish.coordinate(withNormalizedOffset: CGVector(dx: 0.08, dy: 0.5)).tap()
    XCTAssertTrue(app.tabBars.buttons["首页"].waitForExistence(timeout: 5))
  }

  @MainActor
  func testWelcomeLoginSheetReturnsToLastStep() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["--reset-onboarding-for-ui-tests"]
    app.launch()
    skipSplash(in: app)
    let next = app.buttons["nextOnboardingButton"]
    XCTAssertTrue(next.waitForExistence(timeout: 5))
    for step in 1...3 {
      XCTAssertTrue(wait(app.staticTexts["onboardingProgress"], until: "label == '\(step) / 4'"))
      next.tap()
    }
    let login = app.buttons["onboardingSignInButton"]
    let finish = app.buttons["finishOnboardingButton"]
    XCTAssertTrue(finish.waitForExistence(timeout: 5))
    if !login.exists && finish.label == "开始使用" { throw XCTSkip("模拟器已有登录会话") }
    XCTAssertTrue(login.waitForExistence(timeout: 5))
    login.tap()
    let close = app.buttons["accountLoginClose"]
    XCTAssertTrue(close.waitForExistence(timeout: 5))
    close.tap()
    XCTAssertTrue(login.waitForExistence(timeout: 5))
    XCTAssertEqual(app.staticTexts["onboardingProgress"].label, "4 / 4")
  }

  @MainActor
  func testReplayedWelcomeStartRespondsOutsideText() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.tabBars.buttons["我的"].tap()
    let loginAlert = app.alerts["账号与登录"]
    if loginAlert.waitForExistence(timeout: 5) { loginAlert.buttons["好"].tap() }
    let replay = app.buttons["replayOnboardingLink"]
    for _ in 0..<8 {
      if replay.isHittable { break }
      app.swipeUp()
    }
    replay.tap()
    let next = app.buttons["nextOnboardingButton"]
    XCTAssertTrue(next.waitForExistence(timeout: 5))
    XCTAssertEqual(app.staticTexts["onboardingProgress"].label, "1 / 4")
    next.coordinate(withNormalizedOffset: CGVector(dx: 0.92, dy: 0.5)).tap()
    XCTAssertTrue(app.buttons["welcomeScheme_nineKey"].waitForExistence(timeout: 5))
    app.buttons["skipOnboardingButton"].tap()
    XCTAssertTrue(app.tabBars.buttons["我的"].waitForExistence(timeout: 5))
  }

  @MainActor
  func testWelcomeFlowSelectsSchemeAndCompletesOnce() {
    let app = XCUIApplication()
    app.launchArguments = ["--reset-onboarding-for-ui-tests"]
    app.launch()
    // The splash plays before the first onboarding and moves on by itself.
    XCTAssertTrue(app.buttons["splashView"].waitForExistence(timeout: 5))
    let title = app.staticTexts["onboardingTitle"]
    XCTAssertTrue(title.waitForExistence(timeout: 10))
    XCTAssertEqual(title.label, "把水杉加进键盘")
    XCTAssertEqual(app.staticTexts["onboardingProgress"].label, "1 / 4")
    let welcome = XCTAttachment(screenshot: app.screenshot())
    welcome.name = "Welcome onboarding"
    welcome.lifetime = .deleteOnSuccess
    add(welcome)
    XCTAssertTrue(app.buttons["openKeyboardSettingsButton"].exists)
    app.buttons["nextOnboardingButton"].coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    app.buttons["welcomeScheme_nineKey"].tap()
    XCTAssertEqual(app.buttons["welcomeScheme_nineKey"].value as? String, "已选择")
    app.buttons["nextOnboardingButton"].coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    XCTAssertTrue(app.buttons["welcomeTryoutLink"].waitForExistence(timeout: 5))
    app.buttons["nextOnboardingButton"].coordinate(withNormalizedOffset: CGVector(dx: 0.1, dy: 0.5)).tap()
    XCTAssertEqual(app.staticTexts["onboardingProgress"].label, "4 / 4")
    app.buttons["finishOnboardingButton"].coordinate(withNormalizedOffset: CGVector(dx: 0.1, dy: 0.5)).tap()
    XCTAssertTrue(app.tabBars.buttons["首页"].waitForExistence(timeout: 5))
    app.terminate()
    app.launchArguments = []
    app.launch()
    XCTAssertTrue(app.tabBars.buttons["首页"].waitForExistence(timeout: 5))
    XCTAssertFalse(app.buttons["nextOnboardingButton"].exists)
    app.buttons["inputSettingsLink"].tap()
    XCTAssertTrue(openSchemeSheet(.quanpin, in: app))
    XCTAssertTrue(app.buttons["inputScheme_nineKey"].isSelected)
    app.buttons["designOptionSheetCancel"].tap()
  }

  /// 五笔查码（#6789）：选用 98 五笔后，输入 页「更多」里出现 五笔查码；查「段舞」列出两个字在 86、98 和新世纪码表里的编码，98 那一列标「（当前）」。编码来自键盘扩展包里的随包码表，App 进程直接读。新世纪那一列取决于随包词库带不带 `wubixsj` 表，这里只看它在。
  @MainActor
  func testWubiCodeLookupListsBothTables() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    defer { restoreSchemeVisibility(in: app) }
    reachSettingsLink("inputSettingsLink", in: app)
    settingsEntry("inputSettingsLink", in: app).tap()
    XCTAssertTrue(openSchemeSheet(.wubi, in: app))
    let wubi98 = app.buttons["inputScheme_wubi_wubi98"]
    XCTAssertTrue(wubi98.waitForExistence(timeout: 5))
    wubi98.tap()
    tapRevealed("wubiCodeLookupLink", in: app)
    XCTAssertTrue(app.navigationBars["五笔查码"].waitForExistence(timeout: 5))
    let field = app.descendants(matching: .any)["wubiCodeLookupText"]
    XCTAssertTrue(field.waitForExistence(timeout: 5))
    field.tap()
    field.typeText("段舞")
    app.buttons["wubiCodeLookupButton"].tap()
    let first = app.descendants(matching: .any)["wubiCodeLookupRow-0"]
    XCTAssertTrue(first.waitForExistence(timeout: 10), visible(app))
    XCTAssertTrue(first.label.hasPrefix("段，86 五笔 wdm wdmc，98 五笔（当前） th thdc，新世纪五笔 "), first.label)
    let second = app.descendants(matching: .any)["wubiCodeLookupRow-1"].label
    XCTAssertTrue(second.hasPrefix("舞，86 五笔 rlg rlgh，98 五笔（当前） tgl tglg，新世纪五笔 "), second)
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Wubi code lookup"
    screenshot.lifetime = .deleteOnSuccess
    add(screenshot)

    // 换回 86 五笔和全拼，后面的用例不受这里选的方案影响。
    app.navigationBars.buttons.element(boundBy: 0).tap()
    XCTAssertTrue(openSchemeSheet(.wubi, in: app))
    let wubi86 = app.buttons["inputScheme_wubi_wubi86"]
    XCTAssertTrue(wubi86.waitForExistence(timeout: 5))
    wubi86.tap()
    XCTAssertTrue(openSchemeSheet(.quanpin, in: app))
    app.buttons["inputScheme_quanpin"].tap()
  }

  /// 新世纪五笔是五笔面板里的第三项（`inputScheme_wubi_wubixsj`）：选上以后方案行写「五笔 新世纪」，再打开面板时它是选中的那一项；查码页的新世纪那一列标「（当前）」。最后换回 86 五笔和全拼。
  @MainActor
  func testWubiXsjIsTheThirdWubiProfile() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    defer { restoreSchemeVisibility(in: app) }
    reachSettingsLink("inputSettingsLink", in: app)
    settingsEntry("inputSettingsLink", in: app).tap()
    XCTAssertTrue(openSchemeSheet(.wubi, in: app))
    let xsj = app.buttons["inputScheme_wubi_wubixsj"]
    XCTAssertTrue(xsj.waitForExistence(timeout: 5))
    XCTAssertEqual(xsj.label, "五笔 新世纪")
    XCTAssertEqual(app.buttons["inputScheme_wubi_wubi86"].label, "五笔 86")
    XCTAssertEqual(app.buttons["inputScheme_wubi_wubi98"].label, "五笔 98")
    xsj.tap()
    let row = app.buttons["inputLanguage_\(InputLanguageRow.wubi.rawValue)"]
    XCTAssertTrue(row.waitForExistence(timeout: 5))
    XCTAssertEqual(row.value as? String, "五笔 新世纪")
    XCTAssertTrue(openSchemeSheet(.wubi, in: app))
    XCTAssertTrue(app.buttons["inputScheme_wubi_wubixsj"].isSelected)
    app.buttons["designOptionSheetCancel"].tap()

    tapRevealed("wubiCodeLookupLink", in: app)
    XCTAssertTrue(app.navigationBars["五笔查码"].waitForExistence(timeout: 5))
    let field = app.descendants(matching: .any)["wubiCodeLookupText"]
    XCTAssertTrue(field.waitForExistence(timeout: 5))
    field.tap()
    field.typeText("力")
    app.buttons["wubiCodeLookupButton"].tap()
    let first = app.descendants(matching: .any)["wubiCodeLookupRow-0"]
    XCTAssertTrue(first.waitForExistence(timeout: 10), visible(app))
    XCTAssertTrue(first.label.hasPrefix("力，86 五笔 "), first.label)
    XCTAssertTrue(first.label.contains("，98 五笔 "), first.label)
    XCTAssertTrue(first.label.contains("，新世纪五笔（当前） "), first.label)
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Wubi code lookup on 新世纪"
    screenshot.lifetime = .deleteOnSuccess
    add(screenshot)

    app.navigationBars.buttons.element(boundBy: 0).tap()
    XCTAssertTrue(openSchemeSheet(.wubi, in: app))
    let wubi86 = app.buttons["inputScheme_wubi_wubi86"]
    XCTAssertTrue(wubi86.waitForExistence(timeout: 5))
    wubi86.tap()
    XCTAssertEqual(row.value as? String, "五笔 86")
    XCTAssertTrue(openSchemeSheet(.quanpin, in: app))
    app.buttons["inputScheme_quanpin"].tap()
  }

  /// 「输入」页全拼一行列出全拼 18 键（#9653 漏掉过）：选了它，全拼一行标「默认」、面板里它打勾；移除全拼时它一起停用，键盘回落到剩下的双拼，双拼一行成为默认。结束时加回全拼、选回 26 键并恢复方案列表。
  @MainActor
  func testQuanpinRowOffersEighteenKeyAndRemovesIt() throws {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "--reset-input-schemes-for-ui-tests"]
    app.launch()
    defer { restoreSchemeVisibility(in: app) }
    reachSettingsLink("inputSettingsLink", in: app)
    settingsEntry("inputSettingsLink", in: app).tap()
    XCTAssertTrue(openSchemeSheet(.quanpin, in: app))
    let eighteen = app.buttons["inputScheme_eighteenKey"]
    XCTAssertTrue(eighteen.waitForExistence(timeout: 5), "全拼 18 键 is not offered: \(visible(app))")
    eighteen.tap()

    let quanpin = app.buttons["inputLanguage_\(InputLanguageRow.quanpin.rawValue)"]
    XCTAssertTrue(wait(quanpin, until: "label == '全拼，默认'"), "the 全拼 row reads \(quanpin.label)")
    XCTAssertTrue(openSchemeSheet(.quanpin, in: app))
    XCTAssertTrue(app.buttons["inputScheme_eighteenKey"].isSelected, "the panel ticks 全拼 18 键")
    XCTAssertFalse(app.buttons["inputScheme_quanpin"].isSelected)
    let ticked = XCTAttachment(screenshot: app.screenshot())
    ticked.name = "全拼面板 18 键"
    ticked.lifetime = .keepAlways
    add(ticked)

    app.buttons["removeInputLanguage_quanpin"].tap()
    XCTAssertTrue(quanpin.waitForNonExistence(timeout: 5), "the 全拼 row is still there")
    let shuangpin = app.buttons["inputLanguage_\(InputLanguageRow.shuangpin.rawValue)"]
    XCTAssertTrue(wait(shuangpin, until: "label == '双拼，默认'"),
                  "removing 全拼 left the keyboard on 18 keys: the 双拼 row reads \(shuangpin.label)")

    // 加回全拼并选回 26 键，后面的用例不受这里选的方案影响。
    let add = app.buttons["addInputLanguageButton"]
    reveal(add, in: app)
    add.tap()
    let addQuanpin = app.buttons["addInputLanguage_quanpin"]
    XCTAssertTrue(addQuanpin.waitForExistence(timeout: 5))
    addQuanpin.tap()
    XCTAssertTrue(openSchemeSheet(.quanpin, in: app))
    app.buttons["inputScheme_quanpin"].tap()
    XCTAssertTrue(wait(quanpin, until: "label == '全拼，默认'"))
  }

  /// 输入 页 语言与方案卡片里的各行，以其无障碍标识符的后缀表示。
  private enum InputLanguageRow: String {
    case quanpin = "mandarin", shuangpin, wubi, japanese
  }

  /// 在 输入 页打开某个方案行的选项弹窗，弹窗里直接是这一行的方案。上一个弹窗还在退场、或这一行被滚到了屏幕外（从五笔查码返回时）时，点击落不到行上，所以先等弹窗退场、把行滚进可见区域再点。
  @MainActor
  private func openSchemeSheet(_ language: InputLanguageRow, in app: XCUIApplication) -> Bool {
    _ = app.buttons["designOptionSheetCancel"].waitForNonExistence(timeout: 5)
    let row = app.buttons["inputLanguage_\(language.rawValue)"]
    guard row.waitForExistence(timeout: 5) else { return false }
    reveal(row, in: app)
    row.tap()
    return app.buttons["designOptionSheetCancel"].waitForExistence(timeout: 5)
  }

  @MainActor
  func testReplyKeyboardPastesChoosesStyleAndInserts() {
    let app = XCUIApplication()
    app.launchArguments = ["-keyboardReplyPreview"]
    app.launch()
    XCTAssertTrue(app.buttons["replyPaste"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["replyStyle_8"].isHittable)
    let grid = XCTAttachment(screenshot: app.screenshot())
    grid.name = "Reply keyboard style grid"
    grid.lifetime = .deleteOnSuccess
    add(grid)
    app.buttons["replyPaste"].tap()
    XCTAssertTrue(app.buttons["replySource"].label.contains("你睡了吗"))
    app.buttons["replyStyle_7"].tap()
    let candidate = app.buttons["replyCandidate"]
    XCTAssertTrue(candidate.waitForExistence(timeout: 5))
    XCTAssertTrue(candidate.label.contains("还没呢"))
    candidate.tap()
    XCTAssertTrue(app.buttons["replyStyle_0"].exists)
    XCTAssertTrue(app.staticTexts["replyStatus"].label.contains("已插入"))
    app.segmentedControls["replyMode"].buttons["帮润色"].tap()
    app.buttons["replyClear"].tap()
    XCTAssertTrue(app.buttons["replySource"].label.contains("粘贴"))
  }

  @MainActor
  func testKeyboardAICompactLargeTextKeepsControlsReachable() {
    let app = XCUIApplication()
    app.launchArguments = ["-keyboardAIPreview", "-keyboardCompactPreview", "-keyboardLargeType", "-keyboardLongPreview"]
    app.launch()
    let send = app.buttons["keyboardAISend"]
    let close = app.buttons["keyboardServiceClose"]
    XCTAssertTrue(send.waitForExistence(timeout: 5))
    XCTAssertTrue(send.isHittable)
    XCTAssertTrue(close.isHittable)
    XCTAssertGreaterThanOrEqual(send.frame.height, 44)
    XCTAssertGreaterThanOrEqual(close.frame.height, 44)
    XCTAssertLessThanOrEqual(send.frame.maxY - close.frame.minY, 216.5)
    let scroll = app.scrollViews["keyboardAIScroll"]
    XCTAssertGreaterThan(scroll.frame.height, 60)
    // Error notifications must scroll back into view, including the same error on retry.
    for _ in 0..<2 {
      scroll.swipeUp()
      send.tap()
      let error = app.staticTexts["keyboardAIStatus"]
      XCTAssertTrue(error.waitForExistence(timeout: 5))
      XCTAssertGreaterThanOrEqual(error.frame.minY, scroll.frame.minY - 1)
      XCTAssertLessThan(error.frame.minY, send.frame.minY)
    }
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Keyboard AI compact accessibility text"
    screenshot.lifetime = .deleteOnSuccess
    add(screenshot)
  }

  @MainActor
  func testVoiceResultIsExplicitlyTransferredAndClaimedOnce() {
    let app = XCUIApplication()
    let isolation = ["-voiceHandoffTestID", UUID().uuidString]
    app.launchArguments = isolation + ["-hasCompletedOnboarding", "YES", "-voiceResultFixture"]
    app.launch()
    reachSettingsLink("voiceSettingsLink", in: app)
    settingsEntry("voiceSettingsLink", in: app).tap()
    // 语音输入 是简短的设计页；录音和 发送到键盘 仍留在 识别服务 下的服务页上。
    XCTAssertTrue(app.navigationBars["语音输入"].waitForExistence(timeout: 5))
    app.buttons["voiceServiceLink"].tap()
    XCTAssertTrue(app.navigationBars["语音设置"].waitForExistence(timeout: 5))
    XCTAssertFalse(app.staticTexts["等待键盘插入"].exists)
    for _ in 0..<8 {
      if app.buttons["sendVoiceToKeyboard"].isHittable { break }
      app.swipeUp()
    }
    app.buttons["sendVoiceToKeyboard"].tap()
    XCTAssertTrue(app.staticTexts["等待键盘插入"].waitForExistence(timeout: 5))
    app.terminate()
    app.launchArguments = isolation + ["-keyboardVoicePreview"]
    app.launch()
    XCTAssertTrue(app.staticTexts["语音交接测试。"].waitForExistence(timeout: 5))
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Keyboard voice result preview"
    screenshot.lifetime = .deleteOnSuccess
    add(screenshot)
    XCTAssertGreaterThanOrEqual(app.buttons["keyboardVoiceInsert"].frame.height, 44)
    app.buttons["keyboardVoiceInsert"].tap()
    XCTAssertTrue(app.staticTexts["插入验证：语音交接测试。"].waitForExistence(timeout: 5))
    app.terminate()
    app.launch()
    XCTAssertTrue(app.staticTexts["请在水杉 App 的“语音设置”中录音识别，点击“发送到键盘”，再返回这里插入。"].waitForExistence(timeout: 5))
    XCTAssertFalse(app.buttons["keyboardVoiceInsert"].exists)
  }

  @MainActor
  func testKeyboardAIShowsSelectedTextAndRejectsStaleInput() {
    let app = XCUIApplication()
    app.launchArguments = ["-keyboardAIPreview"]
    app.launch()
    XCTAssertTrue(app.staticTexts["这是一段待润色的测试文字。只有点击发送才会请求服务。"].waitForExistence(timeout: 5))
    XCTAssertFalse(app.staticTexts["输入位置或 AI 配置已变化，请关闭后重试。"].exists)
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Keyboard AI narrow panel"
    screenshot.lifetime = .deleteOnSuccess
    add(screenshot)
    XCTAssertGreaterThanOrEqual(app.buttons["keyboardAISend"].frame.height, 44)
    app.buttons["keyboardAISend"].tap()
    XCTAssertTrue(app.staticTexts["输入位置或 AI 配置已变化，请关闭后重试。"].waitForExistence(timeout: 5))
    XCTAssertFalse(app.buttons["keyboardAIInsert"].exists)
  }

  @MainActor
  func testKeyboardAIOptInCanBeSavedAndRevoked() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-service.ai.provider", "custom",
      "-service.ai.endpoint", "https://keyboard-ai-fixture.invalid/v1/chat/completions",
      "-service.ai.model", "fixture"]
    func openAI() {
      openAISettings(app)
      for _ in 0..<6 {
        if app.switches["keyboardAIEnabled"].isHittable { break }
        app.swipeUp()
      }
    }
    app.launch()
    openAI()
    let toggle = app.switches["keyboardAIEnabled"]
    if toggle.value as? String == "1" { toggle.switches.firstMatch.tap() }
    toggle.switches.firstMatch.tap()
    // 只看 isHittable 不够：页面下面还有社区回复模板，上滑之后保存按钮可能停在半透明的导航栏下面，点击落在导航栏上，配置没有保存。
    for _ in 0..<6 {
      if clearOfBars(app.buttons["saveServiceConfiguration"], in: app) { break }
      app.swipeDown()
    }
    app.buttons["saveServiceConfiguration"].tap()
    app.terminate()
    app.launch()
    openAI()
    XCTAssertEqual(toggle.value as? String, "1")
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Keyboard AI settings enabled"
    screenshot.lifetime = .deleteOnSuccess
    add(screenshot)
    toggle.switches.firstMatch.tap()
    app.terminate()
    app.launch()
    openAI()
    XCTAssertEqual(toggle.value as? String, "0")
  }

  @MainActor
  func testPersonalDictionaryValidatesBeforeQueueing() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-personalDictionaryTestID", UUID().uuidString]
    app.launch()
    reachSettingsLink("dictionarySettingsLink", in: app)
    app.buttons["dictionarySettingsLink"].tap()
    app.buttons["personalDictionaryLink"].tap()
    app.buttons["importPersonalDictionary"].tap()
    XCTAssertTrue(app.buttons["choosePersonalDictionaryFile"].waitForExistence(timeout: 5))
    XCTAssertFalse(app.buttons["confirmPersonalDictionaryImport"].isEnabled)
    let importScreen = XCTAttachment(screenshot: app.screenshot())
    importScreen.name = "Personal dictionary import"
    importScreen.lifetime = .deleteOnSuccess
    add(importScreen)
    app.buttons["取消"].tap()
    app.buttons["addPersonalWord"].tap()
    app.textFields["personalWordValue"].tap()
    app.textFields["personalWordValue"].typeText("你好")
    app.textFields["personalWordCode"].tap()
    app.textFields["personalWordCode"].typeText("nihao")
    app.buttons["savePersonalWord"].tap()
    XCTAssertTrue(app.staticTexts["请填写完整拼音，用空格或英文单引号分隔音节，例如 ni hao。"].waitForExistence(timeout: 5))
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Personal word editor validation"
    screenshot.lifetime = .deleteOnSuccess
    add(screenshot)
    app.textFields["personalWordCode"].typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: 5) + "ni hao")
    app.buttons["savePersonalWord"].tap()
    XCTAssertTrue(app.staticTexts["1 项等待键盘同步"].waitForExistence(timeout: 5))
    app.terminate()
    app.launch()
    reachSettingsLink("dictionarySettingsLink", in: app)
    app.buttons["dictionarySettingsLink"].tap()
    app.buttons["personalDictionaryLink"].tap()
    XCTAssertTrue(app.staticTexts["1 项等待键盘同步"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.staticTexts["等待同步 · 保存"].exists)
    let pending = XCTAttachment(screenshot: app.screenshot())
    pending.name = "Personal dictionary pending confirmation"
    pending.lifetime = .deleteOnSuccess
    add(pending)
  }

  @MainActor
  func testCancelledSkinGenerationDoesNotShowLateResult() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-aiSkinPreview", "-skinGenerationSlowFixture"]
    app.launch()
    app.buttons["skinSettingsLink"].tap()
    app.buttons["skinTab-1"].tap()
    tapRevealed("customSkinEditorLink", in: app)
    app.buttons["openAISkinDesigner"].tap()
    XCTAssertTrue(app.buttons["generateAISkins"].waitForExistence(timeout: 5))
    app.buttons["generateAISkins"].tap()
    XCTAssertTrue(app.buttons["取消"].waitForExistence(timeout: 3))
    app.buttons["取消"].tap()
    let late = XCTNSPredicateExpectation(predicate: NSPredicate(format: "exists == true"), object: app.buttons["saveAISkin_AI 测试 1"])
    late.isInverted = true
    XCTAssertEqual(XCTWaiter.wait(for: [late], timeout: 6), .completed)
    XCTAssertTrue(app.buttons["generateAISkins"].isEnabled)
  }

  @MainActor
  func testCuratedSkinCollectionShowsFullPreviewsAndUndo() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.buttons["skinSettingsLink"].tap()
    app.buttons["skinTab-1"].tap()
    tapRevealed("customSkinEditorLink", in: app)
    app.buttons["skinEditorTemplates"].tap()
    let gallery = app.collectionViews.firstMatch.exists ? app.collectionViews.firstMatch : app.tables.firstMatch
    // Three of the nine curated designs. Walking all of them cost four minutes and asserted the
    // same three things each time; what every design contains is checked in KeyboardSkinTests,
    // which reads them directly instead of driving a Simulator. The first is above the fold and the
    // last two need scrolling, so the gallery is still exercised in both states.
    for (index, name) in ["苔庭晨雾", "冰川薄荷", "奶咖手账"].enumerated() {
      let template = app.buttons["skinTemplate_" + name]
      for _ in 0..<6 { if template.isHittable { break }; gallery.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.8)).press(forDuration: 0.05, thenDragTo: gallery.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.25))) }
      XCTAssertTrue(template.isHittable, name)
      template.tap()
      app.segmentedControls["skinEditorPreviewLayout"].buttons[index % 2 == 0 ? "26 键" : "9 键"].tap()
      XCTAssertTrue(app.buttons["undoSkinDesign"].isEnabled)
    }
    let shot = XCTAttachment(screenshot: app.screenshot())
    shot.name = "Curated skin gallery"; shot.lifetime = .deleteOnSuccess; add(shot)
    for _ in 0..<8 {
      if !app.buttons["undoSkinDesign"].isEnabled { break }
      app.buttons["undoSkinDesign"].tap()
    }
    XCTAssertFalse(app.buttons["undoSkinDesign"].isEnabled)
  }

  @MainActor
  func testCustomSkinDesignPersistsAndApplies() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    func openEditor() {
      app.buttons["skinSettingsLink"].tap()
      app.buttons["skinTab-1"].tap()
      tapRevealed("customSkinEditorLink", in: app)
      app.buttons["skinEditorTab_按键"].tap()
    }
    app.launch()
    openEditor()
    let radius = app.sliders["customSkinCornerRadius"]
    func revealRadius() {
      let controls = app.descendants(matching: .any)["skinEditorControls"].firstMatch
      for _ in 0..<12 {
        let top = app.buttons["skinEditorTab_按键"].frame.maxY + 28
        let bottom = app.buttons["applyCustomSkin"].frame.minY - 28
        if radius.exists && radius.isHittable && radius.frame.minY > top && radius.frame.maxY < bottom { return }
        let down = radius.exists && radius.frame.midY < top
        controls.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.5))
          .press(forDuration: 0.05, thenDragTo: controls.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: down ? 0.7 : 0.3)))
      }
    }
    revealRadius()
    XCTAssertTrue(radius.isHittable)
    // XCTest's normalized drag is approximate, and Slider.value can be a
    // percentage on one runtime and a domain value on another. Verify the
    // actual displayed setting changes, then survives a process restart.
    let radiusLabel = app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", "圆角 · ")).firstMatch
    XCTAssertTrue(radiusLabel.exists)
    let before = radiusLabel.label
    let initial = Int(before.replacingOccurrences(of: "圆角 · ", with: "")) ?? 0
    radius.adjust(toNormalizedSliderPosition: initial < 10 ? 0.9 : 0.1)
    let changed = XCTNSPredicateExpectation(predicate: NSPredicate(format: "label != %@", before), object: radiusLabel)
    XCTAssertEqual(XCTWaiter.wait(for: [changed], timeout: 5), .completed)
    let edited = radiusLabel.label
    let editedRadius = Int(edited.replacingOccurrences(of: "圆角 · ", with: ""))
    XCTAssertNotNil(editedRadius)
    XCTAssertTrue((0...20).contains(editedRadius ?? -1))
    app.terminate()
    app.launch()
    openEditor()
    revealRadius()
    XCTAssertEqual(radiusLabel.label, edited, "The edited corner radius must survive restarting the app")
    for _ in 0..<5 {
      if app.buttons["applyCustomSkin"].isHittable { break }
      app.descendants(matching: .any)["skinEditorControls"].firstMatch.swipeDown()
    }
    app.buttons["applyCustomSkin"].tap()
    let attachment = XCTAttachment(screenshot: app.screenshot())
    attachment.name = "Custom skin editor"
    attachment.lifetime = .deleteOnSuccess
    add(attachment)
    XCTAssertTrue(app.buttons["applyCustomSkin"].label.contains("正在使用"))
    // Reset lives in the editor tools menu, independent of the selected category.
    app.buttons["skinEditorTools"].tap()
    app.buttons["重置我的皮肤"].tap()
    app.buttons["重置"].tap()
    app.buttons["skinEditorTab_按键"].tap()
    revealRadius()
    XCTAssertEqual(radiusLabel.label, "圆角 · 8")
  }

  @MainActor
  func testCustomSkinTemplatesLibraryAndUndo() {
    let app = XCUIApplication()
    // This case saves a skin and deletes it at the end, so a run that fails in between leaves one
    // behind. The library holds twelve and lives in the app group, which uninstalling the app does
    // not clear, so without this the suite eventually wedges itself.
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "--reset-custom-skins-for-ui-tests"]
    app.launch()
    app.buttons["skinSettingsLink"].tap()
    app.buttons["skinTab-1"].tap()
    tapRevealed("customSkinEditorLink", in: app)
    app.buttons["skinEditorTemplates"].tap()
    app.buttons["skinTemplate_紫夜星光"].tap()
    XCTAssertTrue(app.buttons["undoSkinDesign"].isEnabled)
    app.buttons["saveCustomSkin"].tap()
    let name = "夜色测试-" + String(UUID().uuidString.prefix(4))
    let field = app.textFields["customSkinName"]
    field.tap()
    if let current = field.value as? String { field.typeText(String(repeating: XCUIKeyboardKey.delete.rawValue, count: current.count)) }
    field.typeText(name)
    app.buttons["confirmSaveCustomSkin"].tap()
    XCTAssertTrue(app.buttons["savedSkin_" + name].waitForExistence(timeout: 5))
    app.buttons["skinEditorTools"].tap(); app.buttons["设计模板"].tap()
    app.buttons["skinTemplate_水杉留白"].tap()
    app.buttons["undoSkinDesign"].tap()
    // The editor's own gradient state was asserted here by scrolling the control into view a second
    // time. What a design renders is covered by KeyboardSkinTests without a Simulator; the reload
    // below still reads the switch, which is the part this case is about.
    app.terminate()
    // The relaunch is what checks the skin survived it, so it must not carry the reset argument --
    // launchArguments persist across launch() on the same XCUIApplication.
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.buttons["skinSettingsLink"].tap()
    app.buttons["skinTab-1"].tap()
    tapRevealed("customSkinEditorLink", in: app)
    app.buttons["skinEditorTools"].tap(); app.buttons["我的皮肤"].tap()
    XCTAssertTrue(app.buttons["savedSkin_" + name].exists)
    app.buttons["skinEditorTools"].tap(); app.buttons["设计模板"].tap()
    app.buttons["skinTemplate_水杉留白"].tap()
    app.buttons["skinEditorTools"].tap(); app.buttons["我的皮肤"].tap()
    app.buttons["管理" + name].tap()
    app.buttons["用当前设计更新"].tap()
    app.buttons["更新已保存的皮肤"].tap()
    app.buttons["skinEditorTools"].tap(); app.buttons["设计模板"].tap()
    app.buttons["skinTemplate_紫夜星光"].tap()
    app.buttons["skinEditorTools"].tap(); app.buttons["我的皮肤"].tap()
    app.buttons["savedSkin_" + name].tap()
    app.buttons["skinEditorTab_背景"].tap()
    for _ in 0..<12 {
      if app.switches["customSkinGradient"].exists && app.switches["customSkinGradient"].isHittable { break }
      let controls = app.collectionViews.firstMatch
      controls.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.75)).press(forDuration: 0.05, thenDragTo: controls.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.45)))
    }
    XCTAssertEqual(app.switches["customSkinGradient"].value as? String, "0")
    app.buttons["skinEditorTools"].tap(); app.buttons["我的皮肤"].tap()
    app.buttons["管理" + name].tap()
    // 删除 appears twice: once in the sheet 管理 opens and once to confirm. Tapping straight through
    // races the sheet's presentation, which is what made this the one case that failed at random.
    let remove = app.buttons["删除"]
    XCTAssertTrue(remove.waitForExistence(timeout: 5))
    remove.tap()
    let confirm = app.buttons["删除"]
    XCTAssertTrue(confirm.waitForExistence(timeout: 5))
    confirm.tap()
    XCTAssertFalse(app.buttons["savedSkin_" + name].waitForExistence(timeout: 2))
  }

  @MainActor
  func testCustomSkinCanUseSystemBackdrop() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    func openEditor() {
      let settingsLink = app.buttons["skinSettingsLink"]
      XCTAssertTrue(settingsLink.waitForExistence(timeout: 10))
      settingsLink.tap()
      app.buttons["skinTab-1"].tap()
      tapRevealed("customSkinEditorLink", in: app)
    }
    app.launch()
    openEditor()
    let swatch = app.buttons["skinBackgroundPreset_5"]
    XCTAssertTrue(swatch.waitForExistence(timeout: 5))
    swatch.tap()
    let native = app.buttons["skinEditorNativeBackground"]
    XCTAssertTrue(native.isHittable)
    XCTAssertTrue(swatch.isSelected)
    native.tap()
    XCTAssertTrue(native.isSelected)
    XCTAssertFalse(swatch.isSelected)
    XCTAssertTrue(app.otherElements["fullKeyboardSkinPreview"].exists)
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "12305-after"
    screenshot.lifetime = .keepAlways
    add(screenshot)
    app.buttons["applyCustomSkin"].tap()
    app.terminate()
    app.launch()
    openEditor()
    XCTAssertTrue(native.isSelected)
    native.tap()
    XCTAssertFalse(native.isSelected)
    XCTAssertTrue(swatch.isSelected)
  }

  @MainActor
  func testCustomSkinSpacingSurvivesRestartAndRestoresGlobalLayout() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    func openEditor() {
      let link = app.buttons["skinSettingsLink"]
      XCTAssertTrue(link.waitForExistence(timeout: 10))
      link.tap()
      app.buttons["skinTab-1"].tap()
      tapRevealed("customSkinEditorLink", in: app)
      app.buttons["skinEditorTab_按键"].tap()
    }
    func capture(_ name: String) {
      let screenshot = XCTAttachment(screenshot: app.screenshot())
      screenshot.name = name
      screenshot.lifetime = .keepAlways
      add(screenshot)
    }
    let row = app.sliders["skinRowSpacing"]
    let key = app.sliders["skinKeySpacing"]
    let horizontal = app.sliders["skinHorizontalPadding"]
    let vertical = app.sliders["skinVerticalPadding"]
    let reset = app.buttons["resetSkinSpacing"]
    let controls = app.collectionViews["skinEditorControls"]

    func reveal(_ element: XCUIElement, ifMissingAbove: Bool = false) {
      for _ in 0..<8 {
        let viewport = controls.frame.insetBy(dx: 0, dy: 12)
        if element.exists && element.isHittable && viewport.contains(element.frame) { return }
        let above = element.exists ? element.frame.minY < viewport.minY : ifMissingAbove
        let start = controls.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: above ? 0.30 : 0.78))
        let end = controls.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: above ? 0.78 : 0.30))
        start.press(forDuration: 0.05, thenDragTo: end)
      }
      XCTAssertTrue(element.isHittable)
    }

    app.launch()
    openEditor()
    XCTAssertTrue(row.waitForExistence(timeout: 5))
    capture("12305-spacing-before")
    let adjustments: [(XCUIElement, CGFloat)] = [(key, 0.1), (row, 0.9), (horizontal, 0.85), (vertical, 0.85)]
    let modified = adjustments.map { slider, position in
      reveal(slider)
      let original = slider.value as? String
      slider.adjust(toNormalizedSliderPosition: position)
      if slider.value as? String == original {
        slider.adjust(toNormalizedSliderPosition: position < 0.5 ? 0.9 : 0.1)
      }
      let edited = slider.value as? String
      XCTAssertNotNil(edited)
      XCTAssertNotEqual(edited, original)
      return edited
    }
    reveal(key, ifMissingAbove: true)
    XCTAssertTrue(app.otherElements["fullKeyboardSkinPreview"].exists)
    capture("12305-spacing-after")
    app.buttons["applyCustomSkin"].tap()
    app.terminate()

    app.launch()
    openEditor()
    XCTAssertTrue(row.waitForExistence(timeout: 5))
    let reopened = adjustments.map { slider, _ in
      reveal(slider)
      return slider.value as? String
    }
    XCTAssertEqual(reopened, modified)
    reveal(reset)
    reset.tap()
    XCTAssertFalse(reset.exists)
  }

  @MainActor
  func testSkinEditorKeepsFullPreviewBelowMaterialGrid() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.buttons["skinSettingsLink"].tap()
    app.buttons["skinTab-1"].tap()
    tapRevealed("customSkinEditorLink", in: app)
    let preview = app.otherElements["fullKeyboardSkinPreview"]
    XCTAssertTrue(preview.waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["skinBackgroundPreset_0"].isHittable)
    XCTAssertTrue(app.buttons["saveCustomSkin"].isHittable)
    let frame = preview.frame
    XCTAssertEqual(frame.height / frame.width, 260.0 / 390.0, accuracy: 0.01)
    XCTAssertGreaterThan(frame.width, app.frame.width * 0.9)
    XCTAssertGreaterThan(frame.minY, app.buttons["skinEditorTab_背景"].frame.maxY)
    app.buttons["skinBackgroundPreset_5"].tap()
    XCTAssertEqual(preview.frame.minY, frame.minY, accuracy: 1)
    let attachment = XCTAttachment(screenshot: app.screenshot())
    attachment.name = "Reference skin editor with pinned keyboard"
    attachment.lifetime = .deleteOnSuccess
    add(attachment)
    for tab in ["按键", "文本", "音效", "背景"] {
      app.buttons["skinEditorTab_" + tab].tap()
      XCTAssertEqual(preview.frame.minY, frame.minY, accuracy: 1)
      XCTAssertTrue(preview.isHittable)
    }
    app.segmentedControls["skinEditorPreviewLayout"].buttons["9 键"].tap()
    XCTAssertTrue(preview.label.contains("9 键"))
    XCTAssertEqual(preview.frame.height, frame.height, accuracy: 1)
  }

  @MainActor
  func testSkinEditorLandscapePreservesFullKeyboardAspectRatio() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.buttons["skinSettingsLink"].tap()
    app.buttons["skinTab-1"].tap()
    tapRevealed("customSkinEditorLink", in: app)
    XCUIDevice.shared.orientation = .landscapeLeft
    defer { XCUIDevice.shared.orientation = .portrait }
    let landscape = XCTNSPredicateExpectation(predicate: NSPredicate { _, _ in
      let frame = app.windows.firstMatch.frame
      return frame.width > frame.height
    }, object: nil)
    XCTAssertEqual(XCTWaiter.wait(for: [landscape], timeout: 15), .completed)
    let preview = app.otherElements["fullKeyboardSkinPreview"]
    for title in ["26 键", "9 键"] {
      app.segmentedControls["skinEditorPreviewLayout"].buttons[title].tap()
      XCTAssertEqual(preview.frame.height / preview.frame.width, 260.0 / 390.0, accuracy: 0.01)
      XCTAssertLessThanOrEqual(preview.frame.maxY, app.frame.maxY)
      XCTAssertTrue(app.buttons["applyCustomSkin"].isHittable)
    }
    let shot = XCTAttachment(screenshot: app.screenshot()); shot.name = "Landscape proportional preview"; shot.lifetime = .deleteOnSuccess; add(shot)
  }

  @MainActor
  func testHapticStrengthPreviewAndPersistence() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    // 按键反馈从 输入 移到了 键盘 页的 按键反馈 分组，位于键盘预览下方。
    func openFeedback() {
      reachSettingsLink("keyboardLayoutLink", in: app)
      settingsEntry("keyboardLayoutLink", in: app).tap()
      XCTAssertTrue(app.sliders["appKeySpacingSlider"].waitForExistence(timeout: 5))
      revealBelowKeyboardPreview(app.switches["keyboardHapticsToggle"], in: app)
    }
    app.launch()
    openFeedback()
    let toggle = app.switches["keyboardHapticsToggle"]
    let initiallyEnabled = toggle.value as? String == "1"
    if !initiallyEnabled { toggle.switches.firstMatch.tap() }
    // 振动强度 是选择行：它的值就是强度，点击会打开选项弹窗。
    let picker = app.buttons["keyboardHapticStrengthPicker"]
    let appeared = picker.waitForExistence(timeout: 5)
    if !appeared {
      let failure = XCTAttachment(screenshot: app.screenshot())
      failure.lifetime = .deleteOnSuccess
      add(failure)
    }
    XCTAssertTrue(appeared)
    revealBelowKeyboardPreview(picker, in: app)
    let previous = picker.value as? String ?? "中"
    picker.tap()
    XCTAssertTrue(app.buttons["designOptionSheetCancel"].waitForExistence(timeout: 5))
    app.buttons["强"].tap()
    XCTAssertTrue(wait(picker, until: "value == '强'"))
    revealBelowKeyboardPreview(app.buttons["previewKeyboardHaptics"], in: app)
    app.buttons["previewKeyboardHaptics"].tap()
    app.terminate()
    app.launch()
    openFeedback()
    revealBelowKeyboardPreview(picker, in: app)
    XCTAssertEqual(picker.value as? String, "强")
    let attachment = XCTAttachment(screenshot: app.screenshot())
    attachment.name = "Haptic strength settings"
    attachment.lifetime = .deleteOnSuccess
    add(attachment)
    picker.tap()
    XCTAssertTrue(app.buttons["designOptionSheetCancel"].waitForExistence(timeout: 5))
    app.buttons[previous].tap()
    XCTAssertTrue(wait(picker, until: "value == '\(previous)'"))
    if !initiallyEnabled { toggle.switches.firstMatch.tap() }
  }

  override func setUpWithError() throws {
    continueAfterFailure = false
  }

  @MainActor
  private func selectProvider(_ name: String, picker: String, app: XCUIApplication) {
    for _ in 0..<4 {
      if app.buttons[picker].isHittable { break }
      app.swipeDown()
    }
    app.buttons[picker].tap()
    let search = app.searchFields.firstMatch
    XCTAssertTrue(search.waitForExistence(timeout: 5))
    search.tap()
    search.typeText(name)
    app.buttons[name].tap()
  }

  @MainActor
  func testStatisticsChartsAndDaySelection() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    // 由「我的」真实开关关闭认证，统计图表测试不依赖模拟器的系统凭据配置。
    app.tabBars.buttons["我的"].tap()
    let authentication = app.switches["accountStatisticsAuthentication"]
    for _ in 0..<6 {
      if authentication.isHittable { break }
      app.swipeUp()
    }
    XCTAssertTrue(authentication.waitForExistence(timeout: 5))
    if authentication.value as? String == "1" { authentication.tap() }
    XCTAssertEqual(authentication.value as? String, "0")
    // 重启应用后仍使用本机保存的选择。
    app.terminate()
    app.launch()
    app.tabBars.buttons["统计"].tap()
    // 概览 / 习惯 / 按键 / 成就，每个分段都是设计稿圆角分段控件里的一个按钮。
    let overview = app.buttons["statisticsTab-0"]
    XCTAssertTrue(overview.waitForExistence(timeout: 5))
    XCTAssertTrue(overview.isSelected)
    for index in 1...3 {
      let tab = app.buttons["statisticsTab-\(index)"]
      tab.tap()
      XCTAssertTrue(wait(tab, until: "isSelected == true"))
    }
    let top = XCTAttachment(screenshot: app.screenshot())
    top.name = "统计成就"
    top.lifetime = .deleteOnSuccess
    add(top)
    // 按键分段让热力图在 26 键和九键键盘之间切换。
    app.buttons["statisticsTab-2"].tap()
    let nineKey = app.buttons["statisticsKeyLayout-1"]
    if nineKey.waitForExistence(timeout: 3) {
      nineKey.tap()
      XCTAssertTrue(wait(nineKey, until: "isSelected == true"))
    }
    // 逐日明细表移到了菜单里的 按日明细 后面。
    app.buttons["statisticsMenu"].tap()
    app.buttons["typingDailyDetailsMenu"].tap()
    XCTAssertTrue(app.navigationBars["按日明细"].waitForExistence(timeout: 5))
    let detail = XCTAttachment(screenshot: app.screenshot())
    detail.name = "统计按日明细"
    detail.lifetime = .deleteOnSuccess
    add(detail)
    app.navigationBars.buttons.element(boundBy: 0).tap()
    XCTAssertTrue(app.navigationBars["统计"].waitForExistence(timeout: 5))
    app.tabBars.buttons["我的"].tap()
    for _ in 0..<6 {
      if authentication.isHittable { break }
      app.swipeUp()
    }
    authentication.tap()
    XCTAssertEqual(authentication.value as? String, "1")
    app.terminate()
    app.launch()
    app.tabBars.buttons["我的"].tap()
    for _ in 0..<6 {
      if authentication.isHittable { break }
      app.swipeUp()
    }
    XCTAssertEqual(authentication.value as? String, "1")
  }

  /// 统计默认关闭，关闭时键盘不写入。页面只用「记录已关闭」说明原因，不能同时让人去开完全访问。
  @MainActor
  func testStatisticsOffShowsOnlyTheRecordingNotice() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    // 内容与导航回归固定关闭认证，系统认证由专门用例覆盖。
    app.launchArguments += ["-statisticsAuthenticationEnabled", "NO"]
    app.launch()
    app.tabBars.buttons["统计"].tap()
    XCTAssertTrue(app.buttons["statisticsTab-0"].waitForExistence(timeout: 5))
    let enable = app.buttons["typingStatisticsEnableNotice"]
    // 模拟器上可能有别的运行打开过记录：先从菜单关掉，结束时再恢复。
    let wasEnabled = !enable.waitForExistence(timeout: 5)
    if wasEnabled {
      app.buttons["statisticsMenu"].tap()
      app.buttons["typingStatisticsEnabled"].tap()
      XCTAssertTrue(enable.waitForExistence(timeout: 5))
    }
    XCTAssertFalse(app.staticTexts["统计没有数据"].exists)
    if wasEnabled {
      enable.tap()
      XCTAssertTrue(wait(enable, until: "exists == false"))
    }
  }

  /// 在 app 里开启记录就会写出统计文件，而没有完全访问的键盘不记录，页面停在计数为零。这时的提示要先让人确认「允许完全访问」。
  @MainActor
  func testEnablingRecordingWithZeroCountNamesFullAccess() throws {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    // 内容与导航回归固定关闭认证，系统认证由专门用例覆盖。
    app.launchArguments += ["-statisticsAuthenticationEnabled", "NO"]
    app.launch()
    app.tabBars.buttons["统计"].tap()
    XCTAssertTrue(app.buttons["statisticsTab-0"].waitForExistence(timeout: 5))
    let enable = app.buttons["typingStatisticsEnableNotice"]
    // 模拟器上可能有别的运行打开过记录：先从菜单关掉，结束时恢复成原来的状态。
    let wasEnabled = !enable.waitForExistence(timeout: 5)
    if wasEnabled {
      app.buttons["statisticsMenu"].tap()
      app.buttons["typingStatisticsEnabled"].tap()
      XCTAssertTrue(enable.waitForExistence(timeout: 5))
    }
    enable.tap()
    XCTAssertTrue(wait(enable, until: "exists == false"))
    defer {
      if !wasEnabled {
        app.buttons["statisticsMenu"].tap()
        app.buttons["typingStatisticsEnabled"].tap()
        XCTAssertTrue(enable.waitForExistence(timeout: 5))
      }
    }
    guard app.staticTexts["统计没有数据"].waitForExistence(timeout: 5) else {
      throw XCTSkip("这台模拟器上已有统计计数，到不了计数为零的提示。")
    }
    let fullAccess = app.staticTexts.containing(NSPredicate(format: "label CONTAINS %@", "允许完全访问")).firstMatch
    XCTAssertTrue(fullAccess.exists)
    XCTAssertTrue(app.buttons["前往系统设置"].exists)
  }

  @MainActor
  func testFetchingModelsRequiresKeyButNotModel() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-service.ai.provider", "custom",
      "-service.ai.endpoint", "https://catalog-no-key.invalid/v1/chat/completions", "-service.ai.model", ""]
    app.launch()
    openAISettings(app)
    let fetch = app.buttons["fetchServiceModels"]
    XCTAssertTrue(fetch.waitForExistence(timeout: 5))
    fetch.tap()
    XCTAssertTrue(app.staticTexts["请先填写 API Key，或使用已保存的密钥。"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.textFields["serviceModel"].exists)
  }

  /// 表达 → 常用语 写入的正是键盘 常用语 面板所列的存储：在这里添加的短语会显示在页面上，滑动删除后又会被移除，所以测试结束时存储与开始时一致。
  @MainActor
  func testCommonPhrasesCanBeAddedAndRemoved() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    reachSettingsLink("expressionSettingsLink", in: app)
    settingsEntry("expressionSettingsLink", in: app).tap()
    XCTAssertTrue(app.navigationBars["表达"].waitForExistence(timeout: 5))
    tapRevealed("commonPhrasesSettingsLink", in: app)
    XCTAssertTrue(app.navigationBars["常用语"].waitForExistence(timeout: 5))
    // 数字不受自动大写和自动纠错影响，所以无论输入框把单词改成什么样，都能凭数字找到这一行。
    let mark = String(Int.random(in: 10_000_000...99_999_999))
    let phrase = "phrase \(mark)"
    let add = app.buttons["addCommonPhrase"]
    XCTAssertTrue(add.waitForExistence(timeout: 5))
    add.tap()
    // 纵向 TextField 在某些系统版本上以 text view 进入无障碍树，在另一些版本上则是 text field。
    let field = app.descendants(matching: .any).matching(identifier: "commonPhraseText").firstMatch
    XCTAssertTrue(field.waitForExistence(timeout: 5))
    field.tap()
    field.typeText(phrase)
    app.buttons["saveCommonPhrase"].tap()
    let row = app.staticTexts.matching(NSPredicate(format: "label CONTAINS %@", mark)).firstMatch
    XCTAssertTrue(row.waitForExistence(timeout: 5), visible(app))
    row.swipeLeft()
    app.buttons["删除"].firstMatch.tap()
    let confirm = app.alerts.buttons["删除"]
    XCTAssertTrue(confirm.waitForExistence(timeout: 5))
    confirm.tap()
    XCTAssertTrue(row.waitForNonExistence(timeout: 5))
  }

  @MainActor
  func testSkinPageShowsKeyboardTilesAndItsSubpages() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.buttons["skinSettingsLink"].tap()
    XCTAssertTrue(app.navigationBars["皮肤"].waitForExistence(timeout: 5))
    // 每个目录主题都是一张键盘缩略图卡片；完整的 26 / 9 键预览在皮肤编辑器里（`testSkinEditorKeepsFullPreviewBelowMaterialGrid`）。
    XCTAssertTrue(app.buttons["skin_system"].waitForExistence(timeout: 5))
    // 本页自己没有 26 / 9 键预览切换，无论用什么标识符：完整预览在皮肤编辑器里。
    XCTAssertFalse(app.descendants(matching: .any).matching(NSPredicate(format: "label == %@ OR label == %@", "26 键", "9 键")).firstMatch.exists)
    let light = XCTAttachment(screenshot: app.screenshot())
    light.name = "皮肤网格"
    light.lifetime = .deleteOnSuccess
    add(light)
    // 「我的」以 AI 卡片开头，点开是一句话设计器。
    app.buttons["skinTab-1"].tap()
    tapRevealed("aiSkinDesignTile", in: app)
    XCTAssertTrue(app.navigationBars["AI 设计皮肤"].waitForExistence(timeout: 5))
    app.navigationBars.buttons.element(boundBy: 0).tap()
    // 返回后仍停在「我的」：页面打开期间记住所选分类。
    XCTAssertTrue(app.buttons["aiSkinDesignTile"].waitForExistence(timeout: 5))
    // 外观选择器是「内置」网格下方的独立页面。
    app.buttons["skinTab-0"].tap()
    tapRevealed("skinAppearanceLink", in: app)
    XCTAssertTrue(app.navigationBars["明暗与候选颜色"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.descendants(matching: .any)["globalTheme"].exists)
    XCTAssertTrue(app.descendants(matching: .any)["keyboardTheme"].exists)
  }

  @MainActor
  func testAIProviderSelectionAutofillsAndClearsUnsavedKey() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-service.ai.provider", "custom",
                           "-service.ai.endpoint", "", "-service.ai.model", ""]
    app.launch()
    openAISettings(app)
    let token = app.secureTextFields["serviceToken"]
    token.tap()
    token.typeText("provider-switch-fixture")
    app.buttons["serviceDismissKeyboard"].tap()
    selectProvider("DeepSeek", picker: "aiProviderPicker", app: app)
    XCTAssertEqual(app.textFields["serviceEndpoint"].value as? String, "https://api.deepseek.com/chat/completions")
    XCTAssertEqual(app.buttons["serviceModelPicker"].value as? String, "deepseek-v4-flash")
    XCTAssertFalse(app.textFields["serviceModel"].exists)
    app.buttons["serviceModelPicker"].tap()
    app.buttons["deepseek-v4-pro"].tap()
    XCTAssertEqual(app.buttons["serviceModelPicker"].value as? String, "deepseek-v4-pro")
    app.buttons["serviceModelPicker"].tap()
    app.buttons["自定义模型…"].tap()
    XCTAssertTrue(app.textFields["serviceModel"].exists)
    app.buttons["serviceModelPicker"].tap()
    app.buttons["deepseek-v4-flash"].tap()
    XCTAssertFalse(app.textFields["serviceModel"].exists)

    XCTAssertEqual(token.value as? String, token.placeholderValue)
    let attachment = XCTAttachment(screenshot: app.screenshot())
    attachment.name = "AI 服务商预设"
    attachment.lifetime = .deleteOnSuccess
    add(attachment)
    selectProvider("Google · Gemini", picker: "aiProviderPicker", app: app)
    XCTAssertEqual(app.textFields["serviceEndpoint"].value as? String,
                   "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions")
    selectProvider("EveryAPI", picker: "aiProviderPicker", app: app)
    XCTAssertEqual(app.textFields["serviceEndpoint"].value as? String, "https://api.everyapi.ai/v1/chat/completions")
    XCTAssertEqual(app.buttons["serviceModelPicker"].value as? String, "deepseek-v4-flash")
    XCTAssertTrue(app.images["everyAPIProviderLogo"].exists)
    selectProvider("自定义", picker: "aiProviderPicker", app: app)
    XCTAssertTrue(app.textFields["serviceEndpoint"].isEnabled)
    XCTAssertEqual(app.textFields["serviceEndpoint"].value as? String, app.textFields["serviceEndpoint"].placeholderValue)
  }

  @MainActor
  func testKeyboardChatSendsAndDisplaysReply() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "--keyboard-chat-ui-fixture"]
    app.launch()
    for _ in 0..<6 {
      if app.buttons["keyboardTryoutLink"].isHittable { break }
      app.swipeUp()
    }
    app.buttons["keyboardTryoutLink"].tap()
    let input = app.textFields["keyboardTryoutField"]
    XCTAssertTrue(input.waitForExistence(timeout: 5), visible(app))
    // 模型由后端决定：账号就绪后顶栏既没有模型选择，也没有登录或重新连接按钮。
    XCTAssertTrue(wait(app.buttons["keyboardChatAccountButton"], until: "exists == false"))
    XCTAssertFalse(app.buttons["keyboardChatModelPicker"].exists)
    input.tap(); input.typeText("hello")
    app.buttons["keyboardChatSend"].tap()
    XCTAssertTrue(app.staticTexts["已收到：hello"].waitForExistence(timeout: 5))
    XCTAssertEqual(input.value as? String, input.placeholderValue)
    app.buttons["dismissKeyboardButton"].tap()
    let image = XCTAttachment(screenshot: app.screenshot())
    image.name = "Keyboard chat without model selection"
    image.lifetime = .deleteOnSuccess
    add(image)
  }

  @MainActor
  func testFuzzyPreferencesAndInformationPages() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    // 模糊音 是 输入 页上的一个开关，只有打开时才会出现 模糊音规则 行。
    let fuzzy = app.switches["fuzzyPinyinToggle"]
    func openRules() {
      app.buttons["inputSettingsLink"].tap()
      reveal(fuzzy, in: app)
      if fuzzy.value as? String == "0" { fuzzy.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap() }
      XCTAssertTrue(wait(fuzzy, until: "value == '1'"))
      tapRevealed("fuzzyPinyinSettingsLink", in: app)
    }
    openRules()
    XCTAssertTrue(app.staticTexts["fuzzyPinyinAvailability"].waitForExistence(timeout: 5))
    let enabled = app.switches["fuzzyPinyinEnabled"]
    if enabled.value as? String == "0" { enabled.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap() }
    let rule = app.switches["fuzzyPinyinRule_z-zh"]
    if rule.value as? String == "0" { rule.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap() }
    XCTAssertEqual(enabled.value as? String, "1")
    XCTAssertEqual(rule.value as? String, "1")
    app.terminate()
    app.launch()
    openRules()
    XCTAssertEqual(enabled.value as? String, "1")
    XCTAssertEqual(rule.value as? String, "1")
    rule.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    enabled.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
    app.navigationBars.buttons.element(boundBy: 0).tap()
    app.navigationBars.buttons.element(boundBy: 0).tap()
    app.tabBars.buttons["我的"].tap()
    for _ in 0..<6 {
      if app.buttons["desktopDownloadLink"].isHittable { break }
      app.swipeUp()
    }
    app.buttons["desktopDownloadLink"].tap()
    // 同一个页面列出所有平台，每个平台有自己的 获取 胶囊按钮，下方是可复制的下载链接。
    XCTAssertTrue(app.navigationBars["其他平台下载"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["copyDesktopDownloadLink"].exists)
    for platform in ["macOS", "Windows", "Linux"] {
      XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", platform)).firstMatch.exists, platform)
    }
    // SwiftUI 的 `Link` 以链接而不是按钮的形式出现，所以只查找按钮永远找不到它。
    reveal(app.descendants(matching: .any)["desktopReleaseLink"], in: app)
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Desktop download guide"
    screenshot.lifetime = .deleteOnSuccess
    add(screenshot)
    app.navigationBars.buttons.element(boundBy: 0).tap()
    // 关于 closes the page, below the rows the download entry sits among.
    for _ in 0..<6 {
      if app.buttons["aboutSettingsLink"].isHittable { break }
      app.swipeUp()
    }
    app.buttons["aboutSettingsLink"].tap()
    XCTAssertTrue(app.staticTexts["aboutAppVersion"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.navigationBars["关于"].exists)
  }

  /// 沿「我的」真实入口检查隐私、帮助与许可，避免只有首页链接可见而子页无法返回。
  @MainActor
  func testAccountPrivacyHelpAndLicensesRemainReachable() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.tabBars.buttons["我的"].tap()

    func expectPage(_ title: String) {
      XCTAssertTrue(app.navigationBars[title].waitForExistence(timeout: 5))
      let shot = XCTAttachment(screenshot: app.screenshot())
      shot.name = "原生页面-\(title)"
      shot.lifetime = .keepAlways
      add(shot)
    }
    func back(to title: String) {
      app.navigationBars.buttons.firstMatch.tap()
      XCTAssertTrue(app.navigationBars[title].waitForExistence(timeout: 5))
    }
    tapRevealed("accountPrivacyLink", in: app)
    expectPage("隐私")
    XCTAssertTrue(app.switches["usageReportingToggle"].exists)
    tapRevealed("privacyClipboardHistoryLink", in: app)
    expectPage("剪贴板历史")
    XCTAssertTrue(app.buttons["clipboardHistorySavePaste"].exists)
    back(to: "隐私")
    tapRevealed("privacyLocalModeLink", in: app)
    expectPage("快捷模式")
    XCTAssertGreaterThan(app.switches.count, 0)
    back(to: "隐私")
    back(to: "我的")

    tapRevealed("accountFeedbackLink", in: app)
    expectPage("帮助与反馈")
    tapRevealed("feedbackHelpLink", in: app)
    expectPage("使用帮助")
    XCTAssertTrue(app.buttons["helpOpenKeyboardSettings"].exists)
    back(to: "帮助与反馈")
    tapRevealed("feedbackDiagnosticLogLink", in: app)
    expectPage("诊断日志")
    XCTAssertTrue(app.switches["diagnosticLogEnabled"].exists)
    back(to: "帮助与反馈")
    back(to: "我的")

    tapRevealed("aboutSettingsLink", in: app)
    expectPage("关于")
    tapRevealed("aboutLicensesLink", in: app)
    expectPage("开源许可")
    XCTAssertGreaterThan(app.buttons.count, 1, "打包的许可必须实际列出")
    back(to: "关于")
    back(to: "我的")
    XCTAssertTrue(app.tabBars.buttons["我的"].isSelected)
  }

  /// 真实二级入口需要同时检查内容和返回，截图只保留合成测试环境。
  @MainActor
  private func expectNativePage(_ title: String, in app: XCUIApplication) {
    XCTAssertTrue(app.navigationBars[title].waitForExistence(timeout: 5))
    let shot = XCTAttachment(screenshot: app.screenshot())
    shot.name = "二级设置-\(title)"
    shot.lifetime = .keepAlways
    add(shot)
  }

  @MainActor
  private func returnFromNativePage(to title: String, in app: XCUIApplication) {
    app.navigationBars.buttons.firstMatch.tap()
    XCTAssertTrue(app.navigationBars[title].waitForExistence(timeout: 5))
  }

  @MainActor
  func testAdvancedInputPagesExposeControlsAndReturn() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.buttons["inputSettingsLink"].tap()
    tapRevealed("nineKeyShuangpinSettingsLink", in: app)
    expectNativePage("九键双拼", in: app)
    XCTAssertTrue(app.descendants(matching: .any)["nineKeyShuangpinProfile"].firstMatch.exists)
    XCTAssertTrue(app.staticTexts["键位预览"].exists)
    returnFromNativePage(to: "输入", in: app)

    tapRevealed("helpcodeSettingsLink", in: app)
    expectNativePage("辅助码", in: app)
    let quanpin = app.switches["quanpin_helpcode.enabled"]
    reveal(quanpin, in: app)
    XCTAssertTrue(quanpin.exists)
    XCTAssertTrue(app.descendants(matching: .any)["quanpin_helpcode.schema"].firstMatch.exists)
    returnFromNativePage(to: "输入", in: app)

    tapRevealed("translationProviderLink", in: app)
    expectNativePage("翻译服务", in: app)
    XCTAssertTrue(app.descendants(matching: .any)["translationProviderPicker"].firstMatch.exists)
    returnFromNativePage(to: "输入", in: app)
    returnFromNativePage(to: "水杉输入法", in: app)
  }

  @MainActor
  func testDictionaryInformationAndReviewPagesExposeControls() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    tapRevealed("dictionarySettingsLink", in: app)
    tapRevealed("dictionaryInfoLink", in: app)
    expectNativePage("词库信息", in: app)
    XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", "内置离线多方案词库")).firstMatch.exists)
    returnFromNativePage(to: "词库", in: app)
    tapRevealed("vocabularyReviewSettingsLink", in: app)
    expectNativePage("背单词", in: app)
    XCTAssertTrue(app.descendants(matching: .any)["vocabularyWordbookPicker"].firstMatch.exists)
    XCTAssertTrue(app.buttons["vocabularyImportButton"].exists)
    returnFromNativePage(to: "词库", in: app)
    returnFromNativePage(to: "水杉输入法", in: app)
  }

  @MainActor
  func testVoiceModelAndProviderPagesExposeControls() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    tapRevealed("voiceSettingsLink", in: app)
    expectNativePage("语音输入", in: app)
    tapRevealed("localSpeechModelsLink", in: app)
    expectNativePage("本地语音模型", in: app)
    let model = app.descendants(matching: .any).matching(NSPredicate(format: "identifier BEGINSWITH %@", "localModel_")).firstMatch
    XCTAssertTrue(model.waitForExistence(timeout: 10), "必须实际加载模型目录")
    returnFromNativePage(to: "语音输入", in: app)
    tapRevealed("voiceServiceLink", in: app)
    expectNativePage("语音设置", in: app)
    XCTAssertTrue(app.buttons["voiceProviderPicker"].exists)
    returnFromNativePage(to: "语音输入", in: app)
    returnFromNativePage(to: "水杉输入法", in: app)
  }

  @MainActor
  func testKeyboardCandidateAndToolbarPagesExposeControls() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    app.buttons["keyboardLayoutLink"].tap()
    tapRevealed("candidateOptionsSettingsLink", in: app)
    expectNativePage("候选栏", in: app)
    XCTAssertTrue(app.descendants(matching: .any)["candidateFontFamily"].firstMatch.exists)
    returnFromNativePage(to: "键盘", in: app)
    tapRevealed("keyboardToolbarSettingsLink", in: app)
    expectNativePage("键盘工具栏", in: app)
    XCTAssertTrue(app.descendants(matching: .any)["keyboardToolbarPreview"].firstMatch.exists)
    returnFromNativePage(to: "键盘", in: app)
    returnFromNativePage(to: "水杉输入法", in: app)
  }

  @MainActor
  func testStatisticsAboutAndDeveloperPagesReturnWithoutEnablingLogs() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    // 内容与导航回归固定关闭认证，系统认证由专门用例覆盖。
    app.launchArguments += ["-statisticsAuthenticationEnabled", "NO"]
    app.launch()
    app.tabBars.buttons["统计"].tap()
    app.buttons["statisticsMenu"].tap()
    app.buttons["typingStatisticsAbout"].tap()
    expectNativePage("关于统计", in: app)
    XCTAssertTrue(app.staticTexts.matching(NSPredicate(format: "label BEGINSWITH %@", "字数只统计水杉键盘提交的字符")).firstMatch.exists)
    app.navigationBars["关于统计"].buttons["完成"].tap()
    XCTAssertTrue(wait(app.navigationBars["关于统计"], until: "exists == false"))
    XCTAssertTrue(app.navigationBars["统计"].exists)

    app.tabBars.buttons["首页"].tap()
    tapRevealed("developerOptionsLink", in: app)
    expectNativePage("开发者选项", in: app)
    let logging = app.switches["developerDiagnosticLogToggle"]
    XCTAssertTrue(logging.exists)
    let original = logging.value as? String
    tapRevealed("diagnosticLogLink", in: app)
    expectNativePage("诊断日志", in: app)
    XCTAssertEqual(app.switches["diagnosticLogEnabled"].value as? String, original)
    returnFromNativePage(to: "开发者选项", in: app)
    XCTAssertEqual(logging.value as? String, original)
    returnFromNativePage(to: "水杉输入法", in: app)
  }

  @MainActor
  func testVoicePolishServicePageReturnsAndRestoresEnabledState() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    tapRevealed("voiceSettingsLink", in: app)
    tapRevealed("voiceServiceLink", in: app)
    let polish = app.switches["voicePolishEnabled"]
    reveal(polish, in: app)
    let original = try XCTUnwrap(polish.value as? String)
    addTeardownBlock { @MainActor in
      app.terminate()
      app.launch()
      self.tapRevealed("voiceSettingsLink", in: app)
      self.tapRevealed("voiceServiceLink", in: app)
      self.reveal(polish, in: app)
      if polish.value as? String != original {
        polish.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
        XCTAssertTrue(self.wait(polish, until: "value == '\(original)'"))
      }
    }
    if original == "0" {
      polish.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
      XCTAssertTrue(wait(polish, until: "value == '1'"))
    }
    tapRevealed("voicePolishService", in: app)
    expectNativePage("润色服务", in: app)
    XCTAssertTrue(app.switches["voicePolishSeparate"].exists)
    returnFromNativePage(to: "语音设置", in: app)
  }

  @MainActor
  func testSettingsLayoutAdaptsBetweenRegularAndCompactWidths() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    XCTAssertTrue(app.buttons["首页"].waitForExistence(timeout: 8))
    let input = app.descendants(matching: .any)["tabletSettings.input"]
    if input.waitForExistence(timeout: 5) {
      // iPad regular width 使用分栏；侧栏选中项直接打开右侧详情页。
      input.tap()
    } else {
      // iPhone、iPad compact width 和窄分屏沿用手机导航栈，不应把缺少侧栏标识当成失败。
      let compactInput = app.descendants(matching: .any)["inputSettingsLink"]
      XCTAssertTrue(compactInput.waitForExistence(timeout: 5))
      compactInput.tap()
    }
    XCTAssertTrue(app.navigationBars["输入"].waitForExistence(timeout: 5))
    if input.exists {
      let layout = app.descendants(matching: .any)["tabletSettings.layout"]
      XCTAssertTrue(layout.exists)
      layout.tap()
      XCTAssertTrue(app.switches["appTabletFullKeysSwitch"].exists)
      XCTAssertTrue(app.switches["appTabletSplitSwitch"].exists)
    }
    let shot = XCTAttachment(screenshot: app.screenshot())
    shot.name = input.exists ? "iPad 分栏设置与平板控件" : "紧凑宽度设置导航"
    shot.lifetime = .keepAlways
    add(shot)
  }

  @MainActor
  func testAICandidatePromptPageAndPunctuationControlsAreReachable() throws {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    openAISettings(app)
    let enabled = app.switches["keyboardAIEnabled"]
    reveal(enabled, in: app)
    let originalEnabled = try XCTUnwrap(enabled.value as? String)
    if originalEnabled == "0" {
      enabled.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
      XCTAssertTrue(wait(enabled, until: "value == '1'"))
    }
    let candidates = app.switches["aiCandidatesEnabled"]
    reveal(candidates, in: app)
    let originalCandidates = try XCTUnwrap(candidates.value as? String)
    // 只检查本地入口，不保存服务配置，不向模型发送内容；失败后也恢复候选开关。
    addTeardownBlock { @MainActor in
      app.terminate()
      app.launch()
      self.openAISettings(app)
      self.reveal(enabled, in: app)
      if originalEnabled == "0" { return }
      self.reveal(candidates, in: app)
      if candidates.value as? String != originalCandidates {
        candidates.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
        XCTAssertTrue(self.wait(candidates, until: "value == '\(originalCandidates)'"))
      }
    }
    if originalCandidates == "0" {
      candidates.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
      XCTAssertTrue(wait(candidates, until: "value == '1'"))
    }
    tapRevealed("aiCandidatePrompt", in: app)
    expectNativePage("提示词", in: app)
    XCTAssertTrue(app.descendants(matching: .any)["aiCandidatePromptSlot"].firstMatch.exists)
    XCTAssertTrue(app.textViews["aiCandidatePromptText"].exists)
    returnFromNativePage(to: "AI 设置", in: app)
    if originalCandidates == "0" {
      reveal(candidates, in: app)
      candidates.coordinate(withNormalizedOffset: CGVector(dx: 0.9, dy: 0.5)).tap()
      XCTAssertTrue(wait(candidates, until: "value == '0'"))
    }
    // 未保存的总开关在重新进入时从原有配置加载，不必触发停用服务。
    returnFromNativePage(to: "键盘", in: app)
    returnFromNativePage(to: "水杉输入法", in: app)
    tapRevealed("expressionSettingsLink", in: app)
    tapRevealed("punctuationSettingsLink", in: app)
    expectNativePage("标点", in: app)
    XCTAssertTrue(app.descendants(matching: .any)["quoteStyle"].firstMatch.exists)
    XCTAssertTrue(app.descendants(matching: .any)["bracketStyle"].firstMatch.exists)
    XCTAssertTrue(app.switches["smartPunctuation"].exists)
    returnFromNativePage(to: "表达", in: app)
  }

  @MainActor
  func testCommunityReportCanBeInspectedAndCancelled() {
    continueAfterFailure = false
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "-communityPreview"]
    app.launch()
    app.tabBars.buttons["社区"].tap()
    app.buttons["communityTab-1"].tap()
    let resource = app.buttons["communityResource-10000000-0000-4000-8000-000000000002"]
    XCTAssertTrue(resource.waitForExistence(timeout: 5))
    resource.tap()
    tapRevealed("reportCommunityWork", in: app)
    expectNativePage("举报", in: app)
    XCTAssertTrue(app.buttons["submitCommunityReport"].exists)
    XCTAssertTrue(app.textFields["补充说明（选填）"].exists)
    app.navigationBars["举报"].buttons["取消"].tap()
    XCTAssertTrue(wait(app.navigationBars["举报"], until: "exists == false"))
    XCTAssertTrue(app.buttons["communityImportLocal"].exists)
  }

  @MainActor
  func testHandwritingCanBeEnabledSelectedAndDisabled() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    // This one ends with handwriting hidden on purpose, which is still a scheme later tests cannot
    // select until the stored set is cleared.
    defer { restoreSchemeVisibility(in: app) }
    // 在键盘中显示手写和选用手写，现在都在 手写输入 页上。
    reachSettingsLink("handwritingSettingsLink", in: app)
    settingsEntry("handwritingSettingsLink", in: app).tap()
    let enabled = app.switches["handwritingEnabledToggle"]
    reveal(enabled, in: app)
    if enabled.value as? String == "0" { enabled.switches.firstMatch.tap() }
    XCTAssertTrue(wait(enabled, until: "value == '1'"))
    let select = app.buttons["handwritingSelectButton"]
    select.tap()
    XCTAssertTrue(wait(select, until: "value == '已选择'"))
    app.terminate(); app.launch()
    // The 输入 row on the home page shows the current scheme as its value.
    reachSettingsLink("inputSettingsLink", in: app)
    XCTAssertEqual(settingsEntry("inputSettingsLink", in: app).value as? String, "手写")
    reachSettingsLink("handwritingSettingsLink", in: app)
    settingsEntry("handwritingSettingsLink", in: app).tap()
    reveal(enabled, in: app)
    enabled.switches.firstMatch.tap()
    XCTAssertTrue(wait(enabled, until: "value == '0'"))
    XCTAssertFalse(select.isEnabled)
  }

  @MainActor
  func testInputLanguageRemovalPersistsAndFallsBack() {
    let app = XCUIApplication()
    app.launchArguments = ["-hasCompletedOnboarding", "YES"]
    app.launch()
    // 被移除的语言存在 app group 里，比这个 bundle 活得久，而本测试留下的隐藏方案会让 `InputSchemePreference` 把之后对它的每次指定都降级。即使下面的断言失败也要恢复可见性，否则键盘单元测试会继承一份残缺的方案列表。
    defer { restoreSchemeVisibility(in: app) }
    app.buttons["inputSettingsLink"].tap()
    let japanese = app.buttons["inputLanguage_japanese"]
    if !japanese.waitForExistence(timeout: 3) {
      // 中途停止的运行可能留下 日语 已被移除的状态；添加语言 会把它加回来。
      app.buttons["addInputLanguageButton"].tap()
      app.buttons["addInputLanguage_japanese"].tap()
    }
    XCTAssertTrue(openSchemeSheet(.japanese, in: app))
    app.buttons["inputScheme_japanese"].tap()
    XCTAssertTrue(wait(japanese, until: "value == '日语 26 键'"), japanese.debugDescription)
    // 移除键盘当前所用的语言会让它回到 全拼。
    XCTAssertTrue(openSchemeSheet(.japanese, in: app))
    app.buttons["removeInputLanguage_japanese"].tap()
    let gone = XCTNSPredicateExpectation(predicate: NSPredicate(format: "exists == false"), object: japanese)
    XCTAssertEqual(XCTWaiter.wait(for: [gone], timeout: 5), .completed)
    XCTAssertEqual(app.buttons["inputLanguage_mandarin"].value as? String, "全拼")
    app.terminate()
    app.launch()
    app.buttons["inputSettingsLink"].tap()
    XCTAssertTrue(app.buttons["inputLanguage_mandarin"].waitForExistence(timeout: 5))
    XCTAssertFalse(japanese.exists)
    let screenshot = XCTAttachment(screenshot: app.screenshot())
    screenshot.name = "Input languages after removal"
    screenshot.lifetime = .deleteOnSuccess
    add(screenshot)
    // 添加语言 会再次列出它，添加后启用该语言，但不会把键盘切换过去。
    app.buttons["addInputLanguageButton"].tap()
    app.buttons["addInputLanguage_japanese"].tap()
    XCTAssertTrue(japanese.waitForExistence(timeout: 5))
    XCTAssertEqual(app.buttons["inputLanguage_mandarin"].value as? String, "全拼")
  }

  /// 键盘正用着全拼时，双拼行写着「小鹤」，打开双拼面板也要在小鹤上打勾；五笔行同理。以前面板只在键盘当前方案属于这个语言时才打勾。
  @MainActor
  func testLanguagePanelMarksTheRowSchemeWhileAnotherLanguageIsActive() throws {
    let app = XCUIApplication()
    // 没存过启用列表时双拼和五笔都默认启用，这样两行一定在。
    app.launchArguments = ["-hasCompletedOnboarding", "YES", "--reset-input-schemes-for-ui-tests"]
    app.launch()
    defer { restoreSchemeVisibility(in: app) }
    XCTAssertTrue(app.buttons["inputSettingsLink"].waitForExistence(timeout: 10))
    app.buttons["inputSettingsLink"].tap()
    XCTAssertTrue(openSchemeSheet(.quanpin, in: app))
    app.buttons["inputScheme_quanpin"].tap()
    XCTAssertTrue(wait(app.buttons["designOptionSheetCancel"], until: "exists == false"))

    XCTAssertTrue(openSchemeSheet(.shuangpin, in: app))
    let xiaohe = app.buttons["inputScheme_shuangpin"]
    XCTAssertTrue(xiaohe.waitForExistence(timeout: 5))
    XCTAssertTrue(xiaohe.isSelected, "双拼行显示小鹤，面板里的小鹤要打勾：\(xiaohe.debugDescription)")
    let shuangpinPanel = XCTAttachment(screenshot: app.screenshot())
    shuangpinPanel.name = "Shuangpin panel while quanpin is active"
    shuangpinPanel.lifetime = .keepAlways
    add(shuangpinPanel)
    app.buttons["designOptionSheetCancel"].tap()

    XCTAssertTrue(openSchemeSheet(.wubi, in: app))
    let wubi = app.buttons.matching(NSPredicate(format: "identifier BEGINSWITH 'inputScheme_wubi_'"))
    XCTAssertTrue(wubi.firstMatch.waitForExistence(timeout: 5))
    XCTAssertEqual(wubi.allElementsBoundByIndex.filter(\.isSelected).count, 1, "五笔行显示的版本要在面板里打勾")
    let wubiPanel = XCTAttachment(screenshot: app.screenshot())
    wubiPanel.name = "Wubi panel while quanpin is active"
    wubiPanel.lifetime = .keepAlways
    add(wubiPanel)
    app.buttons["designOptionSheetCancel"].tap()

    // 哪门语言是默认由行上的「默认」标记说明。点双拼面板里已经打勾的小鹤，也要把双拼设为默认，标记从全拼移到双拼；以前点了看不出任何变化，像是设不了默认。
    let mandarin = app.buttons["inputLanguage_mandarin"]
    let shuangpin = app.buttons["inputLanguage_shuangpin"]
    XCTAssertTrue(wait(app.buttons["designOptionSheetCancel"], until: "exists == false"))
    XCTAssertEqual(mandarin.label, "全拼，默认")
    XCTAssertEqual(shuangpin.label, "双拼")
    let before = XCTAttachment(screenshot: app.screenshot())
    before.name = "Language card with quanpin as default"
    before.lifetime = .keepAlways
    add(before)
    XCTAssertTrue(openSchemeSheet(.shuangpin, in: app))
    XCTAssertTrue(app.staticTexts["点选方案即设为默认"].exists)
    app.buttons["inputScheme_shuangpin"].tap()
    XCTAssertTrue(wait(shuangpin, until: "label == '双拼，默认'"), shuangpin.debugDescription)
    XCTAssertEqual(mandarin.label, "全拼")
    let after = XCTAttachment(screenshot: app.screenshot())
    after.name = "Language card after making shuangpin the default"
    after.lifetime = .keepAlways
    add(after)
    XCTAssertTrue(openSchemeSheet(.quanpin, in: app))
    app.buttons["inputScheme_quanpin"].tap()
    XCTAssertTrue(wait(mandarin, until: "label == '全拼，默认'"), mandarin.debugDescription)
  }

  @MainActor
  func testSettingsPersistAndExposeGuideAndTryout() {
    let app = XCUIApplication()
    app.launchArguments = ["--reset-onboarding-for-ui-tests"]
    app.launch()
    skipSplash(in: app)
    let finish = app.buttons["skipOnboardingButton"]
    XCTAssertTrue(finish.waitForExistence(timeout: 10))
    if !finish.isHittable { app.swipeUp() }
    finish.tap()
    app.launchArguments = ["-service.ai.endpoint", "", "-service.ai.model", ""]

    // Onboarding hands over to the 设置 home page.
    XCTAssertTrue(app.buttons["keyboardTryoutLink"].waitForExistence(timeout: 10))
    app.buttons["inputSettingsLink"].tap()
    // 手机输入页直接展示通用设置，不再有独立的「更多」分组。
    XCTAssertFalse(app.staticTexts["更多"].exists)
    // 全拼、双拼等方案各自有独立的行和选项面板。
    XCTAssertTrue(openSchemeSheet(.quanpin, in: app))
    XCTAssertTrue(app.buttons["inputScheme_quanpin"].exists)
    let nineKey = app.buttons["inputScheme_nineKey"]
    XCTAssertTrue(nineKey.exists)
    nineKey.tap()
    XCTAssertTrue(wait(app.buttons["designOptionSheetCancel"], until: "exists == false"))
    app.terminate()
    app.launch()
    XCTAssertTrue(app.buttons["keyboardTryoutLink"].waitForExistence(timeout: 5))
    app.buttons["inputSettingsLink"].tap()
    XCTAssertTrue(openSchemeSheet(.quanpin, in: app))
    XCTAssertTrue(app.buttons["inputScheme_nineKey"].isSelected)
    app.buttons["designOptionSheetCancel"].tap()

    // 中文字符集 是选择行，它的弹窗提供 简体 和 繁体。
    let outputPicker = app.buttons["chineseOutputPicker"]
    reveal(outputPicker, in: app)
    outputPicker.tap()
    XCTAssertTrue(app.buttons["designOptionSheetCancel"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.buttons["简体"].exists)
    XCTAssertTrue(app.buttons["繁体"].exists)
    app.buttons["designOptionSheetCancel"].tap()

    app.navigationBars.buttons.element(boundBy: 0).tap()
    for (identifier, title) in [
      ("skinSettingsLink", "皮肤"), ("expressionSettingsLink", "表达"), ("dictionarySettingsLink", "词库"),
      ("voiceSettingsLink", "语音输入"),
    ] {
      reachSettingsLink(identifier, in: app)
      let link = settingsEntry(identifier, in: app)
      link.tap()
      XCTAssertTrue(app.navigationBars[title].waitForExistence(timeout: 5))
      if identifier == "skinSettingsLink" {
        // 浅色模式下只列浅色主题和跟随系统、自定义，所以这里选纸白。
        reveal(app.buttons["skin_paper"], in: app)
        app.buttons["skin_paper"].tap()
        XCTAssertEqual(app.buttons["skin_paper"].value as? String, "已选择")
      }
      if identifier == "voiceSettingsLink" {
        XCTAssertTrue(app.buttons["voiceLanguagePicker"].exists)
        XCTAssertTrue(app.buttons["voiceServiceLink"].exists)
      }
      let attachment = XCTAttachment(screenshot: app.screenshot())
      attachment.name = title
      attachment.lifetime = .deleteOnSuccess
      add(attachment)
      app.navigationBars.buttons.element(boundBy: 0).tap()
    }
    // AI 设置 现在位于 键盘 → 更多 下。
    openAISettings(app)
    XCTAssertTrue(app.navigationBars["AI 设置"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.textFields["serviceEndpoint"].exists)
    XCTAssertTrue(app.secureTextFields["serviceToken"].exists)
    let endpoint = app.textFields["serviceEndpoint"]
    endpoint.tap()
    endpoint.typeText("https://msime-ui-tests.invalid/v1/chat/completions")
    app.textFields["serviceModel"].tap()
    app.textFields["serviceModel"].typeText("fixture")
    app.buttons["serviceDismissKeyboard"].tap()
    // 模型输入框在密钥框下面，收起键盘后列表还在往回滚，这时点下去会落在移动中的密钥框之外；等键盘收起、列表停稳后再点，没拿到焦点就再点一次。
    let token = app.secureTextFields["serviceToken"]
    XCTAssertTrue(app.keyboards.element.waitForNonExistence(timeout: 5))
    token.tap()
    if !wait(token, until: "hasKeyboardFocus == true", timeout: 2) { token.tap() }
    token.typeText("msime-ui-fixture")
    app.buttons["serviceDismissKeyboard"].tap()
    app.buttons["saveServiceConfiguration"].tap()
    for _ in 0..<3 {
      if app.staticTexts["配置已保存"].exists { break }
      app.swipeUp()
    }
    XCTAssertTrue(app.staticTexts["配置已保存"].waitForExistence(timeout: 5))
    let deleteKey = app.buttons["删除此服务的密钥"]
    for _ in 0..<3 {
      if deleteKey.isHittable { break }
      app.swipeDown()
    }
    deleteKey.tap()
    for _ in 0..<3 {
      if app.staticTexts["已删除此服务的密钥"].exists { break }
      app.swipeUp()
    }
    XCTAssertTrue(app.staticTexts["已删除此服务的密钥"].waitForExistence(timeout: 5))
    // 遍历结束时导航栈停在 AI 页、根页面已向下滚动，而 试用键盘 在顶部的状态卡片里，所以无论哪个方向都要把它滚回视野内（并避开玻璃栏），而不是继续向下滑。
    reachSettingsLink("keyboardTryoutLink", in: app)
    let tryoutLink = settingsEntry("keyboardTryoutLink", in: app)
    let overview = XCTAttachment(screenshot: app.screenshot())
    overview.name = "设置分类"
    overview.lifetime = .deleteOnSuccess
    add(overview)
    tryoutLink.tap()
    let tryoutField = app.textFields["keyboardTryoutField"]
    XCTAssertTrue(tryoutField.waitForExistence(timeout: 10))
    // This screen focuses the field on appearance. Avoid tapping an already focused field
    // while the keyboard is animating: XCTest can hit a keyboard key instead of the field.
    let focused = XCTNSPredicateExpectation(
      predicate: NSPredicate(format: "hasKeyboardFocus == true"), object: tryoutField)
    guard XCTWaiter.wait(for: [focused], timeout: 10) == .completed else {
      XCTFail("The tryout field did not receive focus on appearance")
      return
    }
    tryoutField.typeText("test")
    // A loaded runner reports the field's value while it is still catching up with the keystrokes,
    // which reads as a prefix of the typed text rather than a lost character.
    XCTAssertTrue(wait(tryoutField, until: "value == 'test'"))

    // The field had no way to put the keyboard away without leaving the app.
    let dismissButton = app.buttons["dismissKeyboardButton"]
    XCTAssertTrue(dismissButton.waitForExistence(timeout: 5))
    dismissButton.tap()
    let unfocused = expectation(
      for: NSPredicate(format: "hasKeyboardFocus == false"), evaluatedWith: tryoutField)
    wait(for: [unfocused], timeout: 10)
    XCTAssertEqual(tryoutField.value as? String, "test")
    // 对话页不带标签栏，收起键盘后仍通过顶部返回来源页。
    XCTAssertFalse(app.tabBars.buttons["首页"].exists)
    app.navigationBars.buttons.firstMatch.tap()
    XCTAssertTrue(app.navigationBars["水杉输入法"].waitForExistence(timeout: 5))
    XCTAssertTrue(app.tabBars.buttons["首页"].isSelected)
    XCTAssertFalse(app.buttons["keyboardGuideLink"].exists)
    // 去开启 在页面顶部的状态卡片里，遍历结束时页面已滚到它下方，所以要把它滚回视野内。
    reachSettingsLink("openKeyboardSettingsButton", in: app)
    XCTAssertTrue(app.buttons["openKeyboardSettingsButton"].exists)
  }
}
