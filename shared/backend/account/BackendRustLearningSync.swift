import Foundation

/// 把设置页绑定到打开时的那次登录。令牌刷新保留绑定，退出后重新登录须重开设置页。
struct BackendRustLearningSync: Sendable {
  struct Login: Decodable, Equatable, Sendable {
    let user_id: String
    let session_id: String

    var request: [String: String] { ["user_id": user_id, "session_id": session_id] }
  }

  struct Schedule: Decodable, Sendable {
    let enabled: Bool
    let upload_paused: Bool
  }

  struct Round: Decodable, Sendable {
    struct Transfer: Decodable, Sendable {
      let outcome: String
      let dictionary_mismatch: Bool
    }

    struct Result: Decodable, Sendable {
      let upload_error: DomainError?
      let downloads: [Transfer]
      let pending: [Transfer]
    }

    struct DomainError: Decodable, Sendable {
      let error: String
    }

    let status: Schedule
    let skipped: String?
    let round: Result?
  }

  struct Devices: Decodable, Sendable {
    enum Status: String, Decodable, Sendable { case pending, confirm, ready }

    struct Device: Decodable, Identifiable, Sendable {
      let device_id: String
      let name: String
      let approved: Bool
      let current: Bool
      let code: String
      var id: String { device_id }
    }

    struct Confirmation: Decodable, Sendable {
      let code: String
      let key_id: String
      let approver_device_id: String
      let approver_name: String
    }

    struct Approval: Decodable, Sendable { let code: String; let name: String }

    let status: Status
    let notice: String?
    let code: String
    let confirm: Confirmation?
    let approved: Approval?
    let devices: [Device]
  }

  private let account: BackendRustAccount
  private let login: Login
  private let deviceName: String

  static func bind(_ account: BackendRustAccount, userID: String, deviceName: String) async throws -> Self {
    struct Binding: Decodable { let login: Login? }
    let result = try BackendRustAccount.decode(Binding.self, try await account.account(["operation": "learning_binding"]))
    guard let login = result.login, login.user_id == userID else {
      throw BackendRustClient.Failure(code: "account_unauthorized")
    }
    return Self(account: account, login: login, deviceName: deviceName)
  }

  func matches(_ other: Self) -> Bool { login == other.login }

  func schedule(_ options: [String: Any], enabled: Bool? = nil) async throws -> Schedule {
    if let enabled {
      return try await request(Schedule.self, "learning_set_sync_enabled", ["options": options, "enabled": enabled])
    }
    return try await request(Schedule.self, "learning_schedule_status", ["options": options])
  }

  func sync(_ options: [String: Any], automatic: Bool) async throws -> Round {
    try await request(Round.self, "learning_sync_scheduled", ["options": options, "device_name": deviceName, "automatic": automatic])
  }

  func resume(_ options: [String: Any]) async throws -> Schedule {
    try await request(Schedule.self, "learning_resume_upload", ["options": options])
  }

  func cancel(_ options: [String: Any]) async throws {
    _ = try await request(Schedule.self, "learning_cancel_scheduled", ["options": options])
  }

  func devices(_ operation: [String: String] = ["op": "status"]) async throws -> Devices {
    try await request(Devices.self, "learning_operation", ["request": operation, "device_name": deviceName])
  }

  func removeThisDevice() async throws {
    struct Result: Decodable { let status: String }
    let result = try await request(Result.self, "learning_operation", ["request": ["op": "disable"], "device_name": deviceName])
    guard result.status == "disabled" else { throw BackendRustClient.Failure.invalidResponse }
  }

  private func request<T: Decodable>(_ type: T.Type, _ operation: String, _ fields: [String: Any]) async throws -> T {
    try Task.checkCancellation()
    var request = fields
    request["operation"] = operation
    request["login"] = login.request
    let data = try await account.account(request)
    try Task.checkCancellation()
    return try BackendRustAccount.decode(type, data)
  }
}
