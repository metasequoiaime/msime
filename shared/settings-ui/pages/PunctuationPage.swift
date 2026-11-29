import SwiftUI

/// 「标点」组。现在只有「保留英文的标点」（#11890）：标点契约 `preserveEnglish` 段的 21 个键按契约顺序逐个开关，每行画出这个键和它在中文标点下原本出的字；写进偏好的集合也按契约顺序，全部取消时删掉这个键。
struct PunctuationPage: View {
  @ObservedObject var store: PreferenceDocumentStore
  let controls: SettingsControls

  static let preserveEnglishTitle = "保留英文的标点"
  static let preserveEnglishInfo = "选中的键在中文标点下照样输出英文标点，其余键不变"

  private var preserved: [String] { store.value(SettingsKey.preserveEnglishPunctuation) as? [String] ?? [] }

  var body: some View {
    Form {
      if let control = controls.control(SettingsKey.preserveEnglishPunctuation), control.offered {
        Section {
          ForEach(controls.preserveEnglishKeys) { key in
            ToggleRow(subject: "\(key.ascii) 保留英文，原为 \(key.chinese)", enabled: control.enabled, isOn: binding(key.key)) {
              HStack(spacing: 16) {
                Text(key.ascii).font(.body.monospaced()).frame(minWidth: 18, alignment: .leading)
                Text(key.chinese).foregroundStyle(.secondary)
              }
            }
            .accessibilityIdentifier("preserveEnglish.\(key.key)")
          }
        } header: {
          InfoTitle(title: Self.preserveEnglishTitle, info: Self.preserveEnglishInfo)
        }
      }
      if let failure = store.saveFailure {
        Section { Text(failure).foregroundStyle(.red) }
      }
    }
    .formStyle(.grouped)
  }

  private func binding(_ key: String) -> Binding<Bool> {
    Binding(get: { preserved.contains(key) }, set: { on in
      let next = controls.preservedEnglish(preserved, setting: key, to: on)
      store.write(SettingsKey.preserveEnglishPunctuation, next.isEmpty ? nil : next)
    })
  }
}
