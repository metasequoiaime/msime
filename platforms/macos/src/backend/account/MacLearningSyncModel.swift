import Foundation
import SwiftUI

@MainActor
final class MacLearningSyncModel: ObservableObject {
  /// 开发期能力，开放前仍需完成各平台接线和应用商店隐私申报。
  static let available = false

  @Published private(set) var schedule: BackendRustLearningSync.Schedule?
  @Published private(set) var devices: BackendRustLearningSync.Devices?
  @Published private(set) var busy = false
  @Published private(set) var message: String?
  @Published private(set) var needsRemoval = false

  private let userID: String
  private let hostOptions: @MainActor () async throws -> [String: Any]
  private let account: BackendRustAccount?
  private let deviceName: String
  private var binding: BackendRustLearningSync?
  private var pending: Task<Void, Never>?
  private var roundOptions: [String: Any]?
  private var roundCancellation: Task<Void, Never>?
  private var visible = false

  init(userID: String, account: BackendRustAccount? = .shared,
       hostOptions: @escaping @MainActor () async throws -> [String: Any] = MacLearningSyncRuntime.options,
       deviceName: String = MacCloudClipboardDriver.deviceName) {
    self.userID = userID
    self.account = account
    self.hostOptions = hostOptions
    self.deviceName = deviceName
  }

  func observe() async {
    visible = true
    await refresh(automatic: true)?.value
    while !Task.isCancelled {
      do { try await Task.sleep(for: .seconds(1_800)) }
      catch { return }
      await refresh(automatic: true)?.value
    }
  }

  func close() {
    visible = false
    cancelRound()
  }

  @discardableResult func refresh(automatic: Bool = false) -> Task<Void, Never>? {
    perform { binding, options in
      self.schedule = try await binding.schedule(options)
      guard self.schedule?.enabled == true else { self.devices = nil; return }
      self.devices = try await binding.devices()
      if automatic && self.devices?.status == .ready {
        try await self.sync(binding, options: options, automatic: true)
      }
    }
  }

  func changeEnabled(_ enabled: Bool) {
    perform { binding, options in
      self.schedule = try await binding.schedule(options, enabled: enabled)
      if enabled {
        self.needsRemoval = false
        self.devices = try await binding.devices()
        if self.devices?.status == .ready {
          try await self.sync(binding, options: options, automatic: true)
        }
      } else {
        self.devices = nil
        self.needsRemoval = true
        try await binding.removeThisDevice()
        self.needsRemoval = false
      }
    }
  }

  func changeDevice(_ action: [String: String]) {
    perform { binding, options in
      let schedule = try await binding.schedule(options)
      self.schedule = schedule
      guard schedule.enabled else { self.devices = nil; return }
      self.devices = try await binding.devices(action)
    }
  }

  func syncNow() {
    perform { binding, options in try await self.sync(binding, options: options, automatic: false) }
  }

  func resumeUpload() {
    perform { binding, options in self.schedule = try await binding.resume(options) }
  }

  private func sync(_ binding: BackendRustLearningSync, options: [String: Any], automatic: Bool) async throws {
    let current = try await hostOptions()
    guard visible else { return }
    guard MacLearningSyncRuntime.canContinue(options, current) else {
      message = "请确认本机学习已开启，再刷新后同步。"
      return
    }
    roundOptions = current
    let monitor = Task {
      while !Task.isCancelled {
        do { try await Task.sleep(for: .seconds(1)) }
        catch { return }
        let current = try? await hostOptions()
        guard !Task.isCancelled else { return }
        if let current, MacLearningSyncRuntime.canContinue(options, current) { continue }
        cancelRound()
        message = "输入设置或词库已变化，本轮同步已取消。"
        return
      }
    }
    defer { monitor.cancel(); roundOptions = nil }
    let result = try await MacLocalDictionary.wakingInputSessions(acrossProcesses: true) {
      try await binding.sync(current, automatic: automatic)
    }
    schedule = result.status
    guard let round = result.round else {
      if result.skipped == "backoff" { message = "服务暂时限制同步，请稍后再试。" }
      return
    }
    let transfers = round.downloads + round.pending
    if round.upload_error != nil || transfers.contains(where: { ["merge_failed", "http", "undecryptable"].contains($0.outcome) }) {
      message = "部分数据同步失败。"
    } else if transfers.contains(where: { $0.outcome == "pending" }) {
      message = "词库正在使用。已下载的密文将在下一轮合并。"
    } else if transfers.contains(where: \.dictionary_mismatch) {
      message = "设备使用了不同的词库版本，候选顺序可能不同。"
    } else {
      message = "同步完成。"
    }
  }

  private func cancelRound() {
    guard let binding, let roundOptions, roundCancellation == nil else { return }
    pending?.cancel()
    roundCancellation = Task { try? await binding.cancel(roundOptions) }
  }

  @discardableResult private func perform(
    _ action: @escaping @MainActor (BackendRustLearningSync, [String: Any]) async throws -> Void
  ) -> Task<Void, Never>? {
    guard visible, !busy else { return nil }
    busy = true
    message = nil
    let task = Task {
      defer { busy = false; pending = nil }
      do {
        guard let account else { throw BackendRustClient.Failure.unavailable }
        let current = try await BackendRustLearningSync.bind(account, userID: userID, deviceName: deviceName)
        if let binding, !current.matches(binding) { throw BackendRustClient.Failure(code: "account_unauthorized") }
        binding = current
        guard visible else { return }
        let options = try await hostOptions()
        guard visible else { return }
        try await action(current, options)
      } catch is CancellationError {
      } catch {
        if needsRemoval {
          message = "本机已关闭同步，云端副本删除失败。"
        } else if (error as? BackendRustClient.Failure)?.code == "learning_disabled" {
          message = "请先在输入设置里开启本机学习。"
        } else {
          message = error.localizedDescription
        }
      }
      await roundCancellation?.value
      roundCancellation = nil
    }
    pending = task
    return task
  }
}
