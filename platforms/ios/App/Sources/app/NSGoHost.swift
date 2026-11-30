import Foundation
import LocalAuthentication
import UIKit
#if canImport(msimesettingsnsgo)
import msimesettingsnsgo
#endif

/// The NSGo settings (apps/settings-nsgo, linked as msimesettingsnsgo.xcframework): an opt-in replacement for the 首页 tab's SwiftUI settings, off by default. It is on while `UserDefaults` holds `msimeNSGoSettings` true, which the developer page's switch writes and the launch argument `-msimeNSGoSettings YES` sets for one run.
///
/// Only a build that links the Go archive has them (`isLinked`): apps/settings-nsgo/packaging/ios/build.sh stages the archive with the xcconfig App/NSGoSettings.xcconfig includes, and every other build compiles this host without them, so the switch is hidden and the tab keeps the SwiftUI settings.
///
/// One app runs for the whole process: this singleton owns its `NSGoView`, which the tab's representable only borrows, because the Go app starts when the view first enters a window and stops when it is released, so a view that SwiftUI rebuilt with the tab (switching tabs, a new palette) would restart it. `NSGoStart` runs on the main thread the first time the switch is found on and never while it is off.
///
/// The app reaches the Rust core through `msime_client_call` in this process's libmsime_host_api.a and asks the host for what only the host can do through the `native.*` handlers below (apps/settings-nsgo/internal/platform/native.go).
@MainActor
final class NSGoHost: ObservableObject {
  static let shared = NSGoHost()

  /// The `UserDefaults` key of the switch, also the launch argument's name.
  static let switchKey = "msimeNSGoSettings"

  /// Whether this build links the NSGo settings.
  #if canImport(msimesettingsnsgo)
  static let isLinked = true
  #else
  static let isLinked = false
  #endif

  enum Phase: Equatable {
    /// The switch is off: the tab shows the SwiftUI settings.
    case off
    /// The launch parameters are being gathered off the main thread.
    case preparing
    case running
    /// The app asked to close (`native.close`): the SwiftUI settings come back until the next launch.
    case closed
  }

  /// What `native.open_legacy` asked the host to show, for `MainTabView` to carry out.
  struct LegacyRequest: Equatable, Identifiable {
    let id = UUID()
    let target: NSGoLegacyTarget
  }

  @Published private(set) var phase: Phase = .off
  @Published var legacyRequest: LegacyRequest?

  #if canImport(msimesettingsnsgo)
  /// The running app's view, nil unless `phase` is `.running`.
  private(set) var view: NSGoView?
  private var started = false
  #endif
  /// The route the next launch opens on, and whether a route goes to the running app.
  private var routing = NSGoRouting()

  private init() {}

  var isEnabled: Bool { Self.isLinked && UserDefaults.standard.bool(forKey: Self.switchKey) }

  /// Turns the switch on or off for this and later launches. Turning it off stops the app; the launch argument, when given, keeps deciding for this run.
  func setEnabled(_ enabled: Bool) {
    UserDefaults.standard.set(enabled, forKey: Self.switchKey)
    if isEnabled { activate() } else { stop(becoming: .off) }
  }

  /// Starts the app when the switch is on and it is not running yet. The tab calls it as it appears.
  func activate() {
    guard isEnabled, phase == .off else { return }
    #if canImport(msimesettingsnsgo)
    phase = .preparing
    Task { @MainActor in
      let parameters = await Task.detached(priority: .userInitiated) { NSGoLaunchParameters.gather() }.value
      guard phase == .preparing, isEnabled else { return }
      start(parameters)
    }
    #endif
  }

  /// Hands the running app a route (`settings`, `settings:<page>`), or keeps it for the launch while the app is not running yet, including while its launch parameters are being gathered.
  func route(_ route: String) {
    guard case .send(let route)? = routing.route(route, running: phase == .running) else { return }
    #if canImport(msimesettingsnsgo)
    view?.send("route", route)
    #endif
  }

  #if canImport(msimesettingsnsgo)
  private func start(_ parameters: [String: String]) {
    var parameters = parameters
    // The latest route asked for, read now: one that arrived while the parameters were gathered must not be lost.
    parameters["route"] = routing.launchRoute()
    if !started {
      // Blocks the main thread until the Go side reaches nsgo.Run, which main.go does before any Rust call; NSGo gives up after 10 seconds.
      NSGoStart()
      started = true
    }
    let view = NSGoView(frame: .zero)
    view.params = parameters
    // The app's interface is Chinese only (CFBundleLocalizations), so its pages follow it rather than the device's language.
    view.localeIdentifier = "zh-Hans"
    view.onError = { message in
      DiagnosticLog.shared.write("nsgo_settings_error " + String(message.prefix(300)))
    }
    NSGoHandlers.install(on: view, host: self)
    self.view = view
    phase = .running
  }
  #endif

  /// Stops the app. Its view goes, so the next `activate` starts a fresh one.
  private func stop(becoming next: Phase) {
    #if canImport(msimesettingsnsgo)
    view?.stop()
    view?.removeFromSuperview()
    view = nil
    #endif
    phase = next
  }

  /// `native.close`: the app asked to leave; the tab shows the SwiftUI settings until the next launch.
  fileprivate func close() { stop(becoming: .closed) }

  /// `native.open_legacy`: shows the SwiftUI page of `route`.
  fileprivate func openLegacy(_ target: NSGoLegacyTarget) {
    legacyRequest = LegacyRequest(target: target)
  }

  /// Puts the app's view into `container`, filling it. The view keeps running while it moves between containers; a container that is not the latest one does not take it back.
  func attach(to container: UIView) {
    #if canImport(msimesettingsnsgo)
    guard let view, view.superview !== container else { return }
    view.frame = container.bounds
    view.autoresizingMask = [.flexibleWidth, .flexibleHeight]
    container.addSubview(view)
    #endif
  }

  /// Puts the view into `container` only when no container holds it, for the representable's updates.
  func attachIfDetached(to container: UIView) {
    #if canImport(msimesettingsnsgo)
    guard view?.superview == nil else { return }
    attach(to: container)
    #endif
  }
}

#if canImport(msimesettingsnsgo)
/// The launch parameters (`core.Scope.HostParams`, apps/settings-nsgo/internal/hostenv FromHostParams) but the route, which `NSGoHost.start` adds as the app starts. Numbers go as decimal strings: the host channel carries JSON numbers as float64.
enum NSGoLaunchParameters {
  /// Reads files and prepares the HostOptions document through Rust: call it off the main thread.
  static func gather() -> [String: String] {
    var parameters: [String: String] = [
      "platform": "ios",
      "edition": MSIMEAppEdition.identifier,
      "preferences_directory": MetasequoiaInputSessionBridge.sharedStateDirectory,
      "clipboard_directory": ClipboardHistoryStore().root.path,
    ]
    if let resources = PersonalDictionaryBridge.packagedResources {
      parameters["resources"] = resources.path
    }
    if let store = BackendRustAccount.shared?.store {
      parameters["session_store"] = String(store)
    }
    if let hostOptions = writeHostOptions() {
      parameters["host_options"] = hostOptions.path
    }
    return parameters
  }

  /// The HostOptions document the dictionary, vocabulary and pack pages read by path, as the desktop launchers hand theirs over: the one the app's dictionary sync prepares (`MetasequoiaInputSessionBridge.preparedHostOptions`), with the keyboard extension's EngineResources, written to the app's caches. Nil when the resources are missing or the document cannot be written; those pages then stay in the SwiftUI settings.
  private static func writeHostOptions() -> URL? {
    guard let document = try? MetasequoiaInputSessionBridge.preparedHostOptions() else { return nil }
    let fm = FileManager.default
    guard let caches = fm.urls(for: .cachesDirectory, in: .userDomainMask).first else { return nil }
    let directory = caches.appendingPathComponent("NSGoSettings", isDirectory: true)
    let file = directory.appendingPathComponent("host-options.json")
    do {
      try fm.createDirectory(at: directory, withIntermediateDirectories: true)
      try document.write(to: file, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
    } catch {
      DiagnosticLog.shared.write("nsgo_settings_host_options_unwritable")
      return nil
    }
    return file
  }
}

/// The `native.*` handlers of the host channel. Each runs on the main thread and replies exactly once; a reply may come later from any thread.
@MainActor
enum NSGoHandlers {
  typealias Reply = (Any?, String?) -> Void

  static func install(on view: NSGoView, host: NSGoHost) {
    view.handle("native.session_store") { _, reply in sessionStore(reply) }
    view.handle("native.open_ime_settings") { _, reply in openIMESettings(reply) }
    view.handle("native.ime_status") { _, reply in
      // iOS has no public API for the keyboard list or for Full Access, and a mark the keyboard writes outlives a revoked permission (KeyboardStatusCard), so the host reports neither: the app shows both as unknown.
      reply([String: Any](), nil)
    }
    view.handle("native.authenticate") { data, reply in authenticate(data, reply) }
    view.handle("native.set_app_icon") { data, reply in setAppIcon(data, reply) }
    view.handle("native.open_legacy") { [weak host] data, reply in
      guard let route = (data as? [String: Any])?["route"] as? String, let target = NSGoRoutes.legacyTarget(for: route) else {
        reply(nil, "native.open_legacy needs a route")
        return
      }
      host?.openLegacy(target)
      reply([String: Any](), nil)
    }
    view.handle("native.close") { [weak host] _, reply in
      reply([String: Any](), nil)
      // After the reply: stopping the app first would leave its call unanswered.
      DispatchQueue.main.async { host?.close() }
    }
    view.handle("native.common_phrases_seed") { _, reply in
      // The iOS phrases list has no starter phrases to add (CommonPhrasesBridge); only Android seeds its list.
      reply([String: Any](), nil)
    }
    view.handle("native.common_phrases_changed") { _, reply in
      // As CommonPhrasesBridge does after its own writes to the shared list.
      Task.detached(priority: .utility) { CloudSyncState.shared.markDirty(.phrases) }
      reply([String: Any](), nil)
    }
    view.handle("native.signed_out") { _, reply in
      // As the account page does once its profile page signed out: Rust drops this account's sync progress, and the status line follows.
      Task { @MainActor in
        await CloudSync.shared.signOut()
        await CloudSync.shared.refresh()
      }
      reply([String: Any](), nil)
    }
    view.handle("native.preferences_saved") { _, reply in
      preferencesSaved()
      reply(nil, nil)
    }
  }

  /// `native.session_store`: the account session store this process registered at launch (`IOSRustAccount.install`), registered now when that failed.
  private static func sessionStore(_ reply: @escaping Reply) {
    guard let account = BackendRustAccount.shared ?? IOSRustAccount.install() else {
      reply(nil, "rust_session_store_unavailable")
      return
    }
    reply(["session_store": NSNumber(value: account.store)], nil)
  }

  /// `native.open_ime_settings`: the app's page in the system Settings, where its keyboard and Full Access are, as the setup card's 去开启 opens.
  private static func openIMESettings(_ reply: @escaping Reply) {
    guard let url = URL(string: UIApplication.openSettingsURLString) else {
      reply(nil, "the system settings cannot be opened")
      return
    }
    UIApplication.shared.open(url) { opened in
      if opened { reply([String: Any](), nil) } else { reply(nil, "the system settings did not open") }
    }
  }

  /// `native.authenticate {title?, reason}`: the device owner's authentication (Face ID, Touch ID or the passcode), as the statistics gate asks for it (StatisticsAuthentication). A device without a passcode answers unavailable, the only case that lets the owner in without asking; any other refusal to ask fails the call, and a dismissed or failed prompt is authenticated false.
  private static func authenticate(_ data: Any?, _ reply: @escaping Reply) {
    let request = data as? [String: Any]
    let reason = (request?["reason"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
    let title = (request?["title"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
    // LocalAuthentication raises on an empty reason.
    guard let prompt = [reason, title].first(where: { !$0.isEmpty }) else {
      reply(nil, "native.authenticate needs a reason")
      return
    }
    let context = LAContext()
    var error: NSError?
    guard context.canEvaluatePolicy(.deviceOwnerAuthentication, error: &error) else {
      if error?.domain == LAError.errorDomain && error?.code == LAError.passcodeNotSet.rawValue {
        reply(["authenticated": false, "unavailable": true], nil)
      } else {
        reply(nil, "authentication_unavailable")
      }
      return
    }
    let id = UUID()
    // The context lives until its prompt is answered.
    authenticating[id] = context
    context.evaluatePolicy(.deviceOwnerAuthentication, localizedReason: prompt) { success, _ in
      reply(["authenticated": success], nil)
      Task { @MainActor in _ = authenticating.removeValue(forKey: id) }
    }
  }

  /// The contexts whose prompts are showing.
  private static var authenticating: [UUID: LAContext] = [:]

  /// The alternate icon names the asset catalog holds (ASSETCATALOG_COMPILER_ALTERNATE_APPICON_NAMES), "" being the primary icon.
  static let appIconNames: Set<String> = Set([""] + AppIconStyle.allCases.compactMap(\.iconName))

  /// `native.set_app_icon`: without data it reads the icon; with `{name}` it switches to it first. The answer is what the system holds afterwards, with the system's description of a failed switch. The simulator reports a failure even when the icon changed, which the app judges by the name in the answer, as AppIconSettingsModel does.
  private static func setAppIcon(_ data: Any?, _ reply: @escaping Reply) {
    let application = UIApplication.shared
    func state(_ failure: String? = nil) -> [String: Any] {
      var answer: [String: Any] = ["supported": application.supportsAlternateIcons, "name": application.alternateIconName ?? ""]
      if let failure { answer["error"] = failure }
      return answer
    }
    guard let request = data as? [String: Any] else {
      reply(state(), nil)
      return
    }
    guard let name = request["name"] as? String, appIconNames.contains(name) else {
      reply(nil, "native.set_app_icon: unknown icon")
      return
    }
    guard application.supportsAlternateIcons else {
      reply(state(), nil)
      return
    }
    application.setAlternateIconName(name.isEmpty ? nil : name) { error in
      let failure = error?.localizedDescription
      Task { @MainActor in reply(state(failure), nil) }
    }
  }

  /// `native.preferences_saved` (a post): the app saved the user's edits to the shared document. As every write of the SwiftUI pages does (MetasequoiaInputSessionBridge.persistSharedPreferences), the settings section is marked for cloud sync; and the app's own chrome follows a theme the page may have changed, as AppAppearancePreference.didChange does for the SwiftUI pages.
  private static func preferencesSaved() {
    Task.detached(priority: .utility) {
      CloudSyncState.shared.markDirty(.settings)
      AppThemePalette.refresh()
    }
    NotificationCenter.default.post(name: AppAppearancePreference.didChange, object: nil)
  }
}
#endif
