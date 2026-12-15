import SwiftUI

struct MacLearningSyncView: View {
  @Environment(\.dismiss) private var dismiss
  @StateObject private var model: MacLearningSyncModel
  @State private var confirmation: Confirmation?

  private enum Confirmation {
    case enable, disable, approve(BackendRustLearningSync.Devices.Device)
    case remove(BackendRustLearningSync.Devices.Device), reset

    var title: String {
      switch self {
      case .enable: return "开启输入习惯同步？"
      case .disable: return "关闭输入习惯同步？"
      case .approve: return "允许这台设备？"
      case .remove: return "移除这台设备？"
      case .reset: return "重置输入习惯同步？"
      }
    }

    var message: String {
      switch self {
      case .enable:
        return "将同步内置词的调频、删除记录、置顶和固定候选。设备在上传前加密学习数据。选词记录、拼写纠错、打字统计和私人输入不会同步。新设备须核对后允许。"
      case .disable:
        return "这台设备会停止同步，并从云端删除本机副本。本机学习记录仍可使用。"
      case .approve(let device):
        return "请核对 \(device.name) 上显示的核对码 \(device.code)。"
      case .remove(let device):
        return "移除 \(device.name) 后会更换密钥，其他设备须重新获准。"
      case .reset:
        return "将删除云端加密副本并更换密钥。其他设备须重新获准，各设备的本机学习记录会保留。"
      }
    }
  }

  init(model: MacLearningSyncModel) {
    _model = StateObject(wrappedValue: model)
  }

  var body: some View {
    VStack(alignment: .leading, spacing: 16) {
      Text("输入习惯同步").font(.title2.bold())
      Form {
        if let schedule = model.schedule {
          Toggle("同步这台设备", isOn: Binding(get: { schedule.enabled }, set: { confirmation = $0 ? .enable : .disable }))
            .disabled(model.busy)
          if let devices = model.devices { deviceSection(devices, schedule: schedule) }
        }
        if model.busy { ProgressView().controlSize(.small) }
        if let message = model.message { Text(message).foregroundStyle(.secondary) }
        if model.needsRemoval { Button("重新删除云端副本") { model.changeEnabled(false) }.disabled(model.busy) }
        Button("刷新") { model.refresh() }.disabled(model.busy)
      }.formStyle(.grouped)
      HStack {
        Spacer()
        Button("关闭") { dismiss() }.keyboardShortcut(.cancelAction)
      }
    }
    .padding(20)
    .frame(width: 530, height: 520)
    .task { await model.observe() }
    .onDisappear { model.close() }
    .alert(confirmation?.title ?? "", isPresented: Binding(
      get: { confirmation != nil }, set: { if !$0 { confirmation = nil } }
    ), presenting: confirmation) { item in
      Button("取消", role: .cancel) {}.keyboardShortcut(.defaultAction)
      switch item {
      case .enable: Button("开启") { model.changeEnabled(true) }
      case .disable: Button("关闭同步", role: .destructive) { model.changeEnabled(false) }
      case .approve(let device): Button("允许") { model.changeDevice(["op": "approve", "device_id": device.id]) }
      case .remove(let device): Button("移除", role: .destructive) { model.changeDevice(["op": "remove", "device_id": device.id]) }
      case .reset: Button("重置", role: .destructive) { model.changeDevice(["op": "reset"]) }
      }
    } message: { item in Text(item.message) }
  }

  private func deviceSection(_ state: BackendRustLearningSync.Devices, schedule: BackendRustLearningSync.Schedule) -> some View {
    Section("设备") {
      if state.status == .pending {
        LabeledContent("等待已获准设备核对", value: state.code).monospacedDigit().textSelection(.enabled)
      }
      if let confirm = state.confirm {
        LabeledContent(confirm.approver_name, value: confirm.code).monospacedDigit().textSelection(.enabled)
        Text("请与批准设备上显示的核对码比较。")
        HStack {
          Button("一致") { answerConfirmation(confirm, matches: true) }
          Button("不一致") { answerConfirmation(confirm, matches: false) }
        }
      }
      if let approved = state.approved {
        LabeledContent("\(approved.name) 的反向核对码", value: approved.code).monospacedDigit().textSelection(.enabled)
      }
      if state.status == .ready {
        ForEach(state.devices.filter { !$0.current }) { device in
          LabeledContent(device.name) {
            if device.approved {
              Button("移除…") { confirmation = .remove(device) }
            } else {
              Button("允许…") { confirmation = .approve(device) }
              Button("拒绝") { model.changeDevice(["op": "reject", "device_id": device.id]) }
            }
          }
        }
        Button("立即同步") { model.syncNow() }
        if schedule.upload_paused { Button("恢复上传") { model.resumeUpload() } }
      }
      Button("重置同步…") { confirmation = .reset }
    }.disabled(model.busy)
  }

  private func answerConfirmation(_ confirmation: BackendRustLearningSync.Devices.Confirmation, matches: Bool) {
    model.changeDevice(["op": matches ? "confirm" : "deny", "key_id": confirmation.key_id,
                        "approver_device_id": confirmation.approver_device_id])
  }
}
