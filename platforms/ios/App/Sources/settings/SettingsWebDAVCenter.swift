import SwiftUI

/// 只有设置应用前台报告触发信号。Rust 负责防抖、配额和退避，键盘照常从 App Group 读取偏好。
@MainActor
final class SettingsWebDAVCenter: ObservableObject {
  static let shared = SettingsWebDAVCenter(
    service: .live(directory: MetasequoiaInputSessionBridge.sharedStateDirectory,
                   deviceName: IOSCloudClipboardDriver.deviceName(UIDevice.current)),
    publishPreferences: IOSCloudSettings.mirrorDocument
  )

  @Published private(set) var configuration: IOSSettingsWebDAV.Configuration?
  @Published private(set) var device: IOSSettingsWebDAV.DeviceStatus?
  @Published private(set) var schedule: IOSSettingsWebDAV.ScheduleStatus?
  @Published private(set) var devices: BackendAccountClient.ClipboardDevices?
  @Published private(set) var conflicts: [String] = []
  @Published private(set) var busy = false
  @Published private(set) var error: String?

  private let service: IOSSettingsWebDAV
  private let publishPreferences: () -> Void
  private let now: () -> ContinuousClock.Instant
  private var observer: Task<Void, Never>?
  private var foreground = false
  private var working = false
  private var observedRevision: UInt64?
  private var nextCheck: ContinuousClock.Instant?

  init(service: IOSSettingsWebDAV, publishPreferences: @escaping () -> Void,
       now: @escaping () -> ContinuousClock.Instant = { ContinuousClock.now }) {
    self.service = service
    self.publishPreferences = publishPreferences
    self.now = now
  }

  func setForeground(_ active: Bool) {
    guard active != foreground else { return }
    foreground = active
    observe()
  }

  func reload() async {
    _ = await perform {
      try await loadConfiguration()
      try await loadStatus()
    }
  }

  func save(_ connection: IOSSettingsWebDAV.Connection, replacing saved: IOSSettingsWebDAV.Configuration) async -> Bool {
    let updated = await perform {
      do {
        configuration = try await service.configure(connection, replacing: saved)
      } catch let failure as IOSSettingsWebDAV.Failure where failure.code == "conflict" {
        try? await loadConfiguration()
        throw failure
      }
      device = nil
      schedule = nil
      devices = nil
      conflicts = []
    }
    if updated { observe() }
    return updated
  }

  func readDevices(register: Bool) async {
    let loaded = await perform {
      devices = try await service.devices(register: register)
      try await loadStatus()
    }
    if register && loaded { observe() }
  }

  func decideDevice(_ id: String, approve: Bool) async {
    _ = await perform {
      devices = try await service.decideDevice(id, approve: approve)
      try await loadStatus()
    }
  }

  func syncNow() async {
    _ = await perform { try await sync(.manual) }
  }

  private func loadConfiguration() async throws {
    let current = try await service.configuration()
    if configuration?.url != current.url || configuration?.username != current.username {
      device = nil
      schedule = nil
      devices = nil
      conflicts = []
    }
    configuration = current
  }

  private func loadStatus() async throws {
    guard configuration?.configured == true else { return }
    device = try await service.deviceStatus()
    schedule = try await service.scheduleStatus()
  }

  private func sync(_ trigger: IOSSettingsWebDAV.Trigger) async throws {
    let result = try await service.scheduled(trigger)
    if let report = result.report {
      if report.success?.downloaded == true { publishPreferences() }
      conflicts = report.success?.conflicts ?? []
      error = nil
    }
    schedule = result.status
    nextCheck = now().advanced(by: .milliseconds(Int64(clamping: result.next_check_ms)))
    device = try await service.deviceStatus()
  }

  private func observe() {
    observer?.cancel()
    observer = nil
    observedRevision = nil
    guard foreground else { return }
    observer = Task { [weak self] in
      while !Task.isCancelled {
        guard await self?.poll() == true else { return }
        do { try await Task.sleep(for: .seconds(5)) }
        catch { return }
      }
    }
  }

  /// 五秒只检查连接修订号，网络间隔使用共享调度器上次给出的时间。
  func poll() async -> Bool {
    guard !working else { return true }
    _ = await perform(clearError: false) {
      try await loadConfiguration()
      guard configuration?.configured == true, !Task.isCancelled else { return }
      if device == nil { try await loadStatus() }
      guard let revision = configuration?.revision, device?.device_id != nil, !Task.isCancelled else { return }
      let trigger: IOSSettingsWebDAV.Trigger
      if observedRevision == nil {
        trigger = .opened
      } else if observedRevision != revision {
        trigger = .localChange
      } else if let nextCheck, now() >= nextCheck {
        trigger = .periodic
      } else {
        return
      }
      busy = true
      try await sync(trigger)
      observedRevision = revision
    }
    return configuration?.configured == true && device?.device_id != nil
  }

  private func perform(clearError: Bool = true, _ body: () async throws -> Void) async -> Bool {
    guard !working else { return false }
    working = true
    if clearError {
      busy = true
      error = nil
    }
    defer {
      working = false
      busy = false
    }
    do {
      try await body()
      return true
    } catch is CancellationError {
      return false
    } catch {
      self.error = (error as? IOSSettingsWebDAV.Failure ?? .init(code: "invalid_response")).localizedDescription
      return false
    }
  }
}
