import SwiftUI

/// 原生设置窗口的分组，侧栏按声明顺序列出。偏好行由 Rust 的 `offered` 决定，词库页由宿主提供的打开操作决定。
enum NativeSettingsPage: String, CaseIterable, Identifiable, Hashable {
  case input
  case keys
  case punctuation
  case dictionary
  case updates

  var id: String { rawValue }

  var title: String {
    switch self {
    case .input: return "输入"
    case .keys: return "按键"
    case .punctuation: return "标点"
    case .dictionary: return "词库"
    case .updates: return "更新"
    }
  }

  var symbol: String {
    switch self {
    case .input: return "character.cursor.ibeam"
    case .keys: return "keyboard"
    case .punctuation: return "quote.opening"
    case .dictionary: return "books.vertical"
    case .updates: return "arrow.down.circle"
    }
  }

  var keys: [String] {
    switch self {
    case .input: return [SettingsKey.componentFilterBacktick, SettingsKey.wubiPhrasePlacement]
    case .keys:
      return [SettingsKey.shiftTapUppercaseEnglish, SettingsKey.symbolPanelLeftOptionHold, SettingsKey.addSelectedWord, SettingsKey.openCloudClipboard]
    case .punctuation: return [SettingsKey.preserveEnglishPunctuation]
    case .dictionary: return []
    case .updates: return [SettingsKey.updateAutoDownload]
    }
  }

  /// 本机这份偏好下要列出的分组，按固定顺序。
  static func available(in controls: SettingsControls, includesDictionary: Bool = false) -> [NativeSettingsPage] {
    allCases.filter { page in
      page == .dictionary ? includesDictionary : page.keys.contains(where: controls.offers)
    }
  }

  /// `--native-settings=<page>` 里的页名；不认识的页名和空名打开第一个可用的分组。
  static func resolve(_ identifier: String?, in controls: SettingsControls, includesDictionary: Bool = false) -> NativeSettingsPage? {
    let pages = available(in: controls, includesDictionary: includesDictionary)
    if let identifier, let page = NativeSettingsPage(rawValue: identifier), pages.contains(page) { return page }
    return pages.first
  }
}

/// 窗口当前在哪一组。`--native-settings=<page>` 和单实例转来的页名先记下，等规则读出来后再落到可用的分组上。
@MainActor
final class NativeSettingsNavigation: ObservableObject {
  @Published var selection: NativeSettingsPage?
  private var requested: String?
  private var hasRequest: Bool

  let openDictionaryCollections: (@MainActor () -> Bool)?

  init(requested: String?, openDictionaryCollections: (@MainActor () -> Bool)? = nil) {
    self.openDictionaryCollections = openDictionaryCollections
    self.requested = requested
    hasRequest = true
  }

  func availablePages(in controls: SettingsControls) -> [NativeSettingsPage] {
    NativeSettingsPage.available(in: controls, includesDictionary: openDictionaryCollections != nil)
  }

  /// 打开 `page` 那一组；规则还没读出来时等 `settle(with:)`。
  func open(_ page: String?, controls: SettingsControls?) {
    requested = page
    hasRequest = true
    settle(with: controls)
  }

  /// 规则读出来或变了以后调用：有待打开的页名就落到它上面，否则当前分组不再可用时换到第一个。
  func settle(with controls: SettingsControls?) {
    guard let controls else { return }
    let pages = availablePages(in: controls)
    if hasRequest {
      selection = NativeSettingsPage.resolve(requested, in: controls, includesDictionary: openDictionaryCollections != nil)
      requested = nil
      hasRequest = false
    } else if let current = selection, pages.contains(current) {
      return
    } else {
      selection = pages.first
    }
  }
}

struct NativeSettingsRoot: View {
  @ObservedObject var store: PreferenceDocumentStore
  @ObservedObject var navigation: NativeSettingsNavigation

  var body: some View {
    NavigationSplitView {
      List(pages, selection: $navigation.selection) { page in
        Label(page.title, systemImage: page.symbol).tag(page)
      }
      .navigationSplitViewColumnWidth(min: 150, ideal: 170, max: 220)
    } detail: {
      detail
    }
    // `$controls` 在赋值之前发出新值，所以用收到的值，不回头读 `store.controls`。
    .onReceive(store.$controls) { navigation.settle(with: $0) }
  }

  private var pages: [NativeSettingsPage] {
    store.controls.map(navigation.availablePages(in:)) ?? []
  }

  @ViewBuilder private var detail: some View {
    if let controls = store.controls, let page = navigation.selection {
      switch page {
      case .input: InputPage(store: store, controls: controls)
      case .keys: KeysPage(store: store, controls: controls)
      case .punctuation: PunctuationPage(store: store, controls: controls)
      case .dictionary:
        if let open = navigation.openDictionaryCollections { DictionaryPage(openCollections: open) }
      case .updates: UpdatesPage(store: store, controls: controls)
      }
    } else if let failure = store.loadFailure {
      VStack(spacing: 12) {
        Text("读不出设置（\(failure)）").foregroundStyle(.secondary)
        Button("重试") { Task { await store.reload() } }
      }
      .frame(maxWidth: .infinity, maxHeight: .infinity)
    } else if store.controls == nil {
      ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
    } else {
      Text("这个版本没有可以在这里调整的设置").foregroundStyle(.secondary)
        .frame(maxWidth: .infinity, maxHeight: .infinity)
    }
  }
}
