import ObjectiveC
import UIKit
import XCTest

/// 「空格确认」（Space Confirm）开关的持久化、策略和键盘端行为回归测试：
/// - 默认开启（保持现有空格直接上屏行为）；
/// - 关闭后，组字中轻点空格依次高亮候选词（末尾回卷），不写入文档、保持组字，按回车或点选候选词正常上屏；
/// - 覆盖 26 键全拼、26 键小鹤双拼、无候选普通空格、编辑继续输入、英文模式与日文转换模式交互。
@MainActor
final class SpaceConfirmTests: XCTestCase {
  private var storedScheme = InputSchemePreference.scheme
  private var storedEnabledSchemes = InputSchemePreference.enabledSchemes
  private var storedGloss = CandidateGlossPreference.enabled
  private var storedSpaceConfirm: Any?

  override func setUp() {
    super.setUp()
    storedScheme = InputSchemePreference.scheme
    storedEnabledSchemes = InputSchemePreference.enabledSchemes
    storedGloss = CandidateGlossPreference.enabled
    storedSpaceConfirm = SpaceConfirmPreference.defaults.object(forKey: SpaceConfirmPreference.enabledKey)
    enableAllInputSchemes()
    setCandidateGloss(false)
    SpaceConfirmPreference.defaults.removeObject(forKey: SpaceConfirmPreference.enabledKey)
  }

  override func tearDown() {
    if let storedSpaceConfirm {
      SpaceConfirmPreference.defaults.set(storedSpaceConfirm, forKey: SpaceConfirmPreference.enabledKey)
    } else {
      SpaceConfirmPreference.defaults.removeObject(forKey: SpaceConfirmPreference.enabledKey)
    }
    CandidateGlossPreference.enabled = storedGloss
    InputSchemePreference.enabledSchemes = storedEnabledSchemes
    InputSchemePreference.scheme = storedScheme
    super.tearDown()
  }

  func testPreferenceDefaultsOnAndPersistsAcrossReads() throws {
    let suiteName = "msime.spaceConfirmTests.\(UUID().uuidString)"
    let defaults = try XCTUnwrap(UserDefaults(suiteName: suiteName))
    defer { defaults.removePersistentDomain(forName: suiteName) }

    XCTAssertTrue(SpaceConfirmPreference.isEnabled(defaults: defaults), "未写入时默认开启")
    SpaceConfirmPreference.setEnabled(false, defaults: defaults)
    XCTAssertFalse(SpaceConfirmPreference.isEnabled(defaults: defaults))
    SpaceConfirmPreference.setEnabled(true, defaults: defaults)
    XCTAssertTrue(SpaceConfirmPreference.isEnabled(defaults: defaults))
    defaults.removeObject(forKey: SpaceConfirmPreference.enabledKey)
    XCTAssertTrue(SpaceConfirmPreference.isEnabled(defaults: defaults), "清除键值后回到默认开启")
  }

  func testPolicyHighlightsAndCyclesCandidatesWhenSpaceConfirmOff() {
    XCTAssertEqual(
      SpaceConfirmPolicy.action(
        spaceConfirmEnabled: true,
        hasActiveCandidates: true,
        candidateCount: 3,
        highlightedFlags: [true, false, false]),
      .commitOrSpace,
      "开关开启时走既有上屏路径")

    XCTAssertEqual(
      SpaceConfirmPolicy.action(
        spaceConfirmEnabled: false,
        hasActiveCandidates: false,
        candidateCount: 3,
        highlightedFlags: [true, false, false]),
      .commitOrSpace,
      "没有活跃候选时仍走普通空格")

    XCTAssertEqual(
      SpaceConfirmPolicy.action(
        spaceConfirmEnabled: false,
        hasActiveCandidates: true,
        candidateCount: 3,
        highlightedFlags: [false, false, false]),
      .highlightCandidate(0),
      "无引擎聚焦时高亮默认首选")

    XCTAssertEqual(
      SpaceConfirmPolicy.action(
        spaceConfirmEnabled: false,
        hasActiveCandidates: true,
        candidateCount: 3,
        highlightedFlags: [false, true, false]),
      .highlightCandidate(1),
      "沿用已有引擎高亮候选")

    XCTAssertEqual(
      SpaceConfirmPolicy.action(
        spaceConfirmEnabled: false,
        hasActiveCandidates: true,
        candidateCount: 3,
        highlightedFlags: [true, false, false],
        focusedIndex: 0),
      .highlightCandidate(1),
      "已有空格聚焦时，再次按空格应切到下一个候选")

    XCTAssertEqual(
      SpaceConfirmPolicy.action(
        spaceConfirmEnabled: false,
        hasActiveCandidates: true,
        candidateCount: 3,
        highlightedFlags: [true, false, false],
        focusedIndex: 2),
      .highlightCandidate(0),
      "聚焦到末尾候选时，再次按空格应回卷到首个候选")

    XCTAssertEqual(
      SpaceConfirmPolicy.action(
        spaceConfirmEnabled: false,
        hasActiveCandidates: true,
        candidateCount: 3,
        highlightedFlags: [false, false, true],
        focusedIndex: 9),
      .highlightCandidate(2),
      "旧聚焦下标越界时回退到有效高亮")
  }

  func testAutoCommitCandidateIndexPolicy() {
    XCTAssertNil(
      SpaceConfirmPolicy.autoCommitCandidateIndex(
        spaceConfirmEnabled: true,
        focusedIndex: 0,
        candidateCount: 3),
      "开关开启时不走空格高亮自动提交")

    XCTAssertNil(
      SpaceConfirmPolicy.autoCommitCandidateIndex(
        spaceConfirmEnabled: false,
        focusedIndex: nil,
        candidateCount: 3),
      "尚未用空格高亮候选时不自动提交")

    XCTAssertNil(
      SpaceConfirmPolicy.autoCommitCandidateIndex(
        spaceConfirmEnabled: false,
        focusedIndex: 3,
        candidateCount: 3),
      "越界高亮下标不自动提交")

    XCTAssertEqual(
      SpaceConfirmPolicy.autoCommitCandidateIndex(
        spaceConfirmEnabled: false,
        focusedIndex: 1,
        candidateCount: 3),
      1,
      "关闭开关且已有有效空格高亮时，返回该候选下标供继续输入前自动提交")
  }

  func testQuanpinTypingNewPinyinAutoCommitsSpaceSelectedCandidate() throws {
    let document = SpyDocument()
    try attach(document)
    SpaceConfirmPreference.isEnabled = false

    let controller = makeController()
    try tapLetters("nihao", in: controller)
    XCTAssertTrue(controller.hasComposition)
    let secondWord = try candidateTitle(at: 2, in: controller)
    XCTAssertFalse(secondWord.isEmpty)

    // 连续按两次空格高亮第 2 个候选词，此时尚未上屏。
    try tapSpace(in: controller)
    try tapSpace(in: controller)
    XCTAssertEqual(document.insertions, [])
    let secondChip = try candidateButton(at: 2, in: controller)
    XCTAssertTrue(secondChip.accessibilityTraits.contains(.selected))

    // 直接打新的拼音：第 2 个候选词自动上屏，新拼音开启全新一段组字。
    try tapLetters("ma", in: controller)
    XCTAssertEqual(document.insertions, [secondWord], "空格选中候选后直接打新拼音应自动上屏该候选词")
    XCTAssertTrue(controller.hasComposition, "新拼音应开始新的组字")
    let newFirstChip = try candidateButton(at: 1, in: controller)
    XCTAssertFalse(newFirstChip.accessibilityTraits.contains(.selected), "新组字开始后空格高亮应清零")

    // 再按空格高亮新组字的首选并用回车提交，确认新组字不是拼在旧拼音后面。
    let nextWord = try candidateTitle(at: 1, in: controller)
    XCTAssertFalse(nextWord.isEmpty)
    XCTAssertFalse(nextWord.hasPrefix(secondWord), "新候选应属于新拼音而非拼接旧拼音")
    try tapSpace(in: controller)
    let returnButton = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "returnKey" && !$0.isHidden } as? UIButton)
    returnButton.sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(document.insertions, [secondWord, nextWord])
    XCTAssertFalse(controller.hasComposition)
  }

  func testSpaceSelectedCandidateAutoCommitsBeforePunctuation() throws {
    let document = SpyDocument()
    try attach(document)
    SpaceConfirmPreference.isEnabled = false

    let controller = makeController()
    try tapLetters("nihao", in: controller)
    let secondWord = try candidateTitle(at: 2, in: controller)
    XCTAssertFalse(secondWord.isEmpty)

    try tapSpace(in: controller)
    try tapSpace(in: controller)
    XCTAssertEqual(document.insertions, [])

    let periodButton = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "bottomPeriodKey" && !$0.isHidden } as? UIButton)
    periodButton.sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(document.editor.text, secondWord + "。", "按标点前应先提交空格高亮选中的候选词再输出标点")
    XCTAssertFalse(controller.hasComposition)
  }

  func testPredictionAutoCommitsSpaceSelectedCandidateOnNewPinyin() throws {
    let keys = ["next_word_prediction", "default_ime_mode"]
    let prior = MetasequoiaInputSessionBridge.loadSharedPreferences()
    defer {
      XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences { preferences in
        for key in keys { preferences[key] = prior?[key] }
      })
    }
    XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences {
      $0["next_word_prediction"] = true
      $0["default_ime_mode"] = "chinese"
    })

    let document = SpyDocument()
    try attach(document)
    SpaceConfirmPreference.isEnabled = false

    let controller = makeController()

    try tapLetters("ni", in: controller)
    let firstChip = try candidateButton(at: 1, in: controller)
    let committed = try candidateTitle(at: 1, in: controller)
    firstChip.sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(document.editor.text, committed)
    XCTAssertTrue(controller.enginePrediction, "上屏后应进入联想词状态")

    let predictedWord = try candidateTitle(at: 1, in: controller)
    XCTAssertFalse(predictedWord.isEmpty)
    try tapSpace(in: controller)
    XCTAssertEqual(document.editor.text, committed, "关闭空格确认时按空格仅高亮联想词，不立即上屏")

    try tapLetters("hao", in: controller)
    XCTAssertEqual(document.insertions, [committed, predictedWord], "高亮联想词后打新拼音应自动上屏该联想词")
    XCTAssertTrue(controller.hasComposition)
  }

  func testQuanpinSpaceConfirmOnCommitsAndOffHighlightsWithoutInserting() throws {
    let document = SpyDocument()
    try attach(document)

    // 默认开启：26 键全拼按空格直接上屏首选。
    XCTAssertTrue(SpaceConfirmPreference.isEnabled)
    let onController = makeController()
    try tapLetters("nihao", in: onController)
    XCTAssertTrue(onController.hasComposition)
    let expectedWord = try candidateTitle(at: 1, in: onController)
    XCTAssertFalse(expectedWord.isEmpty)
    try tapSpace(in: onController)
    XCTAssertEqual(document.insertions, [expectedWord], "开启时空格直接上屏候选词")
    XCTAssertFalse(onController.hasComposition)

    // 切到关闭并在 viewWillAppear 中生效。
    document.reset()
    SpaceConfirmPreference.isEnabled = false
    onController.viewWillAppear(false)
    let space = try spaceButton(in: onController)
    XCTAssertTrue(space.accessibilityHint?.contains("高亮候选词") ?? false)

    try tapLetters("nihao", in: onController)
    XCTAssertTrue(onController.hasComposition)
    let firstChip = try candidateButton(at: 1, in: onController)
    let secondChip = try candidateButton(at: 2, in: onController)
    let firstWord = try candidateTitle(at: 1, in: onController)
    let initialBackground = firstChip.configuration?.background.backgroundColor
    XCTAssertFalse(firstChip.accessibilityTraits.contains(.selected), "按空格前尚未进入空格选中态")

    try tapSpace(in: onController)
    XCTAssertEqual(document.insertions, [], "关闭时按空格不能上屏或插入空格")
    XCTAssertTrue(onController.hasComposition, "关闭时按空格必须保持组字")
    XCTAssertTrue(firstChip.accessibilityTraits.contains(.selected), "目标候选词应可见高亮并标为选中")
    XCTAssertNotEqual(firstChip.configuration?.background.backgroundColor, initialBackground,
                      "目标候选词背景应变为高亮色")
    XCTAssertFalse(secondChip.accessibilityTraits.contains(.selected))

    // 再次按空格：不上屏，而是顺移高亮到第二个候选词。
    try tapSpace(in: onController)
    XCTAssertEqual(document.insertions, [], "连续按空格仍不能上屏")
    XCTAssertTrue(onController.hasComposition)
    XCTAssertFalse(firstChip.accessibilityTraits.contains(.selected), "再次按空格后高亮应移出第一个候选")
    XCTAssertTrue(secondChip.accessibilityTraits.contains(.selected), "再次按空格后应高亮第二个候选")

    // 显式点选候选词仍正常上屏并结束组字。
    firstChip.sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(document.insertions, [firstWord], "点选候选词仍应正常上屏")
    XCTAssertFalse(onController.hasComposition)

    // 无组字时轻点空格仍插入普通空格。
    try tapSpace(in: onController)
    XCTAssertEqual(document.insertions, [firstWord, " "], "无候选时空格照常输入普通空格")

    // 空格高亮第 2 个候选后，按回车应直接提交当前高亮候选。
    document.reset()
    try tapLetters("nihao", in: onController)
    let secondWord = try candidateTitle(at: 2, in: onController)
    XCTAssertFalse(secondWord.isEmpty)
    try tapSpace(in: onController)
    try tapSpace(in: onController)
    let returnButton = try XCTUnwrap(
      descendants(onController.view).first { $0.accessibilityIdentifier == "returnKey" && !$0.isHidden } as? UIButton)
    returnButton.sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(document.insertions, [secondWord], "回车应上屏空格高亮选中的候选词")
    XCTAssertFalse(onController.hasComposition)
  }

  func testXiaoheShuangpinRespectsSpaceConfirmSwitch() throws {
    let document = SpyDocument()
    try attach(document)
    SpaceConfirmPreference.isEnabled = false

    let controller = makeController(scheme: .shuangpin)
    // 小鹤双拼：ni + hc (hao) -> 你好
    try tapLetters("nihc", in: controller)
    XCTAssertTrue(controller.hasComposition)
    let firstChip = try candidateButton(at: 1, in: controller)
    let candidate = try candidateTitle(at: 1, in: controller)
    XCTAssertFalse(candidate.isEmpty)

    try tapSpace(in: controller)
    XCTAssertEqual(document.insertions, [], "小鹤双拼关闭空格确认时按空格不上屏")
    XCTAssertTrue(controller.hasComposition)
    XCTAssertTrue(firstChip.accessibilityTraits.contains(.selected))

    // 退格继续编辑正常更新组字并清除旧的空格高亮，不自动上屏。
    try tapBackspace(in: controller)
    XCTAssertTrue(controller.hasComposition)
    XCTAssertEqual(document.insertions, [])
    XCTAssertFalse(firstChip.accessibilityTraits.contains(.selected), "组字编辑后旧空格高亮应复位")

    // 点选候选词仍能正常上屏。
    let updatedWord = try candidateTitle(at: 1, in: controller)
    firstChip.sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(document.insertions, [updatedWord])
    XCTAssertFalse(controller.hasComposition)

    // 小鹤双拼空格选中第 2 个候选后，直接打新双拼码应先自动上屏第 2 个候选再组新字。
    document.reset()
    try tapLetters("nihc", in: controller)
    let secondShuangpinWord = try candidateTitle(at: 2, in: controller)
    XCTAssertFalse(secondShuangpinWord.isEmpty)
    try tapSpace(in: controller)
    try tapSpace(in: controller)
    XCTAssertEqual(document.insertions, [])
    try tapLetters("ui", in: controller)
    XCTAssertEqual(document.insertions, [secondShuangpinWord], "小鹤双拼高亮候选后打新拼音应自动上屏")
    XCTAssertTrue(controller.hasComposition)
    try tapBackspace(in: controller)
    try tapBackspace(in: controller)

    // 重新开启开关后，小鹤双拼恢复空格直接上屏。
    document.reset()
    SpaceConfirmPreference.isEnabled = true
    controller.viewWillAppear(false)
    try tapLetters("nihc", in: controller)
    let commitWord = try candidateTitle(at: 1, in: controller)
    try tapSpace(in: controller)
    XCTAssertEqual(document.insertions, [commitWord])
    XCTAssertFalse(controller.hasComposition)
  }

  func testEnglishModeAndOrdinarySpaceKeepNormalBehaviorWhenOff() throws {
    let document = SpyDocument()
    try attach(document)
    SpaceConfirmPreference.isEnabled = false

    let controller = makeController()
    // 中文空闲状态：空格直接插入空格。
    try tapSpace(in: controller)
    XCTAssertEqual(document.insertions, [" "])

    // 切到英文模式：输入字母和空格保持正常。
    document.reset()
    let languageButton = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "bottomLanguageKey" && !$0.isHidden } as? UIButton)
    languageButton.sendActions(for: .primaryActionTriggered)
    XCTAssertFalse(controller.isChineseMode)
    try tapLetters("hi", in: controller)
    try tapSpace(in: controller)
    XCTAssertEqual(document.insertions.joined(), "hi ")
  }

  func testNineKeyLayoutRespectsSpaceConfirmSwitch() throws {
    let document = SpyDocument()
    try attach(document)
    SpaceConfirmPreference.isEnabled = false

    let controller = makeController(scheme: .nineKey)
    // 九键输入 6 4（ni -> 你）
    for key in ["6", "4"] {
      let button = try XCTUnwrap(
        descendants(controller.view).first { $0.accessibilityIdentifier == "nineKey\(key)" && !$0.isHidden } as? UIButton,
        "找不到九键 \(key)")
      button.sendActions(for: .primaryActionTriggered)
    }
    RunLoop.main.run(until: Date().addingTimeInterval(0.05))
    XCTAssertTrue(controller.hasComposition)
    let firstChip = try candidateButton(at: 1, in: controller)
    let expectedWord = try candidateTitle(at: 1, in: controller)
    XCTAssertFalse(expectedWord.isEmpty)

    try tapSpace(in: controller)
    XCTAssertEqual(document.insertions, [], "九键关闭空格确认时按空格不上屏")
    XCTAssertTrue(controller.hasComposition)
    XCTAssertTrue(firstChip.accessibilityTraits.contains(.selected))

    firstChip.sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(document.insertions, [expectedWord], "九键点选候选词仍正常上屏")
    XCTAssertFalse(controller.hasComposition)

    // 九键空格高亮第 2 个候选后，继续按九键数字应先自动上屏第 2 个候选再开始新组字。
    document.reset()
    for key in ["6", "4"] {
      let button = try XCTUnwrap(
        descendants(controller.view).first { $0.accessibilityIdentifier == "nineKey\(key)" && !$0.isHidden } as? UIButton)
      button.sendActions(for: .primaryActionTriggered)
    }
    RunLoop.main.run(until: Date().addingTimeInterval(0.05))
    XCTAssertTrue(controller.hasComposition)
    let secondNineKeyWord = try candidateTitle(at: 2, in: controller)
    XCTAssertFalse(secondNineKeyWord.isEmpty)
    try tapSpace(in: controller)
    try tapSpace(in: controller)
    XCTAssertEqual(document.insertions, [])
    for key in ["4", "2", "6"] {
      let button = try XCTUnwrap(
        descendants(controller.view).first { $0.accessibilityIdentifier == "nineKey\(key)" && !$0.isHidden } as? UIButton)
      button.sendActions(for: .primaryActionTriggered)
    }
    RunLoop.main.run(until: Date().addingTimeInterval(0.05))
    XCTAssertEqual(document.insertions, [secondNineKeyWord], "九键高亮候选后继续输入新编码应自动上屏")
    XCTAssertTrue(controller.hasComposition)
  }

  func testJapaneseConversionStillCyclesAndCommitsWithReturnWhenSpaceConfirmOff() throws {
    let document = SpyDocument()
    try attach(document)
    SpaceConfirmPreference.isEnabled = false

    let controller = makeController(scheme: .japaneseNineKey)
    let panel = try XCTUnwrap(descendants(controller.view).compactMap { $0 as? JapaneseNineKeyView }.first)
    let japaneseSpace = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "japaneseSpace" } as? UIButton)
    let japaneseReturn = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "japaneseReturn" } as? UIButton)

    panel.select(0, direction: 0)
    XCTAssertTrue(controller.hasComposition)
    japaneseSpace.sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(document.insertions, [], "日文変換按空格不直接上屏")
    XCTAssertTrue(controller.hasComposition)
    japaneseReturn.sendActions(for: .primaryActionTriggered)
    XCTAssertFalse(document.insertions.isEmpty, "日文確定键照常上屏")
    XCTAssertFalse(controller.hasComposition)
  }

  func testDoubleSpaceOptInDismissesPredictionAndReplacesOnlyTheTypedSpace() throws {
    let keys = ["touch_space_double_tap_period", "next_word_prediction", "default_ime_mode"]
    let prior = MetasequoiaInputSessionBridge.loadSharedPreferences()
    defer {
      XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences { preferences in
        for key in keys { preferences[key] = prior?[key] }
      })
    }
    XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences {
      $0["touch_space_double_tap_period"] = true
      $0["next_word_prediction"] = true
      $0["default_ime_mode"] = "chinese"
    })
    let document = SpyDocument()
    try attach(document)
    let controller = makeController()

    try tapLetters("ni", in: controller)
    XCTAssertTrue(controller.hasComposition)
    try tapSpace(in: controller)
    XCTAssertEqual(document.editor.text, "你")
    XCTAssertTrue(controller.enginePrediction)
    try tapSpace(in: controller)
    XCTAssertEqual(document.editor.text, "你 ")
    XCTAssertFalse(controller.enginePrediction)
    try tapSpace(in: controller)
    XCTAssertEqual(document.editor.text, "你。")

    document.reset()
    controller.applyInputContext(keyboardType: .asciiCapable, documentIdentifier: document.documentIdentifier)
    document.editor.insertText("example")
    try tapSpace(in: controller)
    XCTAssertEqual(document.editor.text, "example ")
    try tapSpace(in: controller)
    XCTAssertEqual(document.editor.text, "example. ")
  }

  func testDoubleSpaceGestureDeclinesStaleAndUnconfirmedEdits() {
    let document = SpyDocument()
    document.editor.insertText("甲 ")
    var gesture = DoubleSpacePeriodGesture()
    gesture.arm(in: document, previousContext: "甲 ", at: 100)
    XCTAssertNil(gesture.replacement(in: document, at: 200, english: false),
                 "编辑器未写入新空格时不能回删原来的空格")

    gesture.arm(in: document, previousContext: "甲", at: 100)
    XCTAssertNil(gesture.replacement(in: document, at: 601, english: false))
    XCTAssertNil(gesture.replacement(in: document, at: 100, english: false),
                 "失败的第二次点击也会清除等待")

    gesture.arm(in: document, previousContext: "甲", at: 100)
    document.documentIdentifier = UUID()
    XCTAssertNil(gesture.replacement(in: document, at: 200, english: false),
                 "另一输入框的相同内容不能被替换")

    gesture.arm(in: document, previousContext: "甲", at: 100)
    document.reset()
    document.editor.insertText("乙 ")
    XCTAssertNil(gesture.replacement(in: document, at: 200, english: false),
                 "光标前的空格相同，但前文已被编辑器替换")
  }

  // MARK: - 辅助方法

  private func makeController(scheme: ChineseInputScheme = .quanpin) -> KeyboardViewController {
    // 键盘重读文档后会把学习设置连同引擎方案一起发给会话。只改镜像可能让九键键面配上双拼引擎。
    XCTAssertTrue(InputSchemePreference.select(scheme))
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight)
    controller.viewWillAppear(false)
    let deadline = Date().addingTimeInterval(15)
    while !controller.preferencesReloadCompleted && Date() < deadline {
      RunLoop.main.run(until: Date().addingTimeInterval(0.01))
    }
    XCTAssertTrue(controller.preferencesReloadCompleted, "键盘重载共享偏好超时")
    XCTAssertEqual(controller.inputScheme, scheme)
    XCTAssertEqual(InputSchemePreference.selectedScheme(in: controller.session.sharedPreferences), scheme)
    controller.view.layoutIfNeeded()
    addTeardownBlock {
      MainActor.assumeIsolated { controller.viewWillDisappear(false) }
    }
    return controller
  }

  private func tapLetters(_ letters: String, in controller: KeyboardViewController) throws {
    for character in letters {
      let label = "字母 \(character.uppercased())"
      let button = try XCTUnwrap(
        descendants(controller.view).first { $0.accessibilityLabel == label && !$0.isHidden } as? UIButton,
        "找不到按键 \(label)")
      button.sendActions(for: .primaryActionTriggered)
    }
    // 异步输入线程排空后，触发刷新。
    RunLoop.main.run(until: Date().addingTimeInterval(0.05))
  }

  private func tapSpace(in controller: KeyboardViewController) throws {
    let space = try spaceButton(in: controller)
    space.sendActions(for: .primaryActionTriggered)
  }

  private func tapBackspace(in controller: KeyboardViewController) throws {
    let delete = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityLabel == "删除" && !$0.isHidden } as? UIButton)
    delete.sendActions(for: .touchDown)
    delete.sendActions(for: .touchUpInside)
  }

  private func spaceButton(in controller: KeyboardViewController) throws -> UIButton {
    try XCTUnwrap(descendants(controller.view).first { $0.accessibilityIdentifier == "spaceKey" } as? UIButton)
  }

  private func candidateButton(at position: Int, in controller: KeyboardViewController) throws -> UIButton {
    let visible = descendants(controller.view).compactMap { view -> String? in
      guard let button = view as? UIButton,
            let id = button.accessibilityIdentifier,
            id.hasPrefix("candidate-"),
            !button.isHidden else { return nil }
      let title = button.configuration?.title
        ?? button.configuration?.attributedTitle.map { String($0.characters) }
        ?? ""
      return "\(id)=\(title)"
    }
    return try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "candidate-\(position)" && !$0.isHidden } as? UIButton,
      "找不到可见候选 candidate-\(position)（hasComposition=\(controller.hasComposition), isChinese=\(controller.isChineseMode), visible=\(visible)）")
  }

  private func candidateTitle(at position: Int, in controller: KeyboardViewController) throws -> String {
    let button = try candidateButton(at: position, in: controller)
    if let title = button.configuration?.title, !title.isEmpty { return title }
    if let attributed = button.configuration?.attributedTitle { return String(attributed.characters) }
    return ""
  }

  private func descendants(_ view: UIView) -> [UIView] {
    [view] + view.subviews.flatMap { descendants($0) }
  }

  /// 记录正式渲染器对文档的写入；组字标记不算已提交文本，取消标记时留下的文字（「改标记再取消标记」的上屏）才算。
  private final class SpyDocument: NSObject, UITextDocumentProxy {
    let editor = UITextView()
    var documentIdentifier = UUID()
    var insertions: [String] = []
    private var marked = ""

    var documentContextBeforeInput: String? { editor.text }
    var documentContextAfterInput: String? { "" }
    var selectedText: String? { nil }
    var documentInputMode: UITextInputMode? { editor.textInputMode }
    var hasText: Bool { editor.hasText }

    func insertText(_ text: String) {
      marked = ""
      insertions.append(text)
      editor.insertText(text)
    }

    func deleteBackward() {
      editor.deleteBackward()
    }

    func adjustTextPosition(byCharacterOffset offset: Int) {}

    func setMarkedText(_ text: String, selectedRange: NSRange) {
      marked = text
      editor.setMarkedText(text, selectedRange: selectedRange)
    }

    func unmarkText() {
      if !marked.isEmpty { insertions.append(marked) }
      marked = ""
      editor.unmarkText()
    }

    func reset() {
      insertions.removeAll()
      marked = ""
      editor.unmarkText()
      editor.text = ""
    }
  }

  private func attach(_ document: SpyDocument) throws {
    let selector = #selector(getter: UIInputViewController.textDocumentProxy)
    let inherited = try XCTUnwrap(class_getInstanceMethod(UIInputViewController.self, selector))
    let original = method_getImplementation(inherited)
    let block: @convention(block) (AnyObject) -> AnyObject = { _ in document }
    let replacement = imp_implementationWithBlock(block)
    if !class_addMethod(KeyboardViewController.self, selector, replacement, method_getTypeEncoding(inherited)) {
      method_setImplementation(try XCTUnwrap(class_getInstanceMethod(KeyboardViewController.self, selector)), replacement)
    }
    addTeardownBlock {
      if let own = class_getInstanceMethod(KeyboardViewController.self, selector) {
        method_setImplementation(own, original)
      }
      imp_removeBlock(replacement)
    }
  }
}
