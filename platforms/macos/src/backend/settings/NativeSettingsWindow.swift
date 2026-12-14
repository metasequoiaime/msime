import AppKit
import SwiftUI

/// `--native-settings` 独立进程里的原生设置窗口（shared/settings-ui）。同一个状态目录上第二次打开由 `NativeSettingsSingleInstance` 转给当前设置进程。
///
/// 读写都经 Rust 函数表的三个入口（`BackendRustClient` 的 `preferencesLoad`、`preferencesPatch`、`settingsControls`），写进 `preferences.json` 后，正在打字的输入法进程靠每秒一次的修订号检查接到改动。窗口在屏幕上时每秒查一次修订号，成为 key window 时立刻查一次，窗口被挡住或缩进程序坞时不查。
@MainActor
final class NativeSettingsWindowController: NSWindowController, NSWindowDelegate {
  static let windowIdentifier = NSUserInterfaceItemIdentifier("MSIMENativeSettings")

  let store: PreferenceDocumentStore
  let navigation: NativeSettingsNavigation
  private var occlusion: NSObjectProtocol?

  init(host: NativeSettingsHost, page: String?, call: @escaping NativeSettingsCall,
       openDictionaryCollections: @escaping @MainActor () -> Bool) {
    let store = PreferenceDocumentStore(host: host, call: call)
    self.store = store
    let webDAV = BackendRustClient.shared.map { client in
      NativeSettingsWebDAV(directory: host.stateRoot, call: { try await client.nativeSettingsWebDAVCall($0) })
    }
    navigation = NativeSettingsNavigation(
      requested: page, openDictionaryCollections: openDictionaryCollections, offersWebDAV: webDAV != nil
    )
    let webDAVPage = webDAV.map { AnyView(NativeSettingsWebDAVPage(service: $0, preferences: store)) }
    let hosting = NSHostingController(rootView: NativeSettingsRoot(store: store, navigation: navigation, webDAVPage: webDAVPage))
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
    Task { await store.reload() }
  }

  @available(*, unavailable)
  required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

  /// 打开 `page` 那一组并把窗口带到前面；单实例转来页名时也走这里。
  func present(page: String?) {
    navigation.open(page, controls: store.controls)
    if occlusion == nil, let window {
      occlusion = NotificationCenter.default.addObserver(forName: NSWindow.didChangeOcclusionStateNotification, object: window,
                                                         queue: .main) { [weak self] _ in
        MainActor.assumeIsolated { self?.updatePolling() }
      }
    }
    window?.deminiaturize(nil)
    showWindow(nil)
    presentBackendWindow(window)
    updatePolling()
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
