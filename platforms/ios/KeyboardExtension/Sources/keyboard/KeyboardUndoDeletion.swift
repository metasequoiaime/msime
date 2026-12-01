import Foundation

/// 键盘自己记下的「最近一次删除」，给滑动撤销动作兜底。
///
///  iOS 的 `UITextDocumentProxy` 没有公开的撤销接口：滑动撤销只能试着取宿主的 `undoManager`，
///  而多数输入框在键盘扩展进程里拿不到它（见 `performHistoryAction`）。对「上滑清空」「横滑连续删除」
///  「剪切」这些一次删掉多个字的动作，宿主即便有撤销栈也常把它们拆成逐字多条，撤一次只回一个字。
///  这里给这些批量删除单独记一份，撤销时整段写回，作为宿主动作之外的补充出口。
///
///  只记正文删除（光标前的文字），不记组字：组字的取消走引擎命令、不涉及宿主正文，重打回组字的逻辑
///  已由横滑自身处理（`KeyboardViewController+BackspaceSwipe.swift`）。单个 ⌫ 点按也不记——那是
///  宿主撤销栈最擅长的场景，键盘接管反而会与宿主历史错位。
struct KeyboardUndoDeletion: Equatable {
  /// 被删掉的文字，恢复时整段插回删除发生的位置。
  let text: String
  /// 删除发生在哪个输入框；换了输入框就不再恢复，免得把文字写到别处。
  let document: UUID?
  /// 删除后光标前的文字。恢复前拿它比对，发现用户又编辑过就放弃，避免把旧文字插到新位置。
  let afterContext: String
  /// 删除后光标后的文字，同样用于比对。
  let afterSuffix: String

  /// 只有非空文本才值得记；纯空白的清空会让恢复变成往空框里塞空格，没有意义。
  var isValid: Bool { !text.isEmpty }

  /// 删除之后用户有没有再改过文档。宿主只给光标附近上下文，长文可能被截断，所以这是尽力而为的校验：
  /// 前后文对不上就放弃恢复，宁可少撤一次，也不把文字插到错误的位置。
  func stillMatches(before: String, after: String, document: UUID?) -> Bool {
    guard let document, self.document == document else { return false }
    return before == afterContext && after == afterSuffix
  }
}
