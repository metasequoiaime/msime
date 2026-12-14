import SwiftUI

struct SettingsWebDAVView: View {
  @ObservedObject var center = SettingsWebDAVCenter.shared
  @State private var clearing = false
  @State private var approving: BackendAccountClient.ClipboardDevice?

  var body: some View {
    Form {
      Section {
        if let saved = center.configuration {
          NavigationLink {
            SettingsWebDAVEditor(center: center, saved: saved)
          } label: {
            SettingsRowLabel(title: saved.configured ? "编辑连接" : "设置 WebDAV 网盘",
                             detail: nil, symbol: "square.and.pencil")
          }
          .disabled(center.busy)
          .accessibilityIdentifier("settingsWebDAVConfigure")
          if saved.configured {
            SettingsFactRow(title: "服务器地址", detail: saved.url, symbol: "server.rack")
            SettingsFactRow(title: "账号", detail: saved.username, symbol: "person")
            Button("清除连接", role: .destructive) { clearing = true }
              .disabled(center.busy)
              .accessibilityIdentifier("settingsWebDAVClearConnection")
          }
        } else if center.error != nil {
          Button("重试") { Task { await center.reload() } }
        } else {
          ProgressView()
        }
      } header: {
        DesignSectionHeader(subject: "WebDAV 网盘", info: "用自己的网盘加密同步设置和可移植主题。连接不依赖水杉账号。") {
          SettingsGroupHeader(title: "WebDAV 网盘")
        }
      }
      .designRow()
      if center.configuration?.configured == true {
        deviceSection
        syncSection
      }
    }
    .designPage()
    .navigationTitle("WebDAV 设置同步")
    .settingsStatus(busy: center.busy, message: center.error)
    .task { await center.reload() }
    .alert("清除 WebDAV 连接？", isPresented: $clearing) {
      Button("取消", role: .cancel) { }
      Button("清除", role: .destructive) {
        guard let saved = center.configuration else { return }
        Task { await center.save(.init(url: "", username: "", password: ""), replacing: saved) }
      }
    } message: {
      Text("这台设备将停止通过该网盘同步设置。")
    }
    .confirmationDialog("允许此设备？", isPresented: Binding(
      get: { approving != nil },
      set: { if !$0 { approving = nil } }
    ), presenting: approving) { device in
      Button("允许") { Task { await center.decideDevice(device.id, approve: true) } }
    } message: { device in
      Text("请核对 \(device.name) 上显示的核对码 \(device.code)。")
    }
  }

  private var deviceSection: some View {
    Section {
      if let device = center.device {
        if let code = device.code {
          SettingsFactRow(title: "本机核对码", detail: code, symbol: "number")
        }
        if device.device_id == nil {
          Button("登记此设备") { Task { await center.readDevices(register: true) } }
            .disabled(center.busy)
            .accessibilityIdentifier("settingsWebDAVRegister")
        } else {
          Button("刷新设备") { Task { await center.readDevices(register: false) } }
            .disabled(center.busy)
            .accessibilityIdentifier("settingsWebDAVRefreshDevices")
        }
      }
      ForEach(center.devices?.awaitingApproval ?? []) { device in
        VStack(alignment: .leading, spacing: 8) {
          Text(device.name)
          Text(device.code).font(.subheadline.monospaced()).foregroundStyle(.secondary)
          HStack {
            Button("允许") { approving = device }
            Button("拒绝", role: .destructive) {
              Task { await center.decideDevice(device.id, approve: false) }
            }
          }
          .buttonStyle(.borderless)
          .disabled(center.busy)
        }
      }
    } header: {
      DesignSectionHeader(subject: "设备", info: "在已经获准的设备上核对新设备的核对码，然后允许对应设备。") {
        SettingsGroupHeader(title: "设备")
      }
    }
    .designRow()
  }

  private var syncSection: some View {
    Section {
      SettingsFactRow(title: "同步状态", detail: statusLine, symbol: "arrow.triangle.2.circlepath")
      if !center.conflicts.isEmpty {
        SettingsFactRow(title: "冲突字段", detail: center.conflicts.joined(separator: "、"), symbol: "exclamationmark.triangle")
      }
      Button("立即同步") { Task { await center.syncNow() } }
        .disabled(center.busy || center.device?.approved != true)
        .accessibilityIdentifier("settingsWebDAVSyncNow")
    } header: {
      DesignSectionHeader(subject: "同步", info: "设置保存后会在应用前台自动同步。其他设备修改同一字段时会保留双方改动。") {
        SettingsGroupHeader(title: "同步")
      }
    }
    .designRow()
  }

  private var statusLine: String {
    guard let device = center.device else { return "读取中…" }
    guard device.device_id != nil else { return "尚未登记此设备" }
    guard device.approved else { return "等待其他设备批准" }
    if let error = center.schedule?.last_error {
      return IOSSettingsWebDAV.Failure(code: error).localizedDescription
    }
    if let limit = center.schedule?.budget_wait_until,
       Double(limit) / 1_000 > Date().timeIntervalSince1970 {
      return "等待网盘请求额度恢复"
    }
    if center.schedule?.pending_changes == true { return "有待同步的改动" }
    if let timestamp = center.schedule?.last_success_ms {
      return Date(timeIntervalSince1970: Double(timestamp) / 1_000).formatted(date: .abbreviated, time: .shortened)
    }
    return "尚未同步"
  }
}

private struct SettingsWebDAVEditor: View {
  @Environment(\.dismiss) private var dismiss
  @ObservedObject var center: SettingsWebDAVCenter
  let saved: IOSSettingsWebDAV.Configuration
  @State private var url: String
  @State private var username: String
  @State private var password = ""

  init(center: SettingsWebDAVCenter, saved: IOSSettingsWebDAV.Configuration) {
    self.center = center
    self.saved = saved
    _url = State(initialValue: saved.url)
    _username = State(initialValue: saved.username)
  }

  private var connection: IOSSettingsWebDAV.Connection {
    .init(url: url, username: username, password: password)
  }

  var body: some View {
    Form {
      Section {
        TextField("服务器地址", text: $url)
          .keyboardType(.URL)
          .textInputAutocapitalization(.never)
          .autocorrectionDisabled()
          .accessibilityIdentifier("settingsWebDAVURL")
        TextField("账号", text: $username)
          .textInputAutocapitalization(.never)
          .autocorrectionDisabled()
          .accessibilityIdentifier("settingsWebDAVUsername")
        SecureField(connection.keepsPassword(from: saved) ? "应用密码（已保存）" : "应用密码", text: $password)
          .accessibilityIdentifier("settingsWebDAVPassword")
      } header: {
        DesignSectionHeader(subject: "连接", info: "填写网盘提供的 HTTPS WebDAV 地址。地址和账号相同时，留空应用密码会沿用本机保存的密码。") {
          SettingsGroupHeader(title: "连接")
        }
      }
      .designRow()
      Section {
        Button("保存") {
          Task {
            if await center.save(connection, replacing: saved) { dismiss() }
          }
        }
        .disabled(center.busy || url.isEmpty || username.isEmpty ||
                  (password.isEmpty && !connection.keepsPassword(from: saved)))
        .accessibilityIdentifier("settingsWebDAVSave")
      }
      .designRow()
    }
    .designPage()
    .navigationTitle("WebDAV 连接")
    .settingsStatus(busy: center.busy, message: center.error)
  }
}
