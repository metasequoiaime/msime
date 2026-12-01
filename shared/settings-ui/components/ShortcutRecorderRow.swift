import SwiftUI
#if os(macOS)
import AppKit

/// 录快捷键的一行：标题（带「?」）在左，显示当前组合键的按钮在右。点按钮开始录，按下组合键后交给 `record` 试写并保存；Esc 取消、保留原来的绑定，Delete 清除绑定。试写不通过时按钮下面显示原因，原来的绑定不变。
///
/// 录键时用本窗口的按键监视器吞掉按下的键，不经过文本框，也不触发菜单快捷键。
struct ShortcutRecorderRow: View {
  let title: String
  var info: String?
  /// 文档里存着的规范写法，空串是没有绑定。
  let chord: String
  /// 试写并保存 `chord`（空串是清除），回答不通过的原因；通过时回 nil。
  let record: (String) async -> String?

  @State private var recording = false
  @State private var busy = false
  @State private var failure: String?
  @State private var monitor: Any?

  var body: some View {
    VStack(alignment: .trailing, spacing: 4) {
      HStack(spacing: 8) {
        HStack(spacing: 4) {
          Text(title)
          if let info { InfoTip(text: info, subject: title) }
        }
        Spacer(minLength: 12)
        Button(action: toggleRecording) {
          Text(buttonTitle)
            .monospacedDigit()
            .frame(minWidth: 96)
        }
        .disabled(busy)
        .accessibilityLabel(title)
        .accessibilityValue(buttonTitle)
        .accessibilityIdentifier("shortcutRecorder")
      }
      if let failure {
        Text(failure)
          .font(.callout)
          .foregroundStyle(.red)
          .accessibilityIdentifier("shortcutRecorder.failure")
      }
    }
    .onDisappear(perform: stopRecording)
  }

  private var buttonTitle: String {
    if recording { return "按下组合键…" }
    return ShortcutChord.display(chord) ?? "未设置"
  }

  private func toggleRecording() {
    if recording { stopRecording(); return }
    failure = nil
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
    // Esc 取消，Delete 和向前删除清除绑定。
    if event.keyCode == 53 { stopRecording(); return }
    let text: String
    if event.keyCode == 51 || event.keyCode == 117 {
      text = ""
    } else {
      let flags = event.modifierFlags
      let character = event.characters(byApplyingModifiers: [])
      guard let key = ShortcutChord.keyName(keyCode: event.keyCode, character: character) else { NSSound.beep(); return }
      text = ShortcutChord.text(key: key, control: flags.contains(.control), option: flags.contains(.option),
                                shift: flags.contains(.shift), command: flags.contains(.command))
    }
    stopRecording()
    busy = true
    Task { @MainActor in
      failure = await record(text)
      busy = false
    }
  }
}
#endif
