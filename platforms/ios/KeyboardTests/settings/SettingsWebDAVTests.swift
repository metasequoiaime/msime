import Foundation
import XCTest

@MainActor
final class SettingsWebDAVTests: XCTestCase {
  func testRustSavesConfigurationOfflineAndRejectsAStaleRevision() async throws {
    let directory = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
    defer { try? FileManager.default.removeItem(at: directory) }
    let service = IOSSettingsWebDAV.live(directory: directory.path, deviceName: "合成设备")

    let initial = try await service.configuration()
    XCTAssertFalse(initial.configured)
    XCTAssertFalse(FileManager.default.fileExists(atPath: directory.path))
    let connection = IOSSettingsWebDAV.Connection(
      url: "https://dav.example.test/synthetic", username: "synthetic-user", password: "synthetic-app-password"
    )

    let saved = try await service.configure(connection, replacing: initial)
    XCTAssertTrue(saved.configured)
    XCTAssertTrue(saved.password_saved)
    XCTAssertGreaterThan(saved.revision, initial.revision)
    let namedOnly = IOSSettingsWebDAV.Connection(url: saved.url, username: saved.username, password: "")
    XCTAssertTrue(namedOnly.keepsPassword(from: saved))
    XCTAssertFalse(IOSSettingsWebDAV.Connection(url: "https://other.example.test", username: saved.username,
                                               password: "").keepsPassword(from: saved))
    let updated = try await service.configure(namedOnly, replacing: saved)
    XCTAssertTrue(updated.password_saved)

    do {
      _ = try await service.configure(connection, replacing: initial)
      XCTFail("过时的连接表单不能写回")
    } catch let failure as IOSSettingsWebDAV.Failure {
      XCTAssertEqual(failure.code, "conflict")
    }

    let status = try await service.deviceStatus()
    XCTAssertNil(status.device_id)
    XCTAssertFalse(FileManager.default.fileExists(atPath: directory.appendingPathComponent("settings-sync").path))
  }

  func testForegroundPollingUsesRevisionAndPublishesACompletedDownload() async throws {
    let transport = SettingsWebDAVFixture()
    var published = 0
    var time = ContinuousClock.now
    let center = SettingsWebDAVCenter(service: transport.service, publishPreferences: { published += 1 }, now: { time })

    let continues = await center.poll()
    XCTAssertTrue(continues)
    XCTAssertEqual(published, 1)
    _ = await center.poll()
    await transport.editSettings()
    _ = await center.poll()
    time = time.advanced(by: .seconds(30))
    _ = await center.poll()
    await center.syncNow()

    let triggers = await transport.triggers
    let identityRequests = await transport.identityRequests
    XCTAssertEqual(triggers, ["opened", "local_change", "periodic", "manual"])
    XCTAssertEqual(published, 1)
    XCTAssertEqual(identityRequests, [])
    XCTAssertNil(center.error)
  }

  func testUnregisteredInstallationStaysOfflineUntilExplicitRegistration() async throws {
    let transport = SettingsWebDAVFixture(registered: false)
    let center = SettingsWebDAVCenter(service: transport.service, publishPreferences: { XCTFail("未登记的设备不应用设置") })

    let continues = await center.poll()
    XCTAssertFalse(continues)
    let initialOperations = await transport.networkOperations
    XCTAssertTrue(initialOperations.isEmpty)

    await center.readDevices(register: true)
    let registeredOperations = await transport.networkOperations
    let identityRequests = await transport.identityRequests
    XCTAssertEqual(registeredOperations, ["devices"])
    XCTAssertEqual(identityRequests, ["devices"])
  }
}

private actor SettingsWebDAVFixture {
  private var revision = 10
  private var registered: Bool
  private(set) var triggers: [String] = []
  private(set) var networkOperations: [String] = []
  private(set) var identityRequests: [String] = []

  init(registered: Bool = true) { self.registered = registered }

  nonisolated var service: IOSSettingsWebDAV {
    IOSSettingsWebDAV(directory: "/synthetic/settings", deviceName: "合成设备") { [self] request, network in
      try await answer(request, network: network)
    }
  }

  func editSettings() { revision += 1 }

  private func answer(_ request: Data, network: Bool) throws -> Data {
    let header = try XCTUnwrap(JSONSerialization.jsonObject(with: request) as? [String: Any])
    let action = try XCTUnwrap(header["action"] as? [String: Any])
    let operation = try XCTUnwrap(action["operation"] as? String)
    if network { networkOperations.append(operation) }
    if header["create_identity"] as? Bool == true { identityRequests.append(operation) }

    let value: [String: Any]
    switch operation {
    case "configuration":
      value = ["revision": revision, "configured": true, "url": "https://dav.example.test",
               "username": "synthetic-user", "password_saved": true]
    case "status":
      value = ["device_id": registered ? "synthetic-device" as Any : NSNull(),
               "code": registered ? "67890" as Any : NSNull(), "approved": registered]
    case "schedule_status":
      value = ["pending_changes": false]
    case "scheduled":
      let trigger = try XCTUnwrap(action["trigger"] as? String)
      triggers.append(trigger)
      let report: [String: Any] = ["Ok": ["downloaded": trigger == "opened", "conflicts": [String]()]]
      value = ["report": report, "next_check_ms": 30_000, "status": ["pending_changes": false]]
    case "devices":
      registered = true
      value = ["enabled": true, "status": "ready", "device_id": "synthetic-device", "code": "67890", "devices": []]
    default:
      throw IOSSettingsWebDAV.Failure(code: "unexpected_fixture_request")
    }
    return try JSONSerialization.data(withJSONObject: ["ok": true, "value": value])
  }
}
