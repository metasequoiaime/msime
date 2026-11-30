import Foundation

/// The routes the app and the NSGo settings exchange (packages/ui/src/settings/settings-page-registry.ts, apps/settings-nsgo/internal/shell/router.go), apart from the SwiftUI types they stand for so the tests can hold them: `NSGoSettingsView.swift` maps them to SwiftUI pages and tabs.
enum NSGoRoutes {
  /// The route the app opens on when nothing asked for another.
  static let root = "settings"

  /// The syntax client-core's SurfaceRoute::parse accepts: at most 64 bytes of `[a-z0-9:-]`, a sub-route only after `settings`.
  static func isValid(_ route: String) -> Bool {
    let bytes = Array(route.utf8)
    guard !bytes.isEmpty, bytes.count <= 64,
          bytes.allSatisfy({ ($0 >= 0x61 && $0 <= 0x7a) || ($0 >= 0x30 && $0 <= 0x39) || $0 == 0x2d || $0 == 0x3a }) else { return false }
    let parts = route.split(separator: ":", omittingEmptySubsequences: false)
    switch parts.count {
    case 1: return true
    case 2: return parts[0] == "settings" && !parts[1].isEmpty
    default: return false
    }
  }

  /// Where a route `native.open_legacy` names leads in this app; nil for a route that is not valid. `home` is the 首页 tab's own root, so it opens the SwiftUI settings root like `settings`; so does a page the SwiftUI settings do not have (the desktop-only ones, Android's contacts and backup).
  static func legacyRoute(for route: String) -> NSGoLegacyRoute? {
    guard isValid(route) else { return nil }
    switch route {
    case "home", "settings": return .settingsRoot
    case "try-keyboard": return .tryKeyboard
    default: break
    }
    guard route.hasPrefix("settings:") else { return .settingsRoot }
    switch String(route.dropFirst("settings:".count)) {
    case "skin": return .settingsPage("skin")
    case "appearance": return .settingsPage("candidate")
    case "floating-toolbar": return .settingsPage("toolbar")
    case "input": return .settingsPage("input")
    case "expression": return .settingsPage("ai")
    case "phrases": return .settingsPage("phrases")
    case "dictionary": return .settingsPage("dictionary")
    case "plugins": return .settingsPage("plugins")
    case "screen-keyboard", "tablet", "key-layout-styles": return .settingsPage("layout")
    case "voice": return .settingsPage("voice")
    case "handwriting": return .settingsPage("handwriting")
    case "developer": return .settingsPage("developer")
    case "app-icon": return .appIcon
    case "vocabulary": return .vocabulary
    case "privacy", "usage-reporting": return .privacy
    case "help": return .help
    case "download": return .download
    case "blocked-authors": return .blockedAuthors
    case "ai", "mcp": return .aiService
    case "chat": return .chat
    case "typing-statistics": return .statisticsTab
    case "account", "devices": return .accountTab
    case "community": return .communityTab
    case "about": return .about
    case "feedback": return .feedback
    default: return .settingsRoot
    }
  }
}

/// What a legacy route opens: a SwiftUI page in a sheet over the tabs, another tab, or a page of the 我的 tab.
enum NSGoLegacyRoute: Equatable {
  case settingsRoot
  case tryKeyboard
  /// A `SettingsPage`, by its raw value.
  case settingsPage(String)
  case appIcon
  case vocabulary
  case privacy
  case help
  case download
  case blockedAuthors
  case aiService
  case chat
  case statisticsTab
  case accountTab
  case communityTab
  case about
  case feedback
}

/// Which route the NSGo settings get, and when. A route asked for before the app runs is kept and becomes the launch's `route`, read as the app starts rather than when its launch parameters start being gathered, so a deep link that arrives during that gather is not lost; once the app runs, a route goes to it as a `route` event.
struct NSGoRouting: Equatable {
  /// What `route(_:running:)` did with a route.
  enum Delivery: Equatable {
    /// Send it to the running app now.
    case send(String)
    /// Kept for the next launch.
    case kept
  }

  /// The latest route asked for while the app was not running.
  private(set) var pending: String?

  /// Takes a route; nil for one that is not valid, which changes nothing.
  mutating func route(_ route: String, running: Bool) -> Delivery? {
    guard NSGoRoutes.isValid(route) else { return nil }
    if running { return .send(route) }
    pending = route
    return .kept
  }

  /// The route a launch opens on, which the launch consumes: the latest one kept, else the root.
  mutating func launchRoute() -> String {
    defer { pending = nil }
    return pending ?? NSGoRoutes.root
  }
}
