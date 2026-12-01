import XCTest

/// 键盘自家的「最近一次删除」记录：只给批量删除兜底，撤销时先校验输入框和删除后的文档状态，
/// 对不上就放弃恢复，宁可少撤一次也不把旧文字插到新位置。
final class KeyboardUndoDeletionTests: XCTestCase {
  private let document = UUID()

  private func deletion(text: String = "hello", before: String = "", after: String = "尾",
                        document: UUID? = nil) -> KeyboardUndoDeletion {
    KeyboardUndoDeletion(text: text, document: document ?? self.document,
                         afterContext: before, afterSuffix: after)
  }

  func testEmptyTextIsNotWorthRestoring() {
    XCTAssertFalse(deletion(text: "").isValid)
    XCTAssertTrue(deletion(text: "a").isValid)
  }

  func testStillMatchesRequiresSameDocumentAndUnchangedContext() {
    let record = deletion(before: "前", after: "尾")
    XCTAssertTrue(record.stillMatches(before: "前", after: "尾", document: document))
    XCTAssertFalse(record.stillMatches(before: "前", after: "尾", document: UUID()), "换了输入框不恢复")
    XCTAssertFalse(record.stillMatches(before: "前", after: "尾", document: nil), "拿不到输入框 id 不恢复")
    XCTAssertFalse(record.stillMatches(before: "改过", after: "尾", document: document), "光标前又被编辑过不恢复")
    XCTAssertFalse(record.stillMatches(before: "前", after: "改过", document: document), "光标后又被编辑过不恢复")
  }

  func testRestoresTheWholeDeletedTextNotPerCharacter() {
    // 上滑清空一段中文后整段记录；恢复用的是 text 全文，而不是逐字拆分（那是宿主撤销栈的行为）。
    let record = deletion(text: "我在iPhone上使用水杉", before: "", after: "")
    XCTAssertEqual(record.text, "我在iPhone上使用水杉")
    XCTAssertTrue(record.stillMatches(before: "", after: "", document: document))
  }
}
