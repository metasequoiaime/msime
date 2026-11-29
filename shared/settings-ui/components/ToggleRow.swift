import SwiftUI

/// 开关行：标题（可带「?」）在左，开关在右。
///
/// `enabled` 为假时只禁用开关、标签变淡，标题旁的「?」照样能点开：说明往往正是在讲这一项为什么现在不能用（#10708）。不要对整行用 `.disabled`，那会连「?」一起禁用。
struct ToggleRow<Label: View>: View {
  /// 开关的读屏名称。
  let subject: String
  var info: String?
  var enabled = true
  @Binding var isOn: Bool
  private let label: Label

  init(subject: String, info: String? = nil, enabled: Bool = true, isOn: Binding<Bool>, @ViewBuilder label: () -> Label) {
    self.subject = subject
    self.info = info
    self.enabled = enabled
    _isOn = isOn
    self.label = label()
  }

  var body: some View {
    HStack(spacing: 8) {
      HStack(spacing: 4) {
        label
        if let info { InfoTip(text: info, subject: subject) }
      }
      Spacer(minLength: 12)
      Toggle(subject, isOn: $isOn)
        .labelsHidden()
        .toggleStyle(.switch)
        .disabled(!enabled)
        .opacity(enabled ? 1 : 0.5)
    }
    .accessibilityElement(children: .contain)
  }
}

extension ToggleRow where Label == Text {
  init(title: String, info: String? = nil, enabled: Bool = true, isOn: Binding<Bool>) {
    self.init(subject: title, info: info, enabled: enabled, isOn: isOn) { Text(title) }
  }
}
