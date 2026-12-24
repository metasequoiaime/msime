import UIKit

/// 云候选、AI 候选晚一步到时，候选条留在用户已经滑到的地方：记下眼前第一个词块是哪个候选、离左边多远，换上新列表后把它放回原处。用户自己的输入（打字、翻页、选拼音）不经过这里，照旧回到开头。
@MainActor
struct CandidateScrollAnchor {
  private let index: Int
  private let candidate: String
  private let source: Int?
  /// 词块左边离可视区左边的距离，被滑出去一部分时是负数。
  private let inset: CGFloat

  /// 候选条在开头时没有位置要留，返回 nil，新列表从头显示。
  init?(scroll: UIScrollView, chips: [KeyboardKeyButton], candidates: [String], sources: [Int]) {
    let left = scroll.contentOffset.x
    guard left > 0.5 else { return nil }
    let count = min(chips.count, candidates.count)
    guard let first = (0..<count).first(where: {
      !chips[$0].isHidden && chips[$0].convert(chips[$0].bounds, to: scroll).maxX > left
    }) else { return nil }
    index = first
    candidate = candidates[first]
    source = sources.indices.contains(first) ? sources[first] : nil
    inset = chips[first].convert(chips[first].bounds, to: scroll).minX - left
  }

  /// 同一个候选在新列表里的位置。同一个词来自不同来源算两个候选；位置没变时优先认原来那一格。
  func position(candidates: [String], sources: [Int]) -> Int? {
    func matches(_ offset: Int) -> Bool {
      candidates[offset] == candidate && (sources.indices.contains(offset) ? sources[offset] : nil) == source
    }
    if candidates.indices.contains(index), matches(index) { return index }
    return candidates.indices.first { matches($0) }
  }

  /// 新列表画好之后调用。那个候选不在这一页了就回到开头；位置没变时不碰滚动，惯性滑动不会被打断。
  func restore(scroll: UIScrollView, chips: [KeyboardKeyButton], candidates: [String], sources: [Int]) {
    scroll.layoutIfNeeded()
    var target: CGFloat = 0
    if let offset = position(candidates: candidates, sources: sources), chips.indices.contains(offset),
       !chips[offset].isHidden {
      let chip = chips[offset]
      let furthest = max(0, scroll.contentSize.width - scroll.bounds.width)
      target = min(max(0, chip.convert(chip.bounds, to: scroll).minX - inset), furthest)
    }
    guard abs(scroll.contentOffset.x - target) > 0.5 else { return }
    scroll.setContentOffset(CGPoint(x: target, y: 0), animated: false)
  }
}
