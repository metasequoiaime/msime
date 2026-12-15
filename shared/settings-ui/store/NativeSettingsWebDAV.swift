import Foundation

struct NativeSettingsWebDAV {
  struct Configuration: Decodable, Equatable {
    let revision: UInt64
    let configured: Bool
    let url: String
    let username: String
    let password_saved: Bool
  }

  struct Connection: Encodable {
    var url = ""
    var username = ""
    var password = ""

    func keepsPassword(from saved: Configuration) -> Bool {
      password.isEmpty && saved.password_saved && url == saved.url && username == saved.username
    }

    func canSave(replacing saved: Configuration) -> Bool {
      !url.isEmpty && !username.isEmpty && (!password.isEmpty || keepsPassword(from: saved))
    }
  }

  struct Device: Decodable {
    let device_id: String?
    let code: String?
    let approved: Bool
  }

  struct PendingDevice: Decodable, Identifiable {
    let device_id: String
    let name: String
    let current: Bool
    let approved: Bool
    let code: String
    var id: String { device_id }
  }

  struct Devices: Decodable {
    let status: String
    let devices: [PendingDevice]

    var awaitingApproval: [PendingDevice] {
      status == "ready" ? devices.filter { !$0.current && !$0.approved } : []
    }
  }

  struct Schedule: Decodable {
    let pending_changes: Bool
    let last_success_ms: UInt64?
    let last_error: String?
    let budget_wait_until: UInt64?
  }

  struct Run: Decodable {
    struct Report: Decodable {
      let downloaded: Bool
      let conflicts: [String]
    }

    struct Outcome: Decodable {
      let report: Report?
      let error: String?
      enum CodingKeys: String, CodingKey { case report = "Ok"; case error = "Err" }
    }

    let report: Outcome?
    let status: Schedule
  }

  private struct Request: Encodable {
    struct Action: Encodable {
      let operation: String
      var expected_revision: UInt64? = nil
      var keep_password: Bool? = nil
      var trigger: String? = nil
      var device_id: String? = nil
    }

    let preferences_directory: String
    let device_name = "Mac"
    let create_identity: Bool
    let action: Action
    let config: Connection?
  }

  let directory: String
  let call: @Sendable (Data) async throws -> Data

  func configuration() async throws -> Configuration {
    try await request(.init(operation: "configuration"))
  }

  func save(_ connection: Connection, replacing saved: Configuration) async throws -> Configuration {
    try await request(
      .init(operation: "configure", expected_revision: saved.revision, keep_password: connection.keepsPassword(from: saved)),
      config: connection
    )
  }

  func device() async throws -> Device {
    try await request(.init(operation: "status"))
  }

  func schedule() async throws -> Schedule {
    try await request(.init(operation: "schedule_status"))
  }

  func devices(register: Bool) async throws -> Devices {
    try await request(.init(operation: "devices"), createIdentity: register)
  }

  func decide(_ id: String, approve: Bool) async throws -> Devices {
    try await request(.init(operation: approve ? "approve" : "reject", device_id: id))
  }

  func syncNow() async throws -> Run {
    try await request(.init(operation: "scheduled", trigger: "manual"))
  }

  private func request<Value: Decodable>(_ action: Request.Action, createIdentity: Bool = false,
                                          config: Connection? = nil) async throws -> Value {
    let request = Request(preferences_directory: directory, create_identity: createIdentity, action: action, config: config)
    let data = try await call(JSONEncoder().encode(request))
    return try JSONDecoder().decode(Value.self, from: data)
  }

  static func statusMessage(_ code: String) -> String {
    switch code {
    case "conflict": return "本机设置已更新，请重新打开连接编辑。"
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
