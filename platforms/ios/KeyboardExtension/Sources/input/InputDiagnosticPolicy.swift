/// 引擎诊断在键盘上怎么显示。引擎的原文是英文（`crates/engine/src/diagnostics.rs`），两张表与 Android 的 `InputDiagnosticPolicy.java` 逐条相同，由 `scripts/test-mobile-engine-diagnostics.py` 比对。
enum InputDiagnosticPolicy {
  /// 学习、调频、排位没存进去：字已经上屏，用户做不了什么，不占候选条。
  static let silent: Set<String> = [
    "English word could not be learned.",
    "Unable to persist candidate frequency adjustment.",
    "English candidate frequency could not be persisted.",
    "Unable to persist the pinned candidate.",
    "Unable to persist candidate removal.",
    "Unable to persist candidate position.",
    "Unable to persist the composed phrase.",
    "Unable to persist the selected sentence.",
    "Typo correction could not be persisted.",
    "Autocorrect preference could not be persisted.",
    "Unable to persist the pick transition.",
    "Unable to persist personal context.",
    "Unable to persist nine-key candidate frequency adjustment.",
    "Unable to persist nine-key candidate removal.",
    "Unable to persist nine-key candidate position.",
  ]

  /// 本地模式的数据不可用：译成中文。
  static let chinese: [String: String] = [
    "Quick phrase database is unavailable.": "快捷短语数据不可用",
    "Quick phrase database could not be queried.": "快捷短语查询失败",
    "Emoji database is unavailable.": "表情数据不可用",
    "Emoji database could not be queried.": "表情查询失败",
    "Kaomoji database is unavailable.": "颜文字数据不可用",
    "Kaomoji database could not be queried.": "颜文字查询失败",
    "Super-jianpin database is unavailable.": "超级简拼数据不可用",
    "Super-jianpin database could not be queried.": "超级简拼查询失败",
  ]

  /// 候选条上该显示的文字；nil 是不显示。表外的诊断原样返回。
  static func displayText(_ diagnostic: String?) -> String? {
    guard let diagnostic, !silent.contains(diagnostic) else { return nil }
    return chinese[diagnostic] ?? diagnostic
  }
}
