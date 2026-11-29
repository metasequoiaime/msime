import SwiftUI

/// 多选一的行：标题（可带「?」）在左，弹出菜单在右。
///
/// `enabled` 为假时只禁用弹出菜单，「?」照样能点开，规则与 `ToggleRow` 相同。
struct SelectRow<Value: Hashable>: View {
  struct Option: Identifiable {
    let value: Value
    let title: String
    var id: Value { value }
  }

  let title: String
  var info: String?
  var enabled = true
  let options: [Option]
  @Binding var selection: Value

  init(title: String, info: String? = nil, enabled: Bool = true, options: [Option], selection: Binding<Value>) {
    self.title = title
    self.info = info
    self.enabled = enabled
    self.options = options
    _selection = selection
  }

  var body: some View {
    HStack(spacing: 8) {
      InfoTitle(title: title, info: info)
      Spacer(minLength: 12)
      Picker(title, selection: $selection) {
        ForEach(options) { option in Text(option.title).tag(option.value) }
      }
      .labelsHidden()
      .fixedSize()
      .disabled(!enabled)
      .opacity(enabled ? 1 : 0.5)
    }
    .accessibilityElement(children: .contain)
  }
}
