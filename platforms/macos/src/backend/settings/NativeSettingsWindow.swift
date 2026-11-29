import AppKit
import SwiftUI

/// `--native-settings` 独立进程里的原生设置窗口（shared/settings-ui）。窗口关上时 `input_method_main.mm` 让进程退出，所以一个进程只开这一个窗口；同一个状态目录上第二次打开由 `NativeSettingsSingleInstance` 转给已经开着的窗口。
///
/// 读写都经 Rust 函数表的三个入口（`BackendRustClient` 的 `preferencesLoad`、`preferencesPatch`、`settingsControls`），写进 `preferences.json` 后，正在打字的输入法进程靠每秒一次的修订号检查接到改动。窗口在屏幕上时每秒查一次修订号，成为 key window 时立刻查一次，窗口被挡住或缩进程序坞时不查。
@MainActor
final class NativeSettingsWindowController: NSWindowController, NSWindowDelegate {
  static let windowIdentifier = NSUserInterfaceItemIdentifier("MSIMENativeSettings")

  let store: PreferenceDocumentStore
  let navigation: NativeSettingsNavigation
  private var occlusion: NSObjectProtocol?

  init(host: NativeSettingsHost, page: String?, call: @escaping NativeSettingsCall) {
    store = PreferenceDocumentStore(host: host, call: call)
    navigation = NativeSettingsNavigation(requested: page)
    let hosting = NSHostingController(rootView: NativeSettingsRoot(store: store, navigation: navigation))
    let window = NSWindow(contentViewController: hosting)
    window.identifier = Self.windowIdentifier
    window.title = "更多设置"
    window.styleMask = [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView]
    window.setContentSize(NSSize(width: 680, height: 560))
    window.contentMinSize = NSSize(width: 560, height: 400)
    window.isReleasedWhenClosed = false
    super.init(window: window)
    window.delegate = self
    window.center()
    occlusion = NotificationCenter.default.addObserver(forName: NSWindow.didChangeOcclusionStateNotification, object: window,
                                                       queue: .main) { [weak self] _ in
      MainActor.assumeIsolated { self?.updatePolling() }
    }
    Task { await store.reload() }
  }

  @available(*, unavailable)
  required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

  /// 打开 `page` 那一组并把窗口带到前面；单实例转来页名时也走这里。
  func present(page: String?) {
    navigation.open(page, controls: store.controls)
    window?.deminiaturize(nil)
    showWindow(nil)
    presentBackendWindow(window)
  }

  func windowDidBecomeKey(_ notification: Notification) {
    Task { await store.refreshIfChanged() }
  }

  func windowWillClose(_ notification: Notification) {
    store.setPolling(false)
    if let occlusion { NotificationCenter.default.removeObserver(occlusion) }
    occlusion = nil
  }

  private func updatePolling() {
    guard let window else { return }
    store.setPolling(window.isVisible && window.occlusionState.contains(.visible))
  }
}
