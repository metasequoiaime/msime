import Foundation

extension BackendRustClient {
  func nativeSettingsWebDAVCall(_ request: Data) async throws -> Data {
    do {
      return try await call(.settingsSync, request)
    } catch let failure as Failure {
      throw NativeSettingsFailure(code: failure.code)
    }
  }

  /// 查系统和其他应用占用的组合键；测试换成替身，不碰真实的系统快捷键表。
  nonisolated(unsafe) static var systemShortcutConflict: (String) -> Bool = MacSystemShortcutProbe.conflicts

  /// 原生设置页的调用：入口原样转给 Rust 函数表，失败码不变。录快捷键的试写在 Rust 通过之后再查系统快捷键和其他应用注册的全局快捷键，占用时回 `system_conflict`（#11677）。
  static func nativeSettingsCall(_ entry: NativeSettingsEntry, _ request: Data) -> Result<Data, NativeSettingsFailure> {
    guard let client = BackendRustClient.shared else { return .failure(NativeSettingsFailure(code: Failure.unavailable.code)) }
    let target: Entry
    switch entry {
    case .preferencesLoad: target = .preferencesLoad
    case .preferencesPatch: target = .preferencesPatch
    case .settingsControls: target = .settingsControls
    case .checkToggleHotkey: target = .checkToggleHotkey
    }
    let result = client.callBlocking(target, request).mapError { NativeSettingsFailure(code: $0.code) }
    guard entry == .checkToggleHotkey, case .success(let data) = result,
          let value = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any],
          value["ok"] as? Bool == true, let chord = value["chord"] as? String, !chord.isEmpty,
          systemShortcutConflict(chord),
          let rejected = try? JSONSerialization.data(withJSONObject: ["ok": false, "kind": "system_conflict"]) else { return result }
    return .success(rejected)
  }
}
