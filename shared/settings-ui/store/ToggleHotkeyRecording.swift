import Foundation

/// `msime_client_check_toggle_hotkey` 的回答：`{"ok":true,"chord":规范写法}`（空串表示不绑定），或 `{"ok":false,"kind":"invalid"|"conflict","owner"?}`。
enum ToggleHotkeyCheck: Equatable, Sendable {
  case accepted(String)
  case conflict(owner: String?)
  case invalid
  /// 入口本身失败，例如宿主没交来函数表（`rust_client_unavailable`）。
  case failed(String)

  static func decode(_ data: Data) -> ToggleHotkeyCheck {
    guard let object = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any],
          let ok = object["ok"] as? Bool else { return .failed(NativeSettingsFailure.invalidResponse.code) }
    if ok {
      guard let chord = object["chord"] as? String else { return .failed(NativeSettingsFailure.invalidResponse.code) }
      return .accepted(chord)
    }
    return object["kind"] as? String == "conflict" ? .conflict(owner: object["owner"] as? String) : .invalid
  }
}

/// 快捷键录制框收到的一次输入。
enum HotkeyRecorderInput: Equatable, Sendable {
  /// Esc：放弃这次录制，绑定不变。
  case cancel
  /// Delete：清除绑定。
  case clear
  /// 按下的组合键，已经写成规范写法。
  case chord(String)
  /// 按下的主键不在共享契约的主键表里（方向键、小键盘等）。
  case unsupportedKey
}

/// 录快捷键的规则，与 Windows 设置页同一套措辞：先经 Rust 试写，通过后才写进文档。
enum HotkeyRecording {
  static let conflictMessage = "与现有快捷键冲突，请换一个组合键"
  static let invalidMessage = "无法识别的组合键"
  static let unboundTitle = "未绑定"
  static let recordingTitle = "按下组合键…"

  /// 处理一次输入，返回要显示的错误；nil 表示已经写进文档或这次输入不需要写。清除和不绑定都删掉 `path`（共享偏好在不绑定时不写这个键）。
  @MainActor static func apply(_ input: HotkeyRecorderInput, field: String, path: String,
                               store: PreferenceDocumentStore) async -> String? {
    let chord: String
    switch input {
    case .cancel: return nil
    case .unsupportedKey: return invalidMessage
    case .clear: chord = ""
    case .chord(let recorded): chord = recorded
    }
    switch await store.checkToggleHotkey(field: field, chord: chord) {
    case .accepted(let normalized):
      let saved = await store.write(path, normalized.isEmpty ? nil : normalized).value
      return saved ? nil : NativeSettingsSaveFailure.message
    case .conflict: return conflictMessage
    case .invalid: return invalidMessage
    case .failed(let code): return "\(invalidMessage)（\(code)）"
    }
  }
}
