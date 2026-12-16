// 原生设置页（shared/settings-ui）的存储、分组和单实例，以及 macOS 后端把三个入口接到 Rust 函数表的那一层。Rust 是替身：存储的测试直接给一个按 msime_client.h 回答的闭包，函数表那一段用 tests/core/FakeRustTable.swift。偏好全是合成值，不碰真正的状态目录。
import AppKit
import Foundation

private func check(_ condition: @autoclosure () -> Bool, _ message: String, line: UInt = #line) {
  if !condition() {
    FileHandle.standardError.write(Data("NativeSettingsUITest:\(line): \(message)\n".utf8))
    exit(1)
  }
}

/// 标点契约 `preserveEnglish` 段的 21 个键，按契约顺序，与 iOS `PreserveEnglishPunctuationList.keys` 相同。
private let preservable: [(ascii: String, chinese: String)] = [
  (",", "，"), (".", "。"), ("?", "？"), ("!", "！"), (";", "；"), (":", "："), ("(", "（"), (")", "）"),
  ("[", "【"), ("]", "】"), ("\\", "、"), ("`", "·"), ("$", "￥"), ("^", "……"), ("_", "——"), ("{", "「"),
  ("}", "」"), ("\"", "“ ”"), ("'", "‘ ’"), ("<", "《"), (">", "》"),
]

/// 按 msime_client.h 回答三个入口的偏好文档：补丁按修订号比较，按 JSON Merge Patch 合并（null 删除键，对象逐字段合并），`preserve_english_punctuation` 里有契约以外的键时报校验错误。「单按 Shift 切到英文后输出大写」一行照 Rust 的规则在 `keybindings.switch_language_shift` 关掉时不可用，「长按左 Option 打开水杉表情面板」一行在 macOS 上总是可用。
private final class FakeDocument: @unchecked Sendable {
  private let lock = NSLock()
  private var revision: UInt64 = 4
  private var preferences: [String: Any] = [
    "smart_punctuation": true,
    "quanpin_helpcode": ["enabled": false, "schema": "xiaohe"],
    "keybindings": ["switch_language_shift": true, "shift_tap_uppercase_english": false, "switch_language_ctrl": false],
  ]
  private var recorded: [(entry: NativeSettingsEntry, request: [String: Any])] = []
  var offered = true
  var backtickOffered = true
  var autocorrectOffered = false

  var calls: [(entry: NativeSettingsEntry, request: [String: Any])] { lock.lock(); defer { lock.unlock() }; return recorded }
  var current: (revision: UInt64, preferences: [String: Any]) { lock.lock(); defer { lock.unlock() }; return (revision, preferences) }

  /// 别的进程写了一次。
  func externalWrite(_ key: String, _ value: Any?) {
    lock.lock(); defer { lock.unlock() }
    preferences[key] = value
    revision += 1
  }

  /// 别的进程按补丁写了一次，嵌套对象逐字段合并。
  func externalPatch(_ patch: [String: Any]) {
    lock.lock(); defer { lock.unlock() }
    preferences = Self.merge(patch, into: preferences)
    revision += 1
  }

  func clearCalls() { lock.lock(); defer { lock.unlock() }; recorded = [] }

  func respond(_ entry: NativeSettingsEntry, _ body: Data) -> Result<Data, NativeSettingsFailure> {
    lock.lock(); defer { lock.unlock() }
    let request = (try? JSONSerialization.jsonObject(with: body)) as? [String: Any] ?? [:]
    recorded.append((entry, request))
    switch entry {
    case .preferencesLoad:
      return .success(snapshot())
    case .preferencesPatch:
      guard (request["expected_revision"] as? NSNumber)?.uint64Value == revision else { return .failure(NativeSettingsFailure(code: "conflict")) }
      let next = Self.merge(request["patch"] as? [String: Any] ?? [:], into: preferences)
      if let keys = next["preserve_english_punctuation"] as? [String], !keys.allSatisfy({ key in preservable.contains { $0.ascii == key } }) {
        return .failure(NativeSettingsFailure(code: "invalid preserve_english_punctuation"))
      }
      preferences = next
      revision += 1
      return .success(snapshot())
    case .settingsControls:
      let object: [String: Any] = [
        "revision": revision,
        "controls": [
          ["key": "quanpin_helpcode.component_filter_backtick", "offered": backtickOffered, "enabled": backtickOffered],
          ["key": SettingsKey.quanpinAutocorrectNeighbor, "offered": autocorrectOffered,
           "enabled": autocorrectOffered, "effective_value": true],
          ["key": "candidate_correction_display", "offered": true, "enabled": true],
          ["key": "keybindings.shift_tap_uppercase_english", "offered": true,
           "enabled": (preferences["keybindings"] as? [String: Any])?["switch_language_shift"] as? Bool ?? true],
          ["key": "keybindings.shift_tap_select_candidates", "offered": true, "enabled": true],
          ["key": "keybindings.symbol_panel_left_option_hold", "offered": true, "enabled": true],
          ["key": "preserve_english_punctuation", "offered": offered, "enabled": offered],
          ["key": "update_auto_download", "offered": offered, "enabled": offered],
          ["key": "keybindings.add_selected_word", "offered": true, "enabled": true],
          ["key": "keybindings.open_cloud_clipboard", "offered": true, "enabled": true],
          ["key": "keybindings.open_local_clipboard", "offered": true, "enabled": true],
        ],
        "preserve_english_keys": preservable.map { ["key": $0.ascii, "ascii": $0.ascii, "chinese": $0.chinese] },
      ]
      return .success(try! JSONSerialization.data(withJSONObject: object))
    case .checkToggleHotkey:
      return .success(try! JSONSerialization.data(withJSONObject: Self.checkHotkey(request)))
    }
  }

  /// 照 `KeybindingPreferences::check_toggle_hotkey` 回答选中文字造词槽位：空串是不绑定，必须带 Ctrl、Alt 或 Meta，出厂的 `Ctrl+Period` 归标点切换占着。
  private static func checkHotkey(_ request: [String: Any]) -> [String: Any] {
    guard ["add_selected_word", "open_cloud_clipboard", "open_local_clipboard"].contains(request["field"] as? String ?? ""), let chord = request["chord"] as? String else { return ["ok": false, "kind": "invalid"] }
    if chord.isEmpty { return ["ok": true, "chord": ""] }
    let parts = chord.split(separator: "+").map(String.init)
    guard parts.count > 1, !Set(parts.dropLast()).isDisjoint(with: ["Ctrl", "Alt", "Meta"]) else { return ["ok": false, "kind": "invalid"] }
    if chord == "Ctrl+Period" { return ["ok": false, "kind": "conflict", "owner": "toggle_punctuation"] }
    return ["ok": true, "chord": chord]
  }

  /// The same object-recursive merge as Rust `merge_preferences_patch`, written out separately so the test does not check the store against itself.
  private static func merge(_ patch: [String: Any], into base: [String: Any]) -> [String: Any] {
    var merged = base
    for (key, value) in patch {
      if value is NSNull {
        merged.removeValue(forKey: key)
      } else if let nested = value as? [String: Any] {
        merged[key] = merge(nested, into: base[key] as? [String: Any] ?? [:])
      } else {
        merged[key] = value
      }
    }
    return merged
  }

  private func snapshot() -> Data {
    try! JSONSerialization.data(withJSONObject: ["format_version": 1, "revision": revision, "preferences": preferences])
  }
}

@MainActor private func store(_ document: FakeDocument) -> PreferenceDocumentStore {
  PreferenceDocumentStore(host: NativeSettingsHost(stateRoot: "/synthetic/state", platform: "macos", enabledInputModes: ["quanpin", "wubi"]),
                          call: { document.respond($0, $1) })
}

@main enum NativeSettingsUITest {
  @MainActor static func main() async throws {
    try await testLoadAndRules()
    try await testPreserveEnglishOrderAndClearing()
    try await testConflictReplaysOnce()
    try await testRejectedWriteShowsStoredValue()
    try await testExternalChangesAndQueuedWrites()
    try await testShiftTapUppercaseEnglish()
    try await testShiftTapSelectCandidates()
    try await testLeftOptionHold()
    try await testComponentFilterBacktick()
    await testQuanpinAutocorrectIntentSurvivesConflict()
    await testCandidateCorrectionDisplay()
    try await testUpdateAutoDownload()
    try await testAddSelectedWordHotkey()
    testHotkeyChordNames()
    try await testCloudClipboardShortcut()
    try await testLocalClipboardShortcut()
    testShortcutChord()
    testPages()
    testPatchShape()
    testInfoTip()
    testSingleInstance()
    testRustTable()
    await NativeSettingsWubiPlacementTest.run()
    try await NativeSettingsWebDAVTest.run()
    print("NativeSettingsUITest passed")
  }

  @MainActor static func testQuanpinAutocorrectIntentSurvivesConflict() async {
    let document = FakeDocument()
    document.backtickOffered = false
    document.autocorrectOffered = true
    let settings = store(document)
    await settings.reload()
    let key = SettingsKey.quanpinAutocorrectNeighbor
    check(settings.value(key) == nil, "旧文档没有邻键字段")
    check(settings.controls?.control(key)?.effectiveValue == true, "使用 Rust 给出的有效初值")
    check(settings.controls.map { NativeSettingsPage.available(in: $0).contains(.input) } == true,
          "只有纠错可用时也有输入页")

    document.externalPatch(["quanpin": ["autocorrect_missing": false]])
    let saved = await settings.writeQuanpinAutocorrect(key, false).value
    check(saved && settings.value(key) as? Bool == false, "冲突后重试并读回邻键开关")
    let requests = document.calls.filter { $0.entry == .preferencesPatch }.map(\.request)
    check(requests.count == 2, "只重试一次")
    for request in requests {
      let patch = request["patch"] as? [String: [String: Bool]]
      check(request["preserve_quanpin_autocorrect"] as? Bool == true &&
              patch == ["quanpin": ["autocorrect_neighbor": false]], "重试保留纠错意图且只写被选中的一项")
    }
    check(settings.value(SettingsKey.quanpinAutocorrectMissing) as? Bool == false, "保留另一进程已经写下的值")
    let ordinary = await settings.write("smart_punctuation", false).value
    let ordinaryRequest = document.calls.last { $0.entry == .preferencesPatch }?.request
    check(ordinary && ordinaryRequest?["preserve_quanpin_autocorrect"] == nil, "其他偏好仍发送原来的补丁")
  }

  @MainActor static func testLoadAndRules() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    check(settings.revision == 4 && settings.preferences["smart_punctuation"] as? Bool == true, "the snapshot was not adopted")
    guard let controls = settings.controls else { return check(false, "the rules were not read") }
    check(controls.offers(SettingsKey.preserveEnglishPunctuation), "the punctuation row is offered by Rust")
    check(controls.preserveEnglishKeys.map(\.key) == preservable.map(\.ascii), "the 21 keys keep the contract order")
    check(controls.preserveEnglishKeys.count == 21, "the contract lists 21 keys")
    let request = document.calls.first { $0.entry == .settingsControls }?.request ?? [:]
    check(request["platform"] as? String == "macos" && request["enabled_input_modes"] as? [String] == ["quanpin", "wubi"]
            && request["preferences_directory"] as? String == "/synthetic/state", "the rules request carries the host")
  }

  @MainActor static func testPreserveEnglishOrderAndClearing() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    let controls = settings.controls!
    // 先开后面的键再开前面的，写进去的仍按契约顺序。
    var selection: [String] = []
    for key in ["`", ","] {
      selection = controls.preservedEnglish(selection, setting: key, to: true)
      let saved = await settings.write(SettingsKey.preserveEnglishPunctuation, selection).value
      check(saved, "turning on \(key) was saved")
    }
    check(document.current.preferences["preserve_english_punctuation"] as? [String] == [",", "`"], "the set is written in contract order")
    check(settings.value(SettingsKey.preserveEnglishPunctuation) as? [String] == [",", "`"], "the page shows what was written")
    check(controls.preservedEnglish([",", "`", "unknown"], setting: "x", to: false) == [",", "`"], "keys outside the contract are dropped")
    // 全部取消时删掉这个键，补丁里是 null。
    for key in [",", "`"] {
      selection = controls.preservedEnglish(selection, setting: key, to: false)
      _ = await settings.write(SettingsKey.preserveEnglishPunctuation, selection.isEmpty ? nil : selection).value
    }
    let last = document.calls.last { $0.entry == .preferencesPatch }?.request["patch"] as? [String: Any]
    check(last?["preserve_english_punctuation"] is NSNull, "clearing every key sends null")
    check(document.current.preferences["preserve_english_punctuation"] == nil, "clearing every key deletes it from the document")
    check(settings.value(SettingsKey.preserveEnglishPunctuation) == nil && settings.saveFailure == nil, "the page shows the deleted key")
  }

  @MainActor static func testConflictReplaysOnce() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    document.externalWrite("smart_punctuation", false)
    document.clearCalls()
    let saved = await settings.write(SettingsKey.preserveEnglishPunctuation, ["$"]).value
    let patches = document.calls.filter { $0.entry == .preferencesPatch }
    check(saved && patches.count == 2, "a conflict reloads and replays the same patch once")
    check((patches[0].request["expected_revision"] as? NSNumber)?.uint64Value == 4
            && (patches[1].request["expected_revision"] as? NSNumber)?.uint64Value == 5, "the replay uses the reloaded revision")
    check(NSDictionary(dictionary: patches[0].request["patch"] as? [String: Any] ?? [:])
            .isEqual(to: patches[1].request["patch"] as? [String: Any] ?? [:]), "the replay sends the same patch")
    check(document.current.preferences["smart_punctuation"] as? Bool == false, "the other process's write survives")
    check(document.current.preferences["preserve_english_punctuation"] as? [String] == ["$"], "the replayed patch landed")
  }

  @MainActor static func testRejectedWriteShowsStoredValue() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    let saved = await settings.write(SettingsKey.preserveEnglishPunctuation, ["/"]).value
    check(!saved, "a key outside the contract is rejected by Rust")
    check(settings.value(SettingsKey.preserveEnglishPunctuation) == nil, "the control returns to the stored value")
    check(settings.saveFailure == NativeSettingsSaveFailure.message, "the failure is shown")
    let retried = await settings.write(SettingsKey.preserveEnglishPunctuation, [","]).value
    check(retried && settings.saveFailure == nil, "the next successful write clears the failure")
  }

  @MainActor static func testExternalChangesAndQueuedWrites() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    document.clearCalls()
    await settings.refreshIfChanged()
    check(!document.calls.contains { $0.entry == .settingsControls }, "an unchanged revision does not recompute the rules")
    document.externalWrite("preserve_english_punctuation", ["?"])
    document.offered = false
    await settings.refreshIfChanged()
    check(settings.value(SettingsKey.preserveEnglishPunctuation) as? [String] == ["?"], "another process's change is picked up")
    check(settings.controls?.offers(SettingsKey.preserveEnglishPunctuation) == false, "the rules are recomputed after a change")
    document.offered = true
    // 两次写入排队：第二个用第一个写完的修订号，不撞修订号；排队期间控件已经显示两次改动。
    document.clearCalls()
    let first = settings.write(SettingsKey.preserveEnglishPunctuation, ["?", "!"])
    let second = settings.write("smart_punctuation", false)
    check(settings.value(SettingsKey.preserveEnglishPunctuation) as? [String] == ["?", "!"]
            && settings.value("smart_punctuation") as? Bool == false, "queued writes show on the controls at once")
    let saved = await (first.value, second.value)
    check(saved.0 && saved.1, "both queued writes were saved")
    check(document.calls.filter { $0.entry == .preferencesPatch }.count == 2, "queued writes do not conflict with each other")
    check(document.current.preferences["smart_punctuation"] as? Bool == false
            && document.current.preferences["preserve_english_punctuation"] as? [String] == ["?", "!"], "both writes landed")
  }

  /// #11846：这一行出不出现、能不能改都照 Rust 给的；改动只写 `keybindings` 里这一个键，别的切换键保留；单按 Shift 切换在别处被关掉后，下一次修订号检查时这一行变灰，但不消失、存着的值不动。
  @MainActor static func testShiftTapUppercaseEnglish() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    let key = SettingsKey.shiftTapUppercaseEnglish
    check(key == "keybindings.shift_tap_uppercase_english", "the key matches controls.rs")
    guard let row = settings.controls?.control(key) else { return check(false, "Rust lists the row") }
    check(row.offered && row.enabled, "the row is offered and enabled while Shift switches languages")
    check(settings.value(key) as? Bool == false, "the page reads the stored value")
    document.clearCalls()
    let saved = await settings.write(key, true).value
    check(saved, "turning it on was saved")
    let patch = document.calls.first { $0.entry == .preferencesPatch }?.request["patch"] as? [String: Any]
    check(NSDictionary(dictionary: patch ?? [:]).isEqual(to: ["keybindings": ["shift_tap_uppercase_english": true]]), "the patch carries only this key")
    let keybindings = document.current.preferences["keybindings"] as? [String: Any]
    check(keybindings?["shift_tap_uppercase_english"] as? Bool == true, "the key landed")
    check(keybindings?["switch_language_shift"] as? Bool == true && keybindings?["switch_language_ctrl"] as? Bool == false,
          "the other language switch keys are kept")
    // 设置应用里把「切换中英文」改成别的键。
    document.externalPatch(["keybindings": ["switch_language_shift": false, "switch_language_ctrl": true]])
    await settings.refreshIfChanged()
    guard let disabled = settings.controls?.control(key) else { return check(false, "the row is still listed") }
    check(disabled.offered && !disabled.enabled, "without Shift switching the row stays but is disabled")
    check(NativeSettingsPage.available(in: settings.controls!).contains(.keys), "the keys group stays in the sidebar")
    check(settings.value(key) as? Bool == true, "the stored value is shown, not reset")
    document.externalPatch(["keybindings": ["switch_language_shift": true]])
    await settings.refreshIfChanged()
    check(settings.controls?.control(key)?.enabled == true, "turning Shift switching back on enables the row again")
  }

  @MainActor static func testShiftTapSelectCandidates() async throws {
    let document = FakeDocument()
    document.externalPatch(["keybindings": ["switch_language_shift": false]])
    let settings = store(document)
    await settings.reload()
    let key = SettingsKey.shiftTapSelectCandidates
    check(settings.controls?.control(key)?.enabled == true, "candidate selection can be enabled with Shift switching off")
    check(settings.value(key) == nil, "older preferences leave candidate selection off")
    document.clearCalls()
    let saved = await settings.write(key, true).value
    check(saved, "turning it on was saved")
    let patch = document.calls.first { $0.entry == .preferencesPatch }?.request["patch"] as? [String: Any]
    check(NSDictionary(dictionary: patch ?? [:]).isEqual(to: ["keybindings": ["shift_tap_select_candidates": true]]), "the patch carries only this key")
    check(settings.value(SettingsKey.shiftTapUppercaseEnglish) as? Bool == false, "uppercase remains off")
    check(settings.value("keybindings.switch_language_shift") as? Bool == false, "Shift mode switching remains off")
  }

  /// #11859：出厂关，文档里没有这个键时按关显示；改动只写 `keybindings` 里这一个键，别的切换键和大写英文开关保留；关掉单按 Shift 切换不影响这一行；关掉时写的是 `false` 而不是删键。
  @MainActor static func testLeftOptionHold() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    let key = SettingsKey.symbolPanelLeftOptionHold
    check(key == "keybindings.symbol_panel_left_option_hold", "the key matches controls.rs")
    check(NativeSettingsPage.keys.keys == [SettingsKey.shiftTapUppercaseEnglish, SettingsKey.shiftTapSelectCandidates, key, SettingsKey.addSelectedWord,
                                         SettingsKey.openLocalClipboard, SettingsKey.openCloudClipboard],
          "the rows belong to the keys group, Shift first, the hotkeys last")
    guard let row = settings.controls?.control(key) else { return check(false, "Rust lists the row") }
    check(row.offered && row.enabled, "the row is offered and enabled")
    check(settings.value(key) == nil, "the fixture starts without the key")
    check(settings.value(key) as? Bool ?? false == false, "a missing key shows the factory off")
    document.clearCalls()
    let saved = await settings.write(key, true).value
    check(saved, "turning it on was saved")
    let patch = document.calls.first { $0.entry == .preferencesPatch }?.request["patch"] as? [String: Any]
    check(NSDictionary(dictionary: patch ?? [:]).isEqual(to: ["keybindings": ["symbol_panel_left_option_hold": true]]), "the patch carries only this key")
    var keybindings = document.current.preferences["keybindings"] as? [String: Any]
    check(keybindings?["symbol_panel_left_option_hold"] as? Bool == true, "the key landed")
    check(keybindings?["switch_language_shift"] as? Bool == true && keybindings?["shift_tap_uppercase_english"] as? Bool == false
            && keybindings?["switch_language_ctrl"] as? Bool == false, "the other keybindings are kept")
    document.externalPatch(["keybindings": ["switch_language_shift": false, "switch_language_ctrl": true]])
    await settings.refreshIfChanged()
    check(settings.controls?.control(SettingsKey.shiftTapUppercaseEnglish)?.enabled == false, "the Shift row follows Shift switching")
    check(settings.controls?.control(key)?.enabled == true, "the Option row does not depend on Shift switching")
    check(settings.value(key) as? Bool == true, "the stored value survives an external change")
    let cleared = await settings.write(key, false).value
    check(cleared, "turning it off was saved")
    keybindings = document.current.preferences["keybindings"] as? [String: Any]
    check(keybindings?["symbol_panel_left_option_hold"] as? Bool == false, "turning it off writes false")
  }

  /// #11804: the switch writes only `quanpin_helpcode.component_filter_backtick`, and the helpcode switch and table in the same object survive both the queued local view and the stored document.
  @MainActor static func testComponentFilterBacktick() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    check(settings.controls?.offers(SettingsKey.componentFilterBacktick) == true, "the backtick row is offered by Rust")
    check(settings.value(SettingsKey.componentFilterBacktick) == nil, "a missing key reads as off")
    document.clearCalls()
    let pending = settings.write(SettingsKey.componentFilterBacktick, true)
    let queued = settings.value("quanpin_helpcode") as? [String: Any]
    check(queued?["enabled"] as? Bool == false && queued?["schema"] as? String == "xiaohe"
            && queued?["component_filter_backtick"] as? Bool == true, "the queued view keeps enabled and schema")
    let savedOn = await pending.value
    check(savedOn, "turning the filter on was saved")
    let patch = document.calls.first { $0.entry == .preferencesPatch }?.request["patch"] as? [String: Any]
    check(NSDictionary(dictionary: patch ?? [:]).isEqual(to: ["quanpin_helpcode": ["component_filter_backtick": true]]),
          "the patch carries only the nested field")
    let stored = document.current.preferences["quanpin_helpcode"] as? [String: Any]
    check(stored?["enabled"] as? Bool == false && stored?["schema"] as? String == "xiaohe"
            && stored?["component_filter_backtick"] as? Bool == true, "the stored object keeps enabled and schema")
    check(settings.value(SettingsKey.componentFilterBacktick) as? Bool == true, "the page shows what was written")
    let savedOff = await settings.write(SettingsKey.componentFilterBacktick, false).value
    check(savedOff, "turning the filter off was saved")
    let off = document.current.preferences["quanpin_helpcode"] as? [String: Any]
    check(off?["component_filter_backtick"] as? Bool == false && off?["schema"] as? String == "xiaohe", "turning it off keeps the table")
    document.backtickOffered = false
    document.externalWrite("smart_punctuation", false)
    await settings.refreshIfChanged()
    check(settings.controls?.offers(SettingsKey.componentFilterBacktick) == false, "an edition without quanpin hides the row")
  }

  @MainActor static func testUpdateAutoDownload() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    let page = UpdatesPage(store: settings, controls: settings.controls!)
    check(settings.controls?.offers(SettingsKey.updateAutoDownload) == true, "the updates row is offered by Rust")
    check(!page.autoDownload.wrappedValue, "a document without the key shows the switch off")
    document.clearCalls()
    page.autoDownload.wrappedValue = true
    check(page.autoDownload.wrappedValue, "the switch shows the change before the write lands")
    // The binding drops the write's task; writes run one after another, so awaiting a later one waits for it.
    _ = await settings.write("smart_punctuation", true).value
    let on = document.calls.first { $0.entry == .preferencesPatch }?.request["patch"] as? [String: Any]
    check(on?.count == 1 && on?["update_auto_download"] as? Bool == true, "turning it on sends only this key as true")
    check(document.current.preferences["update_auto_download"] as? Bool == true, "turning it on writes true")
    document.clearCalls()
    page.autoDownload.wrappedValue = false
    _ = await settings.write("smart_punctuation", true).value
    let off = document.calls.first { $0.entry == .preferencesPatch }?.request["patch"] as? [String: Any]
    check(off?["update_auto_download"] is NSNull, "turning it off sends null, the way Rust leaves the default out of the document")
    check(document.current.preferences["update_auto_download"] == nil && !page.autoDownload.wrappedValue, "turning it off deletes the key")
    document.externalWrite("update_auto_download", true)
    await settings.refreshIfChanged()
    check(page.autoDownload.wrappedValue, "another process turning it on shows on the switch")
    check(UpdatesPage.autoDownloadInfo.contains("设置窗口开着时生效"), "the note says it only works while the settings window is open")
  }

  @MainActor static func testCandidateCorrectionDisplay() async {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    let key = SettingsKey.candidateCorrectionDisplay
    guard let controls = settings.controls else { return check(false, "the input controls were loaded") }
    check(NativeSettingsPage.input.keys.contains(key) && controls.offers(key), "the row belongs to input settings")
    let selection = InputPage(store: settings, controls: controls).correctionDisplay
    check(selection.wrappedValue == "full", "a missing key displays complete annotation")
    selection.wrappedValue = "marker"
    selection.wrappedValue = "hidden"
    _ = await settings.write("smart_punctuation", true).value
    check(selection.wrappedValue == "hidden" && document.current.preferences[key] as? String == "hidden", "the latest selection is saved")
    selection.wrappedValue = "full"
    _ = await settings.write("smart_punctuation", true).value
    check(selection.wrappedValue == "full" && document.current.preferences[key] == nil, "the default clears only the display preference")
  }

  /// #11949：录到的组合键先经 Rust 试写，通过才写进 `keybindings.add_selected_word`，补丁只带这一个键；冲突和不合法的组合键给出与 Windows 相同的提示、文档不变；Esc 什么也不做；Delete 清除时删掉这个键，别的切换键保留；试写带上当前文档的切换键和 Ctrl+F9 语音键开关。
  @MainActor static func testAddSelectedWordHotkey() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    let key = SettingsKey.addSelectedWord
    check(key == "keybindings.add_selected_word", "the key matches controls.rs")
    guard let row = settings.controls?.control(key) else { return check(false, "Rust lists the row") }
    check(row.offered && row.enabled, "the row is offered and enabled")
    check(NativeSettingsPage.available(in: settings.controls!).contains(.keys), "the keys group lists it")
    check(settings.value(key) == nil, "the fixture starts unbound")
    let record = { (input: HotkeyRecorderInput) in
      await HotkeyRecording.apply(input, field: "add_selected_word", path: key, store: settings)
    }
    var patches: [[String: Any]] { document.calls.filter { $0.entry == .preferencesPatch }.compactMap { $0.request["patch"] as? [String: Any] } }
    var checks: [[String: Any]] { document.calls.filter { $0.entry == .checkToggleHotkey }.map(\.request) }

    document.clearCalls()
    let accepted = await record(.chord("Ctrl+Alt+KeyW"))
    check(accepted == nil, "an accepted chord shows no error")
    check(checks.count == 1 && checks[0]["field"] as? String == "add_selected_word" && checks[0]["chord"] as? String == "Ctrl+Alt+KeyW",
          "the chord was checked in its own slot")
    check(checks[0]["voice_ctrl_f9"] as? Bool == true, "a missing voice_input.hotkey_ctrl_f9 is checked as the factory on")
    check((checks[0]["keybindings"] as? [String: Any])?["switch_language_shift"] as? Bool == true, "the check sees the document's keybindings")
    check(patches.count == 1 && NSDictionary(dictionary: patches[0]).isEqual(to: ["keybindings": ["add_selected_word": "Ctrl+Alt+KeyW"]]),
          "the patch carries only this key")
    check(settings.value(key) as? String == "Ctrl+Alt+KeyW", "the page shows the saved chord")

    document.clearCalls()
    let conflict = await record(.chord("Ctrl+Period"))
    check(conflict == HotkeyRecording.conflictMessage, "a taken chord says it conflicts")
    let unmodified = await record(.chord("Shift+KeyW"))
    check(unmodified == HotkeyRecording.invalidMessage, "a chord without Control, Option or Command is rejected")
    let unsupported = await record(.unsupportedKey)
    check(unsupported == HotkeyRecording.invalidMessage, "a key outside the contract is rejected")
    check(checks.count == 2, "only the two recorded chords reached Rust")
    let cancelled = await record(.cancel)
    check(cancelled == nil && checks.count == 2, "Esc neither checks nor writes")
    check(patches.isEmpty && settings.value(key) as? String == "Ctrl+Alt+KeyW", "rejections leave the binding alone")

    document.externalPatch(["voice_input": ["hotkey_ctrl_f9": false]])
    await settings.refreshIfChanged()
    document.clearCalls()
    let cleared = await record(.clear)
    check(cleared == nil, "clearing shows no error")
    check(checks.first?["chord"] as? String == "" && checks.first?["voice_ctrl_f9"] as? Bool == false,
          "clearing is checked as unbound with the document's voice key switch")
    check(patches.count == 1 && NSDictionary(dictionary: patches[0]).isEqual(to: ["keybindings": ["add_selected_word": NSNull()]]),
          "clearing deletes the key")
    let keybindings = document.current.preferences["keybindings"] as? [String: Any]
    check(keybindings?["add_selected_word"] == nil && keybindings?["switch_language_shift"] as? Bool == true, "the other keybindings are kept")
    check(settings.value(key) == nil, "the page shows unbound")
  }

  /// 按下的键写成 client-core `KeyChord` 的规范写法：主键按布局字符认、表外的键不认，修饰键按 Ctrl、Alt、Shift、Meta 排；录制框里画成按键符号。
  static func testHotkeyChordNames() {
    check(HotkeyChord.keyName(keyCode: 13, character: "w") == "KeyW", "W on the ANSI position")
    check(HotkeyChord.keyName(keyCode: 47, character: "v") == "KeyV", "Dvorak's V on the period position is KeyV")
    check(HotkeyChord.keyName(keyCode: 14, character: ".") == "Period", "Dvorak's period on the E position is Period")
    check(HotkeyChord.keyName(keyCode: 13, character: "ц") == "KeyW", "a non-Latin layout falls back to the ANSI position")
    check(HotkeyChord.keyName(keyCode: 13, character: "é") == "KeyW", "a non-ASCII character falls back to the ANSI position")
    check(HotkeyChord.keyName(keyCode: 18, character: "&") == nil, "a printable character outside the table is not a key")
    check(HotkeyChord.keyName(keyCode: 49, character: " ") == "Space" && HotkeyChord.keyName(keyCode: 101, character: nil) == "F9",
          "space and function keys go by position")
    check(HotkeyChord.keyName(keyCode: 65, character: ".") == nil && HotkeyChord.keyName(keyCode: 123, character: nil) == nil,
          "keypad and arrow keys are not in the contract")
    check(HotkeyChord.keys.count == 26 + 10 + 12 + 1 + 11, "every contract key is listed once")
    check(HotkeyChord.text(key: "KeyW", control: true, option: true, shift: true, command: true) == "Ctrl+Alt+Shift+Meta+KeyW",
          "modifiers go in contract order")
    check(HotkeyChord.text(key: "Digit1", control: false, option: true, shift: false, command: false) == "Alt+Digit1", "only pressed modifiers")
    check(HotkeyChord.display("Ctrl+Alt+KeyW") == "⌃⌥W" && HotkeyChord.display("Shift+Meta+Slash") == "⇧⌘/", "the button shows key symbols")
    let key = { (code: UInt16, flags: NSEvent.ModifierFlags) -> NSEvent in
      NSEvent.keyEvent(with: .keyDown, location: .zero, modifierFlags: flags, timestamp: 0, windowNumber: 0, context: nil,
                       characters: "", charactersIgnoringModifiers: "", isARepeat: false, keyCode: code)!
    }
    check(HotkeyRecorderRow.input(for: key(53, [])) == .cancel, "Esc cancels")
    check(HotkeyRecorderRow.input(for: key(51, [])) == .clear && HotkeyRecorderRow.input(for: key(117, [])) == .clear, "Delete clears")
    check(HotkeyRecorderRow.input(for: key(49, [.control, .shift])) == .chord("Ctrl+Shift+Space"), "a chord is written in contract order")
    check(HotkeyRecorderRow.input(for: key(65, [.control])) == .unsupportedKey, "a keypad key is not recorded")
  }

  /// #11677：缺省不绑定；录下的组合键先经试写，通过才写进文档，冲突和缺修饰键时不写；清除时删掉这个键。
  @MainActor static func testCloudClipboardShortcut() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    let key = SettingsKey.openCloudClipboard
    check(key == "keybindings.open_cloud_clipboard", "the key matches controls.rs")
    check(settings.controls?.offers(key) == true, "Rust offers the row on macOS")
    check(settings.value(key) == nil, "unbound by default")
    document.clearCalls()
    let accepted = await settings.checkToggleHotkey(field: "open_cloud_clipboard", chord: "Ctrl+Alt+KeyV")
    check(accepted == .accepted("Ctrl+Alt+KeyV"), "a free chord is accepted")
    let request = document.calls.first { $0.entry == .checkToggleHotkey }?.request ?? [:]
    check(request["field"] as? String == "open_cloud_clipboard" && request["chord"] as? String == "Ctrl+Alt+KeyV"
            && request["voice_ctrl_f9"] as? Bool == true
            && (request["keybindings"] as? [String: Any])?["switch_language_shift"] as? Bool == true,
          "the check carries the field, the chord and the stored keybindings")
    check(!document.calls.contains { $0.entry == .preferencesPatch }, "checking does not write")
    let conflict = await settings.checkToggleHotkey(field: "open_cloud_clipboard", chord: "Ctrl+Period")
    check(conflict == .conflict(owner: "toggle_punctuation"), "a taken chord names its owner")
    check(ShortcutChord.rejection(conflict) == "与水杉的「中英文标点切换」相同，请换一个组合键", "the conflict explains itself")
    check(ShortcutChord.rejection(.conflict(owner: "editing_shortcut")) == "这是复制、粘贴、剪切、撤销或全选的快捷键，请换一个组合键",
          "an editing chord says why it is refused")
    check(ShortcutChord.ownerName("macos_candidate_deletion") == "Control+Option+Shift+数字 删除候选",
          "the candidate deletion chords are named")
    let typing = await settings.checkToggleHotkey(field: "open_cloud_clipboard", chord: "Shift+KeyV")
    check(typing == .invalid, "a typing chord is refused")
    check(ToggleHotkeyCheck.decode(Data(#"{"ok":false,"kind":"system_conflict"}"#.utf8)) == .systemConflict,
          "the host's system conflict is decoded")
    check(ShortcutChord.rejection(.systemConflict) == "已被系统或其他应用的快捷键占用，请换一个组合键", "the system conflict explains itself")
    let saved = await settings.write(key, "Ctrl+Alt+KeyV").value
    check(saved && (document.current.preferences["keybindings"] as? [String: Any])?["open_cloud_clipboard"] as? String == "Ctrl+Alt+KeyV",
          "the accepted chord is written")
    _ = await settings.write(key, nil).value
    check((document.current.preferences["keybindings"] as? [String: Any])?["open_cloud_clipboard"] == nil, "clearing deletes the key")
    check((document.current.preferences["keybindings"] as? [String: Any])?["switch_language_shift"] as? Bool == true, "other keys stay")
  }

  @MainActor static func testLocalClipboardShortcut() async throws {
    let document = FakeDocument()
    let settings = store(document)
    await settings.reload()
    let key = SettingsKey.openLocalClipboard
    check(settings.controls?.offers(key) == true && settings.value(key) == nil, "本地剪贴板快捷键缺省不绑定")
    let accepted = await settings.checkToggleHotkey(field: "open_local_clipboard", chord: "Ctrl+Alt+KeyB")
    check(accepted == .accepted("Ctrl+Alt+KeyB"), "可以录入本地剪贴板快捷键")
    _ = await settings.write(SettingsKey.openCloudClipboard, "Ctrl+Alt+KeyV").value
    _ = await settings.write(key, "Ctrl+Alt+KeyB").value
    _ = await settings.write(key, nil).value
    let after = document.current.preferences["keybindings"] as? [String: Any]
    check(after?["open_local_clipboard"] == nil && after?["open_cloud_clipboard"] as? String == "Ctrl+Alt+KeyV",
          "清除本地快捷键时保留云剪贴板快捷键")
    check(ShortcutChord.ownerName("open_local_clipboard") == "打开本地剪贴板", "冲突提示能指出本地剪贴板快捷键")
  }

  static func testShortcutChord() {
    check(ShortcutChord.keyName(keyCode: 9, character: "v") == "KeyV", "a letter follows the layout character")
    // Dvorak：V 位上打出的是句号。
    check(ShortcutChord.keyName(keyCode: 47, character: "v") == "KeyV" && ShortcutChord.keyName(keyCode: 9, character: ".") == "Period",
          "printable keys use the layout character, not the position")
    check(ShortcutChord.keyName(keyCode: 18, character: "1") == "Digit1", "digits")
    check(ShortcutChord.keyName(keyCode: 49, character: " ") == "Space" && ShortcutChord.keyName(keyCode: 100, character: nil) == "F8",
          "space and function keys go by position")
    check(ShortcutChord.keyName(keyCode: 83, character: "1") == nil, "the keypad is not a main key")
    check(ShortcutChord.keyName(keyCode: 123, character: nil) == nil, "arrows are not main keys")
    check(ShortcutChord.text(key: "KeyV", control: true, option: true, shift: false, command: true) == "Ctrl+Alt+Meta+KeyV",
          "modifiers keep the canonical order")
    check(ShortcutChord.display("Ctrl+Alt+Shift+Meta+KeyV") == "⌃⌥⇧⌘V" && ShortcutChord.display("Alt+Digit3") == "⌥3"
            && ShortcutChord.display("Ctrl+Space") == "⌃空格" && ShortcutChord.display("Meta+Period") == "⌘.",
          "the chord shows in macOS symbols")
    check(ShortcutChord.display("") == nil, "an empty chord shows nothing")
  }

  @MainActor static func testPages() {
    func controls(keys: Bool = true, punctuation: Bool, backtick: Bool = false, updates: Bool = false) -> SettingsControls {
      SettingsControls.decode(try! JSONSerialization.data(withJSONObject: [
        "revision": 1,
        "controls": [
          ["key": "quanpin_helpcode.component_filter_backtick", "offered": backtick, "enabled": backtick],
          ["key": "keybindings.shift_tap_uppercase_english", "offered": keys, "enabled": false],
          ["key": "keybindings.shift_tap_select_candidates", "offered": keys, "enabled": keys],
          ["key": "keybindings.symbol_panel_left_option_hold", "offered": keys, "enabled": false],
          ["key": "preserve_english_punctuation", "offered": punctuation, "enabled": punctuation],
          ["key": "update_auto_download", "offered": updates, "enabled": true],
        ],
        "preserve_english_keys": [] as [Any],
      ]))!
    }
    check(NativeSettingsPage.available(in: controls(punctuation: true)) == [.keys, .punctuation], "groups keep their fixed order")
    check(NativeSettingsPage.available(in: controls(keys: false, punctuation: true)) == [.punctuation], "an offered row lists its group")
    check(NativeSettingsPage.available(in: controls(punctuation: false)) == [.keys], "a disabled but offered row still lists its group")
    check(NativeSettingsPage.available(in: controls(keys: false, punctuation: false)).isEmpty, "a group without offered rows is not listed")
    check(NativeSettingsPage.resolve("punctuation", in: controls(punctuation: true)) == .punctuation, "a named page opens")
    check(NativeSettingsPage.resolve("keys", in: controls(punctuation: true)) == .keys, "the keys page opens by name")
    check(NativeSettingsPage.resolve("settings:unknown", in: controls(punctuation: true)) == .keys, "an unknown page opens the first group")
    check(NativeSettingsPage.resolve("keys", in: controls(keys: false, punctuation: true)) == .punctuation, "a page that is not offered opens the first group")
    check(NativeSettingsPage.resolve(nil, in: controls(keys: false, punctuation: false)) == nil, "nothing opens when no group is offered")
    check(NativeSettingsPage.available(in: controls(punctuation: true, backtick: true)) == [.input, .keys, .punctuation], "groups keep the sidebar order")
    check(NativeSettingsPage.available(in: controls(keys: false, punctuation: false, backtick: true)) == [.input], "an edition without Chinese punctuation still lists 输入")
    check(NativeSettingsPage.resolve("input", in: controls(punctuation: true, backtick: true)) == .input, "the input page opens by name")
    check(NativeSettingsPage.resolve("input", in: controls(punctuation: true)) == .keys, "a page without offered rows falls back to the first group")
    check(NativeSettingsPage.available(in: controls(punctuation: true, updates: true)) == [.keys, .punctuation, .updates], "the updates group follows punctuation")
    check(NativeSettingsPage.available(in: controls(keys: false, punctuation: false, updates: true)) == [.updates], "the updates group stands on its own row")
    check(NativeSettingsPage.resolve("updates", in: controls(punctuation: true, updates: true)) == .updates, "the updates page opens by name")
    check(NativeSettingsPage.resolve("updates", in: controls(keys: false, punctuation: true)) == .punctuation, "an updates page Rust does not offer falls back to the first group")
    let available = controls(punctuation: true, updates: true)
    let withoutCollections = NativeSettingsNavigation(requested: "dictionary")
    withoutCollections.settle(with: available)
    check(withoutCollections.selection == .keys, "没有本地分组操作的宿主回退到第一个分组")
    var opens = 0
    let withCollections = NativeSettingsNavigation(requested: "dictionary", openDictionaryCollections: {
      opens += 1
      return true
    })
    check(withCollections.availablePages(in: available) == [.keys, .punctuation, .dictionary, .updates], "词库出现在标点和更新之间")
    let noPreferences = controls(keys: false, punctuation: false)
    withCollections.settle(with: noPreferences)
    check(withCollections.selection == .dictionary, "能打开只包含管理操作的词库页")
    check(opens == 0, "切换词库页时不打开词库分组窗口")
    check(withCollections.openDictionaryCollections?() == true && opens == 1, "打开操作调用宿主一次")
    check(NativeSettingsPage.resolve("webdav", in: controls(punctuation: true)) == .keys, "未提供同步入口的宿主沿用原有分组")
    check(NativeSettingsPage.resolve("webdav", in: controls(keys: false, punctuation: false), offersWebDAV: true) == .webDAV, "未提供其他设置时仍能打开同步页")
    let withBoth = NativeSettingsNavigation(requested: "webdav", openDictionaryCollections: { true }, offersWebDAV: true)
    withBoth.settle(with: available)
    check(withBoth.selection == .webDAV &&
          withBoth.availablePages(in: available) == [.keys, .punctuation, .dictionary, .updates, .webDAV],
          "同一宿主提供词库和同步时，直接打开同步页并显示两个入口")
  }

  static func testPatchShape() {
    let nested = PreferenceDocumentStore.patch("quanpin_helpcode.component_filter_backtick", true)
    check((nested["quanpin_helpcode"] as? [String: Any])?["component_filter_backtick"] as? Bool == true, "a dotted key becomes a nested patch")
    check(PreferenceDocumentStore.patch("wubi_phrase_placement", nil)["wubi_phrase_placement"] is NSNull, "nil becomes null")
    let merged = PreferenceDocumentStore.merging(nested, into: ["quanpin_helpcode": ["enabled": true, "schema": "zhengma"], "keep": 1])
    let helpcode = merged["quanpin_helpcode"] as? [String: Any]
    check(helpcode?["enabled"] as? Bool == true && helpcode?["schema"] as? String == "zhengma"
            && helpcode?["component_filter_backtick"] as? Bool == true && merged["keep"] as? Int == 1, "a nested patch keeps sibling fields")
    check(PreferenceDocumentStore.merging(["list": ["b"]], into: ["list": ["a", "c"]])["list"] as? [String] == ["b"], "arrays are replaced")
  }

  static func testInfoTip() {
    check(InfoTip.accessibilityName(subject: "保留英文的标点", text: "说明正文") == "保留英文的标点的说明：说明正文", "the reader name names its subject")
    check(InfoTip.accessibilityName(subject: nil, text: "说明正文") == "说明：说明正文", "a tip without a subject")
    let short = InfoBubble.textWidth(for: "短")
    let long = InfoBubble.textWidth(for: String(repeating: "很长的说明", count: 40))
    check(short < InfoBubble.maxTextWidth && short > 0, "a short note keeps its own width")
    // 折行后每行只差不到两个字就到最大宽度。
    check(long <= InfoBubble.maxTextWidth && long > InfoBubble.maxTextWidth - 2 * InfoBubble.fontSize, "a long note wraps at the maximum width")
  }

  @MainActor static func testSingleInstance() {
    let root = FileManager.default.temporaryDirectory.appendingPathComponent("msime-native-settings-\(UUID().uuidString)").path
    try! FileManager.default.createDirectory(atPath: root, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(atPath: root) }
    let center = NotificationCenter()
    var shown: [String?] = []
    guard case .primary(let instance) = NativeSettingsSingleInstance.claim(stateRoot: root, page: nil, center: center, onShow: { shown.append($0) }) else {
      return check(false, "the first window holds the lock")
    }
    let other = root + "-other"
    try! FileManager.default.createDirectory(atPath: other, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(atPath: other) }
    guard case .primary = NativeSettingsSingleInstance.claim(stateRoot: other, page: nil, center: center, onShow: { _ in }) else {
      return check(false, "another state root has its own window")
    }
    guard case .forwarded = NativeSettingsSingleInstance.claim(stateRoot: root, page: "punctuation", center: center, onShow: { _ in }) else {
      return check(false, "a second window on the same state root hands over")
    }
    RunLoop.main.run(until: Date().addingTimeInterval(0.1))
    check(shown == ["punctuation"], "the page reaches the open window")
    withExtendedLifetime(instance) {}
  }

  static func testRustTable() {
    check(BackendRustClient.nativeSettingsCall(.preferencesLoad, Data()) == .failure(NativeSettingsFailure(code: "rust_client_unavailable")),
          "no table means rust_client_unavailable")
    check(BackendRustClient.install(FakeRust.table()), "the fake table is accepted")
    FakeRust.answer { call in
      call.entry == "preferences_patch" ? FakeRust.failure("conflict") : FakeRust.ok(["entry": call.entry])
    }
    for (entry, name) in [(NativeSettingsEntry.preferencesLoad, "preferences_load"), (.settingsControls, "settings_controls"),
                          (.checkToggleHotkey, "check_toggle_hotkey")] {
      guard case .success(let data) = BackendRustClient.nativeSettingsCall(entry, Data(#"{"preferences_directory":"/synthetic"}"#.utf8)),
            let value = try? JSONSerialization.jsonObject(with: data) as? [String: String] else { return check(false, "\(name) answered") }
      check(value["entry"] == name, "\(name) goes to its own table entry")
    }
    check(BackendRustClient.nativeSettingsCall(.preferencesPatch, Data("{}".utf8)) == .failure(NativeSettingsFailure(code: "conflict")),
          "the Rust error code is kept")
    check(FakeRust.calls.map(\.entry) == ["preferences_load", "settings_controls", "check_toggle_hotkey", "preferences_patch"],
          "each call reached Rust once")
    // 录快捷键的试写在 Rust 通过之后再查系统占用；替身代替真实的系统快捷键表。
    let probe = BackendRustClient.systemShortcutConflict
    defer { BackendRustClient.systemShortcutConflict = probe }
    var probed: [String] = []
    BackendRustClient.systemShortcutConflict = { probed.append($0); return $0 == "Meta+Space" }
    func checked(_ answer: [String: Any]) -> [String: Any]? {
      FakeRust.answer { _ in FakeRust.ok(answer) }
      guard case .success(let data) = BackendRustClient.nativeSettingsCall(.checkToggleHotkey, Data("{}".utf8)) else { return nil }
      return try? JSONSerialization.jsonObject(with: data) as? [String: Any]
    }
    check(checked(["ok": true, "chord": "Meta+Space"])?["kind"] as? String == "system_conflict", "a system shortcut is refused")
    check(checked(["ok": true, "chord": "Ctrl+Alt+KeyV"])?["chord"] as? String == "Ctrl+Alt+KeyV", "a free chord passes through")
    check(checked(["ok": true, "chord": ""])?["chord"] as? String == "", "clearing is never probed")
    check(checked(["ok": false, "kind": "invalid"])?["kind"] as? String == "invalid", "a Rust rejection is not probed")
    check(probed == ["Meta+Space", "Ctrl+Alt+KeyV"], "only accepted, non-empty chords are probed")
  }
}
