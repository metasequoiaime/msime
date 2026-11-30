import SwiftUI
import UIKit

/// The 首页 tab's root while the NSGo settings are on: the app's one `NSGoView`, which `NSGoHost` owns, filling the tab under the status bar and the tab bar (the app draws its own navigation bar and reads the safe area itself). It starts the app as the tab first appears and shows a spinner while the launch parameters are gathered.
struct NSGoSettingsView: View {
  @ObservedObject var host: NSGoHost

  var body: some View {
    Group {
      if host.phase == .running {
        NSGoContainer(host: host).ignoresSafeArea()
      } else {
        ProgressView()
          .frame(maxWidth: .infinity, maxHeight: .infinity)
          .designCanvasBackground()
      }
    }
    .accessibilityIdentifier("nsgoSettings")
    .onAppear { host.activate() }
  }
}

/// Borrows the host's view for as long as SwiftUI keeps this container; a container made later takes it over without restarting the app.
private struct NSGoContainer: UIViewRepresentable {
  let host: NSGoHost

  func makeUIView(context: Context) -> UIView {
    let container = UIView()
    container.backgroundColor = .clear
    host.attach(to: container)
    return container
  }

  func updateUIView(_ container: UIView, context: Context) {
    host.attachIfDetached(to: container)
  }
}

/// Where a route the NSGo settings hand back (`native.open_legacy`) leads in this app: a SwiftUI page in a sheet over the tabs, another tab, or a page of the 我的 tab.
enum NSGoLegacyTarget: Equatable {
  case sheet(NSGoLegacyPage)
  case tab(AppNavigation.Tab)
  case account(SettingsRouter.AccountRoute)
}

/// The SwiftUI pages a legacy route opens in a sheet.
enum NSGoLegacyPage: Hashable, Identifiable {
  /// The SwiftUI settings root (`home`, `settings`, or a page this app has no SwiftUI page for).
  case settingsRoot
  case tryKeyboard
  case page(SettingsPage)
  case appIcon
  case vocabulary
  case privacy
  case help
  case download
  case blockedAuthors
  case aiService
  case chat

  var id: Self { self }

  @ViewBuilder var content: some View {
    switch self {
    case .settingsRoot: SettingsView()
    case .tryKeyboard: KeyboardTryoutView(title: "试用键盘", focusOnAppear: true)
    case .page(let page): page.destination()
    case .appIcon: AppIconSettingsView()
    case .vocabulary: VocabularyReviewSettingsView()
    case .privacy: PrivacySettingsView()
    case .help: HelpView()
    case .download: DesktopDownloadView()
    case .blockedAuthors: CommunityBlockedAuthorsView()
    case .aiService: ServiceSettingsView(kind: .ai)
    case .chat: KeyboardTryoutView(title: "AI 对话", focusOnAppear: true)
    }
  }
}

/// The legacy page in its sheet, with its own navigation stack and 完成.
struct NSGoLegacySheet: View {
  let page: NSGoLegacyPage
  let done: () -> Void

  var body: some View {
    NavigationStack {
      page.content
        .toolbar {
          ToolbarItem(placement: .confirmationAction) {
            Button("完成", action: done).accessibilityIdentifier("nsgoLegacyDone")
          }
        }
    }
    .tint(MetasequoiaTheme.accent)
  }
}

/// The SwiftUI side of the routes (`NSGoRoutes`): the NSGo route of each SwiftUI settings page and the SwiftUI page or tab of each legacy route.
extension NSGoRoutes {
  /// The NSGo route of a deep-linked SwiftUI settings page, `settings` for the settings root.
  static func route(for page: SettingsPage?) -> String {
    guard let page else { return root }
    let id: String
    switch page {
    case .skin: id = "skin"
    case .candidate: id = "appearance"
    case .toolbar: id = "floating-toolbar"
    case .input: id = "input"
    case .ai: id = "expression"
    case .phrases: id = "phrases"
    case .dictionary: id = "dictionary"
    case .plugins: id = "plugins"
    case .layout: id = "screen-keyboard"
    case .voice: id = "voice"
    case .handwriting: id = "handwriting"
    case .developer: id = "developer"
    }
    return "settings:" + id
  }

  /// Where a legacy route leads in this app; nil for a route that is not valid (`legacyRoute(for:)`).
  static func legacyTarget(for route: String) -> NSGoLegacyTarget? {
    guard let legacy = legacyRoute(for: route) else { return nil }
    switch legacy {
    case .settingsRoot: return .sheet(.settingsRoot)
    case .tryKeyboard: return .sheet(.tryKeyboard)
    case .settingsPage(let raw): return .sheet(SettingsPage(rawValue: raw).map(NSGoLegacyPage.page) ?? .settingsRoot)
    case .appIcon: return .sheet(.appIcon)
    case .vocabulary: return .sheet(.vocabulary)
    case .privacy: return .sheet(.privacy)
    case .help: return .sheet(.help)
    case .download: return .sheet(.download)
    case .blockedAuthors: return .sheet(.blockedAuthors)
    case .aiService: return .sheet(.aiService)
    case .chat: return .sheet(.chat)
    case .statisticsTab: return .tab(.statistics)
    case .accountTab: return .tab(.account)
    case .communityTab: return .tab(.community)
    case .about: return .account(.about)
    case .feedback: return .account(.feedback)
    }
  }
}
