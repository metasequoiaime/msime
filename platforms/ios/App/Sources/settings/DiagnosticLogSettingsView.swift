import SwiftUI

/// The switch and the file of the keyboard's diagnostic log (see DiagnosticLog), the page Linux and macOS keep on their About pages.
///
/// The switch is `diagnostic_log.server` in the shared document, so it syncs with the desktop hosts; the Windows-only `diagnostic_log.tsf` is left as stored. The keyboard picks the change up the next time it appears. iPad has the room to show the end of the log beside the switch; the phone opens it on a page of its own.
struct DiagnosticLogSettingsView: View {
  @Environment(\.horizontalSizeClass) private var sizeClass
  @State private var enabled = false
  @State private var text = ""
  @State private var size = 0
  @State private var saveFailed = false
  @State private var confirmsClear = false
  @State private var sharing: DiagnosticShareFile?

  private var file: URL? { DiagnosticLog.url(in: MetasequoiaInputSessionBridge.sharedStateDirectory) }

  var body: some View {
    Form {
      Section {
        Toggle(isOn: logBinding) {
          SettingsOptionLabel(title: "记录键盘诊断日志", info: "键盘出现、收起、设置应用和出错的时间")
        }.accessibilityIdentifier("diagnosticLogEnabled")
      } footer: {
        Text(saveFailed
          ? SettingsSaveFailure.message
          : "只记录事件名称和键盘占用的内存，不记录按键、输入的文字、候选、账号或服务响应。日志保存在本机，超过 1 MB 时保留一份旧日志。键盘需要开启“完全访问”才能写入；下次弹出键盘时生效。")
      }
      .designRow()
      Section {
        LabeledContent("大小", value: ByteCountFormatter.string(fromByteCount: Int64(size), countStyle: .file))
        if let file, size > 0 {
          Button { share(file) } label: { Label("分享日志", systemImage: "square.and.arrow.up") }
            .accessibilityIdentifier("diagnosticLogShare")
          if sizeClass != .regular {
            NavigationLink("查看日志") {
              logText.designCanvasBackground()
                .navigationTitle("诊断日志").navigationBarTitleDisplayMode(.inline)
            }
              .accessibilityIdentifier("diagnosticLogView")
          }
          SettingsActionRow(title: "清空日志", symbol: "trash.fill", destructive: true) { confirmsClear = true }
            .accessibilityIdentifier("diagnosticLogClear")
        }
      } header: {
        DesignSectionHeader(subject: "日志", info: "反馈键盘问题时，可以把日志分享给我们。") { SettingsGroupHeader(title: "日志") }
      }
      .designRow()
      if sizeClass == .regular, size > 0 {
        Section {
          logText.frame(minHeight: 240)
        } header: {
          SettingsGroupHeader(title: "最近记录")
        }
        .designRow()
      }
    }
    .designPage()
    .navigationTitle("诊断日志").navigationBarTitleDisplayMode(.inline)
    .confirmationDialog("清空诊断日志？", isPresented: $confirmsClear, titleVisibility: .visible) {
      Button("清空", role: .destructive, action: clear)
    }
    .sheet(item: $sharing) { file in
      DiagnosticShareSheet(url: file.url) { _ in sharing = nil }
        .onDisappear { try? FileManager.default.removeItem(at: file.url.deletingLastPathComponent()) }
        .presentationDetents([.medium, .large])
    }
    .reloadOnAppearAndActive(reload)
  }

  private var logText: some View {
    ScrollView {
      Text(text).font(.caption.monospaced()).textSelection(.enabled)
        .frame(maxWidth: .infinity, alignment: .leading).padding(.vertical, 4)
    }.defaultScrollAnchor(.bottom)
  }

  private var logBinding: Binding<Bool> {
    SharedPreferenceBinding.nested("diagnostic_log", key: "server", state: $enabled) { saved in
      saveFailed = !saved
      if !saved { reload() }
    }
  }

  /// Shares a copy taken now rather than the live file the keyboard keeps appending to and rotating (see `DiagnosticLog.snapshot`), from a sheet like the diagnostic bundle on 开发者选项 (#11852).
  private func share(_ file: URL) {
    guard sharing == nil else { return }
    guard let copy = try? DiagnosticLog.snapshot(from: file, into: FileManager.default.temporaryDirectory) else {
      reload()
      ToastCenter.shared.show("读取日志失败，请重试")
      return
    }
    sharing = DiagnosticShareFile(url: copy)
  }

  private func clear() {
    guard let file else { return }
    try? FileManager.default.removeItem(at: file)
    try? FileManager.default.removeItem(at: file.appendingPathExtension("1"))
    reload()
  }

  private func reload() {
    enabled = DiagnosticLog.isEnabled(in: MetasequoiaInputSessionBridge.loadSharedPreferences())
    guard let file, let result = try? DiagnosticLog.readTail(from: file, maximumBytes: 32 * 1024) else { text = ""; size = 0; return }
    size = result.size
    // The end of the log is what a report needs; drawing a whole megabyte in one Text would stall the page.
    text = String(decoding: result.data, as: UTF8.self)
  }
}
