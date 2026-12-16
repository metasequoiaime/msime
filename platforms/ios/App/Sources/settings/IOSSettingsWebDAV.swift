import Foundation

@_silgen_name("msime_client_settings_sync")
private func msimeSettingsWebDAV(_ request: UnsafePointer<UInt8>?, _ length: Int) -> UnsafeMutablePointer<CChar>?
@_silgen_name("msime_client_string_free")
private func msimeSettingsWebDAVFree(_ value: UnsafeMutablePointer<CChar>?)

struct IOSSettingsWebDAV: Sendable {
  struct Configuration: Decodable, Equatable, Sendable {
    let revision: UInt64
    let configured: Bool
    let url: String
    let username: String
    let password_saved: Bool
  }

  struct Connection: Sendable {
    let url: String
    let username: String
    let password: String

    func keepsPassword(from saved: Configuration) -> Bool {
      password.isEmpty && saved.configured && saved.password_saved && url == saved.url && username == saved.username
    }
  }

  struct DeviceStatus: Decodable, Equatable, Sendable {
    let device_id: String?
    let code: String?
    let approved: Bool
  }

  struct ScheduleStatus: Decodable, Equatable, Sendable {
    let pending_changes: Bool
    let last_success_ms: UInt64?
    let last_error: String?
    let budget_wait_until: UInt64?
  }

  struct Report: Decodable, Sendable {
    let downloaded: Bool
    let conflicts: [String]
  }

  struct ScheduledRun: Decodable, Sendable {
    struct Outcome: Decodable, Sendable {
      let success: Report?

      enum CodingKeys: String, CodingKey { case success = "Ok" }
    }

    let report: Outcome?
    let next_check_ms: UInt64
    let status: ScheduleStatus
  }

  enum Trigger: String, Sendable {
    case opened, periodic, manual
    case localChange = "local_change"
  }

  struct Failure: LocalizedError, Equatable, Sendable {
    let code: String

    var errorDescription: String? {
      switch code {
      case "conflict": return "本机设置已更新，请重新打开连接编辑页。"
      case "settings_conflict", "settings_sync_recovery_conflict": return "本机与网盘的设置有冲突，已保留双方的改动。"
      case "settings_sync_not_configured": return "请先设置 WebDAV 连接。"
      case "clipboard_identity_missing": return "请先登记此设备。"
      case "clipboard_device_pending": return "等待其他设备批准。"
      case "invalid_settings_sync": return "请检查 HTTPS 地址、账号及应用密码。"
      case "relay_unauthorized": return "网盘没有接受账号或应用密码。"
      case "webdav_rate_limited": return "网盘暂时限制了请求次数，请稍后重试。"
      default: return "设置同步未完成，请检查连接或稍后重试。"
      }
    }
  }

  typealias Transport = @Sendable (Data, Bool) async throws -> Data

  let directory: String
  let deviceName: String
  var transport: Transport

  func configuration() async throws -> Configuration {
    try await call(["operation": "configuration"])
  }

  func configure(_ connection: Connection, replacing saved: Configuration) async throws -> Configuration {
    try await call(
      ["operation": "configure", "expected_revision": saved.revision, "keep_password": connection.keepsPassword(from: saved)],
      config: connection
    )
  }

  func deviceStatus() async throws -> DeviceStatus {
    try await call(["operation": "status"])
  }

  func scheduleStatus() async throws -> ScheduleStatus {
    try await call(["operation": "schedule_status"])
  }

  func scheduled(_ trigger: Trigger) async throws -> ScheduledRun {
    try await call(["operation": "scheduled", "trigger": trigger.rawValue], network: true)
  }

  func devices(register: Bool) async throws -> BackendAccountClient.ClipboardDevices {
    try await call(["operation": "devices"], createIdentity: register, network: true)
  }

  func decideDevice(_ deviceID: String, approve: Bool) async throws -> BackendAccountClient.ClipboardDevices {
    try await call(["operation": approve ? "approve" : "reject", "device_id": deviceID], network: true)
  }

  private struct Envelope<Value: Decodable>: Decodable {
    let ok: Bool
    let value: Value?
    let error: String?
  }

  private func call<Value: Decodable>(_ action: [String: Any], config: Connection? = nil,
                                      createIdentity: Bool = false, network: Bool = false) async throws -> Value {
    var request: [String: Any] = [
      "preferences_directory": directory,
      "device_name": deviceName,
      "create_identity": createIdentity,
      "action": action,
    ]
    if let config {
      request["config"] = ["url": config.url, "username": config.username, "password": config.password]
    }
    let data = try JSONSerialization.data(withJSONObject: request)
    let response = try await transport(data, network)
    guard let envelope = try? JSONDecoder().decode(Envelope<Value>.self, from: response) else {
      throw Failure(code: "invalid_response")
    }
    guard envelope.ok, let value = envelope.value else { throw Failure(code: envelope.error ?? "invalid_response") }
    return value
  }

  /// 联网调用可能持有 App Group 文件锁，给 Rust 独立线程和这一次调用的后台执行时间。
  static func live(directory: String, deviceName: String) -> Self {
    let syncDirectory = URL(fileURLWithPath: directory, isDirectory: true).appendingPathComponent("settings-sync")
    let activity = IOSRustAccount.backgroundActivity
    return Self(directory: directory, deviceName: deviceName) { request, network in
      try await withCheckedThrowingContinuation { continuation in
        let thread = Thread {
          let end = network ? activity("app.msime.settings-webdav") : {}
          defer {
            IOSSharedPaths.excludeFromBackup(syncDirectory)
            end()
          }
          let pointer = request.withUnsafeBytes { bytes in
            msimeSettingsWebDAV(bytes.bindMemory(to: UInt8.self).baseAddress, bytes.count)
          }
          guard let pointer else {
            continuation.resume(throwing: Failure(code: "invalid_response"))
            return
          }
          let response = Data(bytes: pointer, count: strlen(pointer))
          msimeSettingsWebDAVFree(pointer)
          continuation.resume(returning: response)
        }
        thread.name = "app.msime.settings-webdav"
        thread.stackSize = 2 << 20
        thread.start()
      }
    }
  }
}
