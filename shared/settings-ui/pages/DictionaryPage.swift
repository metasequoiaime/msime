import SwiftUI

struct DictionaryPage: View {
  let openCollections: @MainActor () -> Bool
  @State private var openFailed = false

  var body: some View {
    Form {
      Section("本地词库") {
        Button("词库分组…") { openFailed = !openCollections() }
          .accessibilityIdentifier("openDictionaryCollections")
        if openFailed {
          Text("无法打开词库分组，请重新打开设置后重试。")
            .foregroundStyle(.red)
        }
      }
    }
    .formStyle(.grouped)
  }
}
