#if os(macOS)
import AppKit
import SwiftUI

/// 快捷键录制行：标题（可带「?」）在左，录制框在右。点录制框后按下组合键即录入，按 Delete 清除绑定，按 Esc 放弃；录到的组合键交给 `record`，它返回的错误显示在行下面，直到下一次录制。
///
/// 录制期间用本进程的键盘事件监视器接住按键，不让它们落到别的控件或菜单快捷键上；离开录制、换页或关窗时监视器随之拆掉。`enabled` 为假时只禁用录制框，「?」照样能点开，规则与 `ToggleRow` 相同。
struct HotkeyRecorderRow: View {
  let title: String
  var info: String?
  var enabled = true
  /// 存着的规范写法；空串表示不绑定。
  let chord: String
  let record: @MainActor (HotkeyRecorderInput) async -> String?

  @State private var recording = false
  @State private var message: String?
  @State private var monitor: Any?

  var body: some View {
    VStack(alignment: .trailing, spacing: 4) {
      HStack(spacing: 8) {
        InfoTitle(title: title, info: info)
        Spacer(minLength: 12)
        Button(action: toggleRecording) {
          Text(recording ? HotkeyRecording.recordingTitle : chord.isEmpty ? HotkeyRecording.unboundTitle : HotkeyChord.display(chord))
            .frame(minWidth: 96)
        }
        .disabled(!enabled)
        .opacity(enabled ? 1 : 0.5)
        .accessibilityLabel(title)
        .accessibilityValue(chord.isEmpty ? HotkeyRecording.unboundTitle : chord)
        .accessibilityIdentifier("hotkeyRecorder")
      }
      if let message {
        Text(message).font(.callout).foregroundStyle(.red)
          .accessibilityIdentifier("hotkeyRecorder.error")
      }
    }
    .accessibilityElement(children: .contain)
    .onDisappear(perform: stopRecording)
  }

  private func toggleRecording() {
    if recording { stopRecording(); return }
    message = nil
    recording = true
    monitor = NSEvent.addLocalMonitorForEvents(matching: .keyDown) { event in
      handle(event)
      return nil
    }
  }

  private func stopRecording() {
    recording = false
    if let monitor { NSEvent.removeMonitor(monitor) }
    monitor = nil
  }

  private func handle(_ event: NSEvent) {
    guard recording else { return }
    let input = Self.input(for: event)
    stopRecording()
    Task { @MainActor in message = await record(input) }
  }

  /// 一次按键对应的录制输入：Esc 放弃，Delete 和向前删除清除，其余按 Ctrl、Alt、Shift、Meta 加规范主键名写成组合键。
  static func input(for event: NSEvent) -> HotkeyRecorderInput {
    switch event.keyCode {
    case 53: return .cancel
    case 51, 117: return .clear
    default: break
    }
    guard let key = HotkeyChord.keyName(keyCode: event.keyCode, character: event.characters(byApplyingModifiers: [])) else {
      return .unsupportedKey
    }
    let flags = event.modifierFlags
    return .chord(HotkeyChord.text(key: key, control: flags.contains(.control), option: flags.contains(.option),
                                   shift: flags.contains(.shift), command: flags.contains(.command)))
  }
}
#endif
