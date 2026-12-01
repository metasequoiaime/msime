// 「输入」组的五笔「自造词位置」（#11863）：文档值怎么读写、选回默认时删键、这一行和「输入」组只按 Rust 的 `offered` 出现。由 NativeSettingsUITest 的入口调用；偏好全是合成值，Rust 是按 msime_client.h 回答的闭包。
import Foundation

private func check(_ condition: @autoclosure () -> Bool, _ message: String, line: UInt = #line) {
  if !condition() {
    FileHandle.standardError.write(Data("NativeSettingsWubiPlacementTest:\(line): \(message)\n".utf8))
    exit(1)
  }
}

/// 一份偏好文档：补丁按修订号比较，null 删除键；`wubi_phrase_placement` 只认 `bottom` / `top`，与 `WubiPhrasePlacement::parse` 相同。
private final class PlacementDocument: @unchecked Sendable {
  private let lock = NSLock()
  private var revision: UInt64 = 7
  private var preferences: [String: Any]
  private var patches: [[String: Any]] = []
  var offered: Bool

  init(preferences: [String: Any] = ["learning": true], offered: Bool = true) {
    self.preferences = preferences
    self.offered = offered
  }

  var stored: [String: Any] { lock.lock(); defer { lock.unlock() }; return preferences }
  var sentPatches: [[String: Any]] { lock.lock(); defer { lock.unlock() }; return patches }

  func respond(_ entry: NativeSettingsEntry, _ body: Data) -> Result<Data, NativeSettingsFailure> {
    lock.lock(); defer { lock.unlock() }
    let request = (try? JSONSerialization.jsonObject(with: body)) as? [String: Any] ?? [:]
    switch entry {
    case .preferencesLoad:
      return .success(snapshot())
    case .preferencesPatch:
      guard (request["expected_revision"] as? NSNumber)?.uint64Value == revision else { return .failure(NativeSettingsFailure(code: "conflict")) }
      let patch = request["patch"] as? [String: Any] ?? [:]
      patches.append(patch)
      var next = preferences
      for (key, value) in patch {
        if value is NSNull { next.removeValue(forKey: key) } else { next[key] = value }
      }
      if let placement = next["wubi_phrase_placement"], !["bottom", "top"].contains(placement as? String ?? "") {
        return .failure(NativeSettingsFailure(code: "invalid wubi_phrase_placement"))
      }
      preferences = next
      revision += 1
      return .success(snapshot())
    case .settingsControls:
      return .success(try! JSONSerialization.data(withJSONObject: [
        "revision": revision,
        "controls": [["key": "wubi_phrase_placement", "offered": offered, "enabled": offered]],
        "preserve_english_keys": [] as [Any],
      ]))
    case .checkToggleHotkey:
      return .failure(NativeSettingsFailure(code: "rust_client_unavailable"))
    }
  }

  private func snapshot() -> Data {
    try! JSONSerialization.data(withJSONObject: ["format_version": 1, "revision": revision, "preferences": preferences])
  }
}

enum NativeSettingsWubiPlacementTest {
  @MainActor static func run() async {
    testDocumentValues()
    await testWritingDeletesTheDefault()
    testPages()
  }

  static func testDocumentValues() {
    check(WubiPhrasePlacement.allCases == [.bottom, .top], "after same-code words is listed first, as on iOS and Windows")
    check(WubiPhrasePlacement.bottom.title == "同码词后" && WubiPhrasePlacement.top.title == "同码词前", "the option titles match iOS")
    check(WubiPhrasePlacement(documentValue: nil) == .bottom, "a missing key reads as the default")
    check(WubiPhrasePlacement(documentValue: "top") == .top && WubiPhrasePlacement(documentValue: "bottom") == .bottom, "both stored values read back")
    check(WubiPhrasePlacement(documentValue: "middle") == .bottom && WubiPhrasePlacement(documentValue: 1) == .bottom,
          "an unknown value reads as the default, like the shared preferences")
    check(WubiPhrasePlacement.top.documentValue == "top", "before same-code words is written as top")
    check(WubiPhrasePlacement.bottom.documentValue == nil, "the default is not written")
    check(SettingsKey.wubiPhrasePlacement == "wubi_phrase_placement", "the key matches controls.rs")
  }

  @MainActor static func testWritingDeletesTheDefault() async {
    let document = PlacementDocument()
    let settings = PreferenceDocumentStore(host: NativeSettingsHost(stateRoot: "/synthetic/state", platform: "macos", enabledInputModes: ["wubi"]),
                                           call: { document.respond($0, $1) })
    await settings.reload()
    check(settings.controls?.offers(SettingsKey.wubiPhrasePlacement) == true, "the row is offered by Rust")
    check(WubiPhrasePlacement(documentValue: settings.value(SettingsKey.wubiPhrasePlacement)) == .bottom, "a fresh document shows after same-code words")

    let top = await settings.write(SettingsKey.wubiPhrasePlacement, WubiPhrasePlacement.top.documentValue).value
    check(top && document.stored["wubi_phrase_placement"] as? String == "top", "before same-code words is saved")
    check(document.sentPatches.last?["wubi_phrase_placement"] as? String == "top", "the patch carries only this key")
    check(document.sentPatches.last?.count == 1, "the patch touches no other key")
    check(WubiPhrasePlacement(documentValue: settings.value(SettingsKey.wubiPhrasePlacement)) == .top, "the page shows what was written")

    let bottom = await settings.write(SettingsKey.wubiPhrasePlacement, WubiPhrasePlacement.bottom.documentValue).value
    check(bottom && document.sentPatches.last?["wubi_phrase_placement"] is NSNull, "choosing after same-code words sends null")
    check(document.stored["wubi_phrase_placement"] == nil, "choosing after same-code words deletes the key")
    check(document.stored["learning"] as? Bool == true, "the other keys are kept")
    check(WubiPhrasePlacement(documentValue: settings.value(SettingsKey.wubiPhrasePlacement)) == .bottom && settings.saveFailure == nil,
          "the page shows the default again")
  }

  static func testPages() {
    func controls(wubi: Bool, punctuation: Bool) -> SettingsControls {
      SettingsControls.decode(try! JSONSerialization.data(withJSONObject: [
        "revision": 1,
        "controls": [
          ["key": "wubi_phrase_placement", "offered": wubi, "enabled": wubi],
          ["key": "preserve_english_punctuation", "offered": punctuation, "enabled": punctuation],
        ],
        "preserve_english_keys": [] as [Any],
      ]))!
    }
    check(NativeSettingsPage.available(in: controls(wubi: true, punctuation: true)) == [.input, .punctuation], "the input group comes before punctuation")
    check(NativeSettingsPage.available(in: controls(wubi: false, punctuation: true)) == [.punctuation],
          "without the wubi row (no wubi mode, or learning off) the input group is not listed")
    check(NativeSettingsPage.available(in: controls(wubi: true, punctuation: false)) == [.input], "the wubi row alone lists the input group")
    check(NativeSettingsPage.resolve("input", in: controls(wubi: true, punctuation: true)) == .input, "the input page opens by name")
    check(NativeSettingsPage.resolve("input", in: controls(wubi: false, punctuation: true)) == .punctuation,
          "asking for the input page without its row opens the first group")
  }
}
