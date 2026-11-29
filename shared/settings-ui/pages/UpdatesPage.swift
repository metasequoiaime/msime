import SwiftUI

/// 「更新」组。现在只有「自动下载更新」（#11681）：打开时写 `update_auto_download: true`，关上时删掉这个键（关闭是出厂值，Rust 也不把它写进文档）。
///
/// 真正检查和下载的是设置应用（`app.msime.macos`）的 Sparkle：它的设置窗口主实例由偏好监视读到这个键后交给 Sparkle，窗口关上进程就退出（`apps/desktop/src-tauri/src/update_check.rs` 的 `sync_macos_background_updates`）。所以「?」写明只在那个窗口开着时生效，这个原生窗口自己不检查更新。
struct UpdatesPage: View {
  @ObservedObject var store: PreferenceDocumentStore
  let controls: SettingsControls

  static let autoDownloadTitle = "自动下载更新"
  static let autoDownloadInfo = "打开后，每天按「关于」页选的更新通道检查一次新版本，在后台下载好再提示你安装；安装仍要你确认并输入管理员密码。只在输入菜单「设置…」打开的设置窗口开着时生效，关上那个窗口就不再检查。"

  var body: some View {
    Form {
      if let control = controls.control(SettingsKey.updateAutoDownload), control.offered {
        Section {
          ToggleRow(title: Self.autoDownloadTitle, info: Self.autoDownloadInfo, enabled: control.enabled, isOn: autoDownload)
            .accessibilityIdentifier("updateAutoDownload")
        }
      }
      if let failure = store.saveFailure {
        Section { Text(failure).foregroundStyle(.red) }
      }
    }
    .formStyle(.grouped)
  }

  var autoDownload: Binding<Bool> {
    Binding(get: { store.value(SettingsKey.updateAutoDownload) as? Bool == true }, set: { on in
      store.write(SettingsKey.updateAutoDownload, on ? true : nil)
    })
  }
}
