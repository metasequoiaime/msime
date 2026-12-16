import Foundation

enum NativeSettingsWebDAVTest {
  private enum Failure: Error {
    case contract
  }

  static func run() async throws {
    let original: [String: Any] = [
      "revision": 7, "configured": true, "url": "https://dav.example.test",
      "username": "合成账号", "password_saved": true,
    ]
    FakeRust.answer { call in
      switch call.operation {
      case "configuration": return FakeRust.ok(original)
      case "configure": return FakeRust.failure("conflict")
      case "devices":
        return FakeRust.ok([
          "enabled": true, "status": "ready", "device_id": "synthetic",
          "code": "0000-0000", "devices": [] as [String],
        ])
      case "scheduled":
        return FakeRust.ok([
          "report": ["Ok": ["downloaded": true, "conflicts": [] as [String]]],
          "status": ["pending_changes": false],
        ])
      default: return FakeRust.failure("invalid_settings_sync")
      }
    }
    guard let client = BackendRustClient(table: FakeRust.table()) else { throw Failure.contract }
    let service = NativeSettingsWebDAV(directory: "/synthetic/settings", call: { try await client.nativeSettingsWebDAVCall($0) })
    let saved = try await service.configuration()
    let unchanged = NativeSettingsWebDAV.Connection(url: saved.url, username: saved.username)
    let changed = NativeSettingsWebDAV.Connection(url: "https://other.example.test", username: saved.username)
    guard unchanged.canSave(replacing: saved), !changed.canSave(replacing: saved) else { throw Failure.contract }
    for connection in [unchanged, changed, .init()] {
      do {
        _ = try await service.save(connection, replacing: saved)
        throw Failure.contract
      } catch let error as NativeSettingsFailure where error.code == "conflict" {}
    }
    _ = try await service.devices(register: false)
    _ = try await service.devices(register: true)
    let run = try await service.syncNow()
    let writes = FakeRust.calls("configure")
    guard writes.count == 3,
          writes.allSatisfy({ $0.action["expected_revision"] as? UInt64 == 7 }),
          writes.compactMap({ $0.action["keep_password"] as? Bool }) == [true, false, false],
          let clear = writes.last?.request["config"] as? [String: String],
          clear == ["url": "", "username": "", "password": ""],
          FakeRust.calls("devices").compactMap({ $0.request["create_identity"] as? Bool }) == [false, true],
          FakeRust.calls("scheduled").first?.action["trigger"] as? String == "manual",
          FakeRust.calls.allSatisfy({ $0.entry == "settings_sync" &&
            $0.request["preferences_directory"] as? String == "/synthetic/settings" }),
          run.report?.report?.downloaded == true else { throw Failure.contract }
  }
}
