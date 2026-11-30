import SwiftUI

/// 键盘发来的深链接落到哪里。键盘会打开 `<scheme>://settings[/<page>]`、`<scheme>://feedback`、`<scheme>://about`、`<scheme>://voice` 和 `<scheme>://voice-session`（scheme 为 `MSIMEAppEdition.urlScheme`）；各 tab 视图观察发布出来的路由并推入页面，所以应用已在运行时打开的链接和冷启动落到同一个页面。
final class SettingsRouter: ObservableObject {
  /// 我的 tab 从链接或键盘菜单推入的页面。
  enum AccountRoute: String, Hashable, Identifiable {
    case feedback, about, appTheme

    var id: Self { self }
  }

  /// 待打开的设置页请求；当前设置栈挂载后消费，栈自己的目的地绑定不回写请求。
  @Published var settingsPage: SettingsPage?
  @Published var accountRoute: AccountRoute?

  /// 键盘菜单使用的、不是页面 id 的路径名。
  private static let settingsAliases: [String: SettingsPage] = [
    "lexicon": .dictionary,
    "typing": .input,
  ]

  /// `<scheme>://settings/<page>` 指名的设置页；不是设置链接、没带页面或页面名认不出时返回 nil。
  static func settingsPage(in url: URL) -> SettingsPage? {
    guard url.host == "settings", let name = url.pathComponents.first(where: { $0 != "/" })?.lowercased() else { return nil }
    return SettingsPage(rawValue: name) ?? settingsAliases[name]
  }

  /// 路由一个链接并返回它所属的 tab；本应用不认识的 host 返回 nil。`voice` 和 `voice-session` 返回设置 tab，调用方继续为它们弹出录音页或语音会话页。
  ///
  /// The NSGo settings, when they are on (`NSGoHost`), take settings links in place of the SwiftUI stack: the page goes to them as a `route` event, or into their launch while they start.
  @MainActor
  func handle(_ url: URL) -> AppNavigation.Tab? {
    switch url.host {
    case "settings":
      let page = Self.settingsPage(in: url)
      if NSGoHost.shared.isEnabled && NSGoHost.shared.phase != .closed {
        NSGoHost.shared.route(NSGoRoutes.route(for: page))
      } else if let page {
        settingsPage = page
      }
      return .settings
    case "feedback":
      accountRoute = .feedback
      return .account
    case "about":
      accountRoute = .about
      return .account
    case "voice", "voice-session":
      return .settings
    default:
      return nil
    }
  }
}
