import XCTest

/// The routes the NSGo settings and the app exchange (`NSGoRoutes`) and when a route reaches the app (`NSGoRouting`, which `NSGoHost` drives).
final class NSGoRoutesTests: XCTestCase {
  /// The syntax is client-core's SurfaceRoute::parse: lowercase ASCII, digits, `-` and `:`, at most 64 bytes, and a sub-route only after `settings`.
  func testRouteSyntaxFollowsSurfaceRoute() {
    for route in ["settings", "home", "try-keyboard", "settings:skin", "settings:typing-statistics", String(repeating: "a", count: 64)] {
      XCTAssertTrue(NSGoRoutes.isValid(route), route)
    }
    for route in ["", "Settings", "settings:", ":skin", "settings:skin:extra", "home:skin", "settings/skin", "settings:皮肤", "settings: skin", String(repeating: "a", count: 65)] {
      XCTAssertFalse(NSGoRoutes.isValid(route), route)
    }
  }

  /// Every NSGo page id the iOS app has a SwiftUI page for opens that page; the roots open the settings root; another tab's page switches tabs.
  func testLegacyRoutesOpenTheirSwiftUIPages() {
    let expected: [String: NSGoLegacyRoute] = [
      "home": .settingsRoot,
      "settings": .settingsRoot,
      "try-keyboard": .tryKeyboard,
      "settings:skin": .settingsPage("skin"),
      "settings:appearance": .settingsPage("candidate"),
      "settings:floating-toolbar": .settingsPage("toolbar"),
      "settings:input": .settingsPage("input"),
      "settings:expression": .settingsPage("ai"),
      "settings:phrases": .settingsPage("phrases"),
      "settings:dictionary": .settingsPage("dictionary"),
      "settings:plugins": .settingsPage("plugins"),
      "settings:screen-keyboard": .settingsPage("layout"),
      "settings:tablet": .settingsPage("layout"),
      "settings:key-layout-styles": .settingsPage("layout"),
      "settings:voice": .settingsPage("voice"),
      "settings:handwriting": .settingsPage("handwriting"),
      "settings:developer": .settingsPage("developer"),
      "settings:app-icon": .appIcon,
      "settings:vocabulary": .vocabulary,
      "settings:privacy": .privacy,
      "settings:usage-reporting": .privacy,
      "settings:help": .help,
      "settings:download": .download,
      "settings:blocked-authors": .blockedAuthors,
      "settings:ai": .aiService,
      "settings:mcp": .aiService,
      "settings:chat": .chat,
      "settings:typing-statistics": .statisticsTab,
      "settings:account": .accountTab,
      "settings:devices": .accountTab,
      "settings:community": .communityTab,
      "settings:about": .about,
      "settings:feedback": .feedback,
    ]
    for (route, target) in expected {
      XCTAssertEqual(NSGoRoutes.legacyRoute(for: route), target, route)
    }
  }

  /// A page the SwiftUI settings do not have (desktop-only pages, Android's contacts and backup) and a valid top-level route that is not a root fall back to the settings root; an invalid route opens nothing.
  func testUnknownLegacyRoutesFallBackAndInvalidOnesOpenNothing() {
    for route in ["settings:contacts", "settings:backup", "settings:shortcuts", "settings:windows-only", "community"] {
      XCTAssertEqual(NSGoRoutes.legacyRoute(for: route), .settingsRoot, route)
    }
    for route in ["", "settings:", "Settings:skin", "settings:skin:extra"] {
      XCTAssertNil(NSGoRoutes.legacyRoute(for: route), route)
    }
  }

  /// A deep link that arrives while the launch parameters are gathered (the host is preparing, not running) is the route the app launches on, not the root the launch began with.
  func testARouteAskedForWhilePreparingIsTheLaunchRoute() {
    var routing = NSGoRouting()
    XCTAssertEqual(routing.route("settings:skin", running: false), .kept)
    XCTAssertEqual(routing.launchRoute(), "settings:skin")
    XCTAssertNil(routing.pending)
  }

  /// The latest of several routes wins; an invalid route neither replaces it nor reaches the app.
  func testTheLatestValidRouteWins() {
    var routing = NSGoRouting()
    XCTAssertEqual(routing.route("settings:skin", running: false), .kept)
    XCTAssertEqual(routing.route("settings:voice", running: false), .kept)
    XCTAssertNil(routing.route("settings:", running: false))
    XCTAssertNil(routing.route("settings:", running: true))
    XCTAssertEqual(routing.launchRoute(), "settings:voice")
  }

  /// Without a deep link the app opens on the settings root, and a launch consumes the kept route: the next launch opens on the root again.
  func testALaunchConsumesTheKeptRoute() {
    var routing = NSGoRouting()
    XCTAssertEqual(routing.launchRoute(), "settings")
    _ = routing.route("settings:dictionary", running: false)
    XCTAssertEqual(routing.launchRoute(), "settings:dictionary")
    XCTAssertEqual(routing.launchRoute(), "settings")
  }

  /// Once the app runs, a route goes to it at once and is not kept for a later launch.
  func testARouteForTheRunningAppIsSentNotKept() {
    var routing = NSGoRouting()
    XCTAssertEqual(routing.route("settings:plugins", running: true), .send("settings:plugins"))
    XCTAssertNil(routing.pending)
    XCTAssertEqual(routing.launchRoute(), "settings")
  }
}
