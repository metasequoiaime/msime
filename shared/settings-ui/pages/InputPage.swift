import SwiftUI

/// 「输入」组：每个方案或功能一节，各节自己按 Rust 的 `offered` 决定出不出现。「反引号后按部件拼音筛选」（#11804）写 `quanpin_helpcode.component_filter_backtick`，补丁只带这一个字段，同一对象里的辅助码开关和码表不动，缺键读作关，Rust 存盘时也不把关写进文档；五笔自造词位置（#11863）的节放在 `WubiPhrasePlacementSection`。
struct InputPage: View {
  @ObservedObject var store: PreferenceDocumentStore
  let controls: SettingsControls

  static let componentFilterTitle = "反引号后按部件拼音筛选"
  /// 与 iOS `HelpcodeSettingsView.componentFilterInfo` 同义，去掉触屏键盘那一句：桌面键盘的反引号就是这个触发键。
  static let componentFilterInfo = "全拼拼完后输入反引号，再输入字的部件拼音，只留下由这些部件组成的字，如 cheng`chong 得 蛏。多字词看最后一个字。不用辅助码表"

  private struct AutocorrectRow: Identifiable {
    let id: String
    let title: String
    let info: String
  }

  private static let autocorrectRows = [
    AutocorrectRow(id: SettingsKey.quanpinAutocorrectNeighbor, title: "邻键误触",
                   info: "纠正按到相邻键的情况，例如 kia → jia"),
    AutocorrectRow(id: SettingsKey.quanpinAutocorrectTransposition, title: "字母换位",
                   info: "纠正相邻字母顺序颠倒，例如 agn → ang"),
    AutocorrectRow(id: SettingsKey.quanpinAutocorrectMissing, title: "漏打字母",
                   info: "补上漏打的字母，包括音节末尾，例如 shng → shang 或 on → ong"),
    AutocorrectRow(id: SettingsKey.quanpinAutocorrectExtra, title: "多打字母",
                   info: "去掉多打的字母，例如 shangg → shang"),
  ]

  var body: some View {
    Form {
      if SettingsKey.quanpinAutocorrect.contains(where: controls.offers) {
        Section("全拼纠错") {
          ForEach(Self.autocorrectRows) { row in
            if let control = controls.control(row.id), control.offered, let effective = control.effectiveValue {
              ToggleRow(title: row.title, info: row.info, enabled: control.enabled,
                        isOn: Binding(get: { store.value(row.id) as? Bool ?? effective },
                                      set: { store.writeQuanpinAutocorrect(row.id, $0) }))
                .accessibilityIdentifier(row.id)
            }
          }
        }
      }
      if let control = controls.control(SettingsKey.componentFilterBacktick), control.offered {
        Section {
          ToggleRow(title: Self.componentFilterTitle, info: Self.componentFilterInfo, enabled: control.enabled,
                    isOn: toggle(SettingsKey.componentFilterBacktick))
            .accessibilityIdentifier("quanpin.componentFilterBacktick")
        }
      }
      if let control = controls.control(SettingsKey.candidateCorrectionDisplay), control.offered {
        Section {
          SelectRow(title: "候选纠错标注", info: "选择拼音纠错候选是否显示星号和括号中的原始拼写。辅助码和其他注释仍照常显示。", enabled: control.enabled,
                    options: [.init(value: "full", title: "完整标注"), .init(value: "marker", title: "仅显示星号"), .init(value: "hidden", title: "关闭")],
                    selection: correctionDisplay)
            .accessibilityIdentifier("candidateCorrectionDisplay")
        }
      }
      WubiPhrasePlacementSection(store: store, controls: controls)
      if let failure = store.saveFailure {
        Section { Text(failure).foregroundStyle(.red) }
      }
    }
    .formStyle(.grouped)
  }

  var correctionDisplay: Binding<String> {
    let key = SettingsKey.candidateCorrectionDisplay
    return Binding(get: { store.value(key) as? String ?? "full" }, set: { store.write(key, $0 == "full" ? nil : $0) })
  }

  private func toggle(_ key: String) -> Binding<Bool> {
    Binding(get: { store.value(key) as? Bool ?? false }, set: { store.write(key, $0) })
  }
}
