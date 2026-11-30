import SwiftUI

/// 「输入」组里的五笔一节。现在只有「自造词位置」（#11863）：Rust 只在本版本有五笔、五笔模式已加进输入法列表、并且学习开着时让这一行出现（`crates/client-core/src/preferences/controls.rs`），这里照着画。选「同码词后」（默认）时删掉这个键。
struct WubiPhrasePlacementSection: View {
  @ObservedObject var store: PreferenceDocumentStore
  let controls: SettingsControls

  static let header = "五笔"
  static let title = "自造词位置"
  static let info = "五笔造出的新词入库时排在同码已有词之前还是之后。只决定入库时的位置，之后照常按调频方式调整。"

  var body: some View {
    if let control = controls.control(SettingsKey.wubiPhrasePlacement), control.offered {
      Section(Self.header) {
        SelectRow(title: Self.title, info: Self.info, enabled: control.enabled,
                  options: WubiPhrasePlacement.allCases.map { SelectRow<WubiPhrasePlacement>.Option(value: $0, title: $0.title) }, selection: placement)
          .accessibilityIdentifier("wubiPhrasePlacementPicker")
      }
    }
  }

  private var placement: Binding<WubiPhrasePlacement> {
    Binding(get: { WubiPhrasePlacement(documentValue: store.value(SettingsKey.wubiPhrasePlacement)) },
            set: { store.write(SettingsKey.wubiPhrasePlacement, $0.documentValue) })
  }
}
