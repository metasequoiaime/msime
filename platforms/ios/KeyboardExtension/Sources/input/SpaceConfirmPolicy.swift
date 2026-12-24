import Foundation

/// 「空格确认」策略：决定存在可确认候选词时，轻点空格是沿用既有上屏路径，还是仅高亮选中目标候选词而不上屏。
enum SpaceConfirmPolicy {
  enum Action: Equatable {
    /// 走既有空格上屏（或无候选时输入普通空格）路径。
    case commitOrSpace
    /// 仅高亮选中指定下标的候选词，保持当前组字与候选状态，不向文档插入或提交任何文本。
    case highlightCandidate(Int)
  }

  /// 计算当前候选条上应高亮的候选下标：优先沿用已聚焦/高亮的候选，否则取首个默认候选；没有候选时为 nil。
  static func targetCandidateIndex(
    candidateCount: Int,
    highlightedFlags: [Bool],
    focusedIndex: Int? = nil
  ) -> Int? {
    guard candidateCount > 0 else { return nil }
    if let focusedIndex, focusedIndex >= 0, focusedIndex < candidateCount {
      return focusedIndex
    }
    if let engineIndex = highlightedFlags.prefix(candidateCount).firstIndex(of: true) {
      return engineIndex
    }
    return 0
  }

  /// 计算关闭「空格确认」后，本次轻点空格应切到的候选下标：
  /// 首次按空格高亮当前目标候选（通常为首选）；已有空格聚焦下标时顺移到下一个候选，到末尾后回卷到首项。
  static func nextCandidateIndex(
    candidateCount: Int,
    highlightedFlags: [Bool],
    focusedIndex: Int? = nil
  ) -> Int? {
    guard candidateCount > 0 else { return nil }
    if let focusedIndex, focusedIndex >= 0, focusedIndex < candidateCount {
      return (focusedIndex + 1) % candidateCount
    }
    if let engineIndex = highlightedFlags.prefix(candidateCount).firstIndex(of: true) {
      return engineIndex
    }
    return 0
  }

  /// 「空格确认」关闭且用户已通过空格高亮选中某个候选词时，继续输入新编码或标点前应先自动提交该候选词。
  static func autoCommitCandidateIndex(
    spaceConfirmEnabled: Bool,
    focusedIndex: Int?,
    candidateCount: Int
  ) -> Int? {
    guard !spaceConfirmEnabled,
          let focusedIndex,
          focusedIndex >= 0,
          focusedIndex < candidateCount
    else {
      return nil
    }
    return focusedIndex
  }

  /// 根据「空格确认」开关和当前候选状态决定空格键动作。
  static func action(
    spaceConfirmEnabled: Bool,
    hasActiveCandidates: Bool,
    candidateCount: Int,
    highlightedFlags: [Bool],
    focusedIndex: Int? = nil
  ) -> Action {
    guard !spaceConfirmEnabled, hasActiveCandidates,
          let index = nextCandidateIndex(
            candidateCount: candidateCount,
            highlightedFlags: highlightedFlags,
            focusedIndex: focusedIndex)
    else {
      return .commitOrSpace
    }
    return .highlightCandidate(index)
  }
}
