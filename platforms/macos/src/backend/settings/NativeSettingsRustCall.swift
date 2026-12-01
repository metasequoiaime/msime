import Foundation

extension BackendRustClient {
  /// 原生设置页的调用：各入口原样转给 Rust 函数表，失败码不变。
  static func nativeSettingsCall(_ entry: NativeSettingsEntry, _ request: Data) -> Result<Data, NativeSettingsFailure> {
    guard let client = BackendRustClient.shared else { return .failure(NativeSettingsFailure(code: Failure.unavailable.code)) }
    let target: Entry
    switch entry {
    case .preferencesLoad: target = .preferencesLoad
    case .preferencesPatch: target = .preferencesPatch
    case .settingsControls: target = .settingsControls
    case .checkToggleHotkey: target = .checkToggleHotkey
    }
    return client.callBlocking(target, request).mapError { NativeSettingsFailure(code: $0.code) }
  }
}
