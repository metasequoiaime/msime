import UIKit

/// 只在同一个编辑器的同一个插入点重写键盘自己刚写的空格。上下文用进程内哈希比较。
struct DoubleSpacePeriodGesture {
  private struct Position: Equatable {
    let document: UUID
    let before: Int
    let after: Int?

    init?(in proxy: UITextDocumentProxy, before: String) {
      guard let document = KeyboardHostContext.documentIdentifier(for: proxy),
            proxy.selectedText?.isEmpty != false else { return nil }
      self.document = document
      self.before = before.hashValue
      after = proxy.documentContextAfterInput?.hashValue
    }
  }

  private var firstTap: (position: Position, time: UInt64)?

  mutating func reset() {
    firstTap = nil
  }

  static func contextBeforeInsertingSpace(in proxy: UITextDocumentProxy) -> String? {
    guard proxy.selectedText?.isEmpty != false else { return nil }
    return proxy.documentContextBeforeInput
  }

  mutating func arm(in proxy: UITextDocumentProxy, previousContext: String, at now: UInt64) {
    guard let before = proxy.documentContextBeforeInput, before != previousContext,
          before.unicodeScalars.last == " ", before.unicodeScalars.count > 1,
          let position = Position(in: proxy, before: before) else { return }
    firstTap = (position, now)
  }

  mutating func replacement(in proxy: UITextDocumentProxy, at now: UInt64, english: Bool) -> String? {
    defer { reset() }
    guard let firstTap, now >= firstTap.time,
          let before = proxy.documentContextBeforeInput,
          before.unicodeScalars.last == " ",
          let preceding = before.unicodeScalars.dropLast().last,
          Position(in: proxy, before: before) == firstTap.position else { return nil }
    return MetasequoiaInputSessionBridge.doubleSpacePeriod(
      elapsedMilliseconds: now - firstTap.time, preceding: preceding, english: english)
  }
}
