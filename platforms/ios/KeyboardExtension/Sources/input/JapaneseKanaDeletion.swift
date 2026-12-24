import Foundation

/// 日语九键的删除：键面上的一个假名背后是一串罗马字（ち 是 `chi`），Engine 的退格一次删一个字母，这里接着删到读音末尾不再挂着字母，用户看到的是删掉一个假名。
enum JapaneseKanaDeletion {
  /// 一次最多退几格：最长的一串是小假名っ的 `xtsu`。
  static let longestStroke = 4

  /// 读音末尾还挂着没拼成假名的罗马字，也就是一个假名删到了一半。
  static func endsWithPendingRomaji(_ displayReading: String) -> Bool {
    guard let last = displayReading.unicodeScalars.last else { return false }
    return last == "'" || ("a"..."z").contains(last) || ("A"..."Z").contains(last)
  }

  /// 这一份快照之后还要不要接着退格。光标被移到组字中间时，末尾的字母与刚删的那一格无关；本地模式里的字母是用户自己打的。
  static func continues(after snapshot: MetasequoiaInputSnapshot) -> Bool {
    snapshot.isHandled && !snapshot.isInLocalMode
      && snapshot.caretPosition == snapshot.editingText.utf8.count
      && endsWithPendingRomaji(snapshot.displayReading)
  }
}

extension MetasequoiaInputSessionBridge {
  /// 退掉一整个假名，返回最后一次退格的快照。没有组字时与 `handleBackspace()` 相同，由键盘去删文档里的字。
  func deleteKana() -> MetasequoiaInputSnapshot {
    var snapshot = handleBackspace()
    var strokes = 1
    while strokes < JapaneseKanaDeletion.longestStroke, JapaneseKanaDeletion.continues(after: snapshot) {
      snapshot = handleBackspace()
      strokes += 1
    }
    return snapshot
  }
}
