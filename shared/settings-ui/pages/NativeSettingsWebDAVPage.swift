import SwiftUI

@MainActor
struct NativeSettingsWebDAVPage: View {
  private typealias Service = NativeSettingsWebDAV
  let service: NativeSettingsWebDAV
  @ObservedObject var preferences: PreferenceDocumentStore

  @State private var configuration: Service.Configuration?
  @State private var device: Service.Device?
  @State private var schedule: Service.Schedule?
  @State private var devices: [Service.PendingDevice] = []
  @State private var conflicts: [String] = []
  @State private var error: String?
  @State private var busy = false
  @State private var editor = false
  @State private var clearConnection = false
  @State private var approving: Service.PendingDevice?

  var body: some View {
    Form {
      Section {
        if let configuration {
          if configuration.configured {
            LabeledContent("服务器地址", value: configuration.url)
            LabeledContent("账号", value: configuration.username)
          }
          Button(configuration.configured ? "编辑连接…" : "设置 WebDAV 网盘…") { editor = true }
            .disabled(busy)
            .accessibilityIdentifier("settingsWebDAVConfigure")
          if configuration.configured {
            Button("清除连接…", role: .destructive) { clearConnection = true }
              .disabled(busy)
          }
        } else if busy {
          ProgressView("正在读取…")
        } else {
          Button("重试") { Task { await reload() } }
        }
      } header: {
        heading("WebDAV 网盘", info: "用自己的网盘加密同步设置和可移植主题。连接独立于水杉账号。")
      }
      if configuration?.configured == true {
        deviceSection
        syncSection
      }
      if let error {
        Section { Text(error).foregroundStyle(.red) }
      }
    }
    .formStyle(.grouped)
    .task { await reload() }
    .sheet(isPresented: $editor) {
      if let configuration {
        NativeSettingsWebDAVEditor(
          saved: configuration,
          save: { connection in
            try await service.save(connection, replacing: configuration)
          },
          savedResult: { result in
            applyConfiguration(result)
            Task { await reload() }
          },
          conflicted: { Task { await reload() } }
        )
      }
    }
    .confirmationDialog("清除 WebDAV 连接？", isPresented: $clearConnection, titleVisibility: .visible) {
      Button("清除连接", role: .destructive) {
        guard let configuration else { return }
        Task {
          await perform {
            applyConfiguration(try await service.save(.init(), replacing: configuration))
          }
        }
      }
    } message: {
      Text("这台设备将停止通过该网盘同步设置。")
    }
    .alert("允许此设备？", isPresented: Binding(
      get: { approving != nil },
      set: { if !$0 { approving = nil } }
    ), presenting: approving) { pending in
      Button("取消", role: .cancel) {}
      Button("允许") { Task { await decide(pending.id, approve: true) } }
    } message: { pending in
      Text("请核对 \(pending.name) 上显示的核对码 \(pending.code)。")
    }
  }

  private var deviceSection: some View {
    Section {
      if let code = device?.code {
        LabeledContent {
          Text(code).monospaced().textSelection(.enabled)
        } label: {
          Text("本机核对码")
        }
      }
      if let device {
        let needsRegistration = device.device_id == nil
        Button(needsRegistration ? "登记此设备" : "刷新设备") {
          Task {
            await perform {
              devices = try await service.devices(register: needsRegistration).awaitingApproval
              try await reloadStatus()
            }
          }
        }
        .disabled(busy)
      } else {
        Button("重新读取设备") { Task { await reload() } }
          .disabled(busy)
      }
      ForEach(devices) { pending in
        VStack(alignment: .leading, spacing: 6) {
          LabeledContent(pending.name, value: pending.code)
          HStack {
            Button("允许…") { approving = pending }
            Button("拒绝", role: .destructive) { Task { await decide(pending.id, approve: false) } }
          }
          .disabled(busy)
        }
      }
    } header: {
      heading("设备", info: "在已经获准的设备上核对新设备的核对码，然后允许对应设备。")
    }
  }

  private var syncSection: some View {
    Section {
      LabeledContent("同步状态", value: status)
      if !conflicts.isEmpty {
        LabeledContent("冲突字段", value: conflicts.joined(separator: "、"))
      }
      Button("立即同步") {
        Task {
          await perform {
            let result = try await service.syncNow()
            schedule = result.status
            conflicts = result.report?.report?.conflicts ?? []
            if let code = result.report?.error, code != result.status.last_error {
              error = Service.statusMessage(code)
            }
            if result.report?.report?.downloaded == true { await preferences.refreshIfChanged() }
          }
        }
      }
      .disabled(busy || device?.approved != true)
    } header: {
      heading("同步", info: "使用水杉输入法时会自动同步。其他设备修改同一字段时会保留双方改动。")
    }
  }

  private var status: String {
    if busy { return "正在处理…" }
    guard let device else { return "设备状态未读取" }
    guard device.device_id != nil else { return "尚未登记此设备" }
    guard device.approved else { return "等待其他设备批准" }
    if let code = schedule?.last_error { return Service.statusMessage(code) }
    if let limit = schedule?.budget_wait_until, Double(limit) / 1_000 > Date().timeIntervalSince1970 {
      return "等待网盘请求额度恢复"
    }
    if schedule?.pending_changes == true { return "有待同步的改动" }
    if let time = schedule?.last_success_ms {
      return Date(timeIntervalSince1970: Double(time) / 1_000).formatted(date: .abbreviated, time: .shortened)
    }
    return "尚未同步"
  }

  private func heading(_ title: String, info: String) -> some View {
    HStack(spacing: 4) {
      Text(title)
      InfoTip(text: info, subject: title)
    }
  }

  private func applyConfiguration(_ result: Service.Configuration) {
    if configuration?.url != result.url || configuration?.username != result.username || !result.configured {
      device = nil
      schedule = nil
      devices = []
      conflicts = []
    }
    configuration = result
  }

  private func reload() async {
    await perform {
      let result = try await service.configuration()
      applyConfiguration(result)
      if result.configured { try await reloadStatus() }
    }
  }

  private func reloadStatus() async throws {
    device = try await service.device()
    schedule = try await service.schedule()
    if device?.approved != true { devices = [] }
  }

  private func decide(_ id: String, approve: Bool) async {
    await perform {
      devices = try await service.decide(id, approve: approve).awaitingApproval
      try await reloadStatus()
    }
  }

  private func perform(_ operation: () async throws -> Void) async {
    guard !busy else { return }
    busy = true
    error = nil
    defer { busy = false }
    do {
      try await operation()
    } catch {
      let code = (error as? NativeSettingsFailure)?.code ?? "rust_client_invalid_response"
      if code == "conflict", let latest = try? await service.configuration() {
        applyConfiguration(latest)
      }
      self.error = Service.statusMessage(code)
    }
  }
}

@MainActor
private struct NativeSettingsWebDAVEditor: View {
  typealias Service = NativeSettingsWebDAV
  @Environment(\.dismiss) private var dismiss
  @State private var connection: Service.Connection
  @State private var saving = false
  @State private var stale = false
  @State private var error: String?
  private let saved: Service.Configuration
  private let save: (Service.Connection) async throws -> Service.Configuration
  private let savedResult: (Service.Configuration) -> Void
  private let conflicted: () -> Void

  init(saved: Service.Configuration, save: @escaping (Service.Connection) async throws -> Service.Configuration,
       savedResult: @escaping (Service.Configuration) -> Void, conflicted: @escaping () -> Void) {
    self.saved = saved
    self.save = save
    self.savedResult = savedResult
    self.conflicted = conflicted
    _connection = State(initialValue: .init(url: saved.url, username: saved.username))
  }

  var body: some View {
    VStack(spacing: 0) {
      Form {
        TextField("HTTPS 地址", text: $connection.url)
          .accessibilityIdentifier("settingsWebDAVURL")
        TextField("账号", text: $connection.username)
          .accessibilityIdentifier("settingsWebDAVUsername")
        SecureField(
          "应用密码", text: $connection.password,
          prompt: Text(connection.keepsPassword(from: saved) ? "沿用已保存密码" : "")
        )
        .accessibilityIdentifier("settingsWebDAVPassword")
        if let error { Text(error).foregroundStyle(.red) }
      }
      .formStyle(.grouped)
      .disabled(saving)
      Divider()
      HStack {
        Spacer()
        Button("取消") { dismiss() }
          .keyboardShortcut(.cancelAction)
          .disabled(saving)
        Button("保存") { Task { await saveConnection() } }
          .keyboardShortcut(.defaultAction)
          .disabled(saving || stale || !connection.canSave(replacing: saved))
          .accessibilityIdentifier("settingsWebDAVSave")
      }
      .padding()
    }
    .frame(width: 480)
    .interactiveDismissDisabled(saving)
  }

  private func saveConnection() async {
    guard !saving else { return }
    saving = true
    defer { saving = false }
    do {
      savedResult(try await save(connection))
      dismiss()
    } catch {
      let code = (error as? NativeSettingsFailure)?.code ?? "rust_client_invalid_response"
      self.error = Service.statusMessage(code)
      if code == "conflict" {
        stale = true
        conflicted()
      }
    }
  }
}
