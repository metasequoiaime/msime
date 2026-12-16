import SwiftUI

/// 当前默认方案是 26 键全拼时显示四个独立的纠错开关。
struct QuanpinAutocorrectSettings: View {
  let document: [String: Any]?
  let footer: String?
  let save: (QuanpinAutocorrectPreference, Bool) -> Void

  var body: some View {
    DesignGroup(title: "拼音纠错", footer: footer) {
      row(.neighbor, title: "邻键误触", info: "纠正按到相邻键的情况，例如 kia → jia")
      DesignDivider()
      row(.transposition, title: "字母换位", info: "纠正相邻字母顺序颠倒，例如 agn → ang")
      DesignDivider()
      row(.missing, title: "漏打字母", info: "补上漏打的字母，包括音节末尾，例如 shng → shang 或 on → ong")
      DesignDivider()
      row(.extra, title: "多打字母", info: "去掉多打的字母，例如 shangg → shang")
    }
  }

  private func row(_ correction: QuanpinAutocorrectPreference, title: String, info: String) -> some View {
    DesignToggleRow(title: title, info: info, isOn: Binding(
      get: { correction.isEnabled(in: document) },
      set: { save(correction, $0) }
    ))
    .accessibilityIdentifier(correction.rawValue)
  }
}
