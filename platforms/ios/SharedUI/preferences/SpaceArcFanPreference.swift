import Foundation

/// 空格弧形上滑扇形菜单的本机设置：十格各执行什么动作，以及格子底色的不透明度。
///
/// 存在 App Group，与 `CandidatePanelChipOpacityPreference` 一样只属 iOS 观感：手机键盘自己读，
/// 不写共享文档、不随账号同步。十格都是固定位置，默认值见 `defaultActionIDs`；用户可以在
/// 「键盘设置 → 手势 → 扇形菜单」里逐格换动作。动作 id 用 `LetterSwipeAction.rawValue`——扇形菜单和
/// 上下滑动共用同一套动作，可选清单直接取 `actionOptions`，不另立一套枚举。
enum SpaceArcFanPreference {
  static let enabledKey = "keyboard.spaceArcFan.enabled"
  static let actionsKey = "keyboard.spaceArcFan.actions"
  static let backgroundAlphaKey = "keyboard.spaceArcFan.backgroundAlpha"
  static var keys: [String] { [enabledKey, actionsKey, backgroundAlphaKey] }

  /// 出厂关闭：保留既有「空格上滑」手感（出厂为上屏候选译文，或用户自配的底行上滑动作）；需要时在「键盘设置 → 手势」里开启。
  static let defaultEnabled = false

  /// 默认十格（内圈五格在前）：内圈 剪切/复制/粘贴/全选/功能面板，外圈 候选译文/常用语/剪贴板/表情/切换中英文。
  /// id 是 `LetterSwipeAction` 的 rawValue，所以「候选译文」写 `commitTranslation`（与上下滑动同一个动作）。
  static let defaultActionIDs = [
    "cut", "copy", "paste", "selectAll", "functionPanel",
    "commitTranslation", "phrases", "clipboard", "emoji", "language",
  ]

  /// 格子底色不透明度，按百分比存 0–100；80 是出厂值。
  static let defaultBackgroundPercent = 80
  static let backgroundPercentRange = 30...100
  static let backgroundPercentStep = 5

  /// 设置页里可选的十格动作：与上下滑动同一套 `LetterSwipeAction`，只去掉两样在扇形里没有落点的——
  /// `symbol` 要具体按键自己的角标符号（扇形不挂在某个键上），`text` 要逐格填文本（扇形一格只有一个动作）。
  static let actionOptions: [LetterSwipeAction] = LetterSwipeAction.allCases.filter {
    $0 != .symbol && $0 != .text
  }

  /// 合法的动作 id 集合，读写时都按它校验。
  private static let allowedIDs = Set(actionOptions.map(\.rawValue))

  static var defaults: UserDefaults { InputSchemePreference.appGroupDefaults }

  /// 把一段存储值规范化：长度或内容不合法时整份回到出厂值。
  /// 不做部分接受——半张表会把动作错配到别的格子。
  static func normalized(_ raw: String) -> [String] {
    let ids = raw.split(separator: ",", omittingEmptySubsequences: false).map(String.init)
    guard ids.count == defaultActionIDs.count, ids.allSatisfy(allowedIDs.contains) else {
      return defaultActionIDs
    }
    return ids
  }

  /// 十格动作 id。
  static var actions: [String] {
    get {
      guard let stored = defaults.string(forKey: actionsKey) else { return defaultActionIDs }
      return normalized(stored)
    }
    set {
      guard newValue.count == defaultActionIDs.count, newValue.allSatisfy(allowedIDs.contains) else { return }
      defaults.set(newValue.joined(separator: ","), forKey: actionsKey)
    }
  }

  /// 背景不透明度百分比，范围外的存储值按出厂值读。
  static var backgroundPercent: Int {
    get {
      let raw = defaults.object(forKey: backgroundAlphaKey) as? Int ?? defaultBackgroundPercent
      return backgroundPercentRange.contains(raw) ? raw : defaultBackgroundPercent
    }
    set { defaults.set(backgroundPercentRange.clamped(newValue), forKey: backgroundAlphaKey) }
  }

  /// 供格子绘制用：0–1 的 alpha，默认 0.8。
  static var backgroundAlpha: Double { Double(backgroundPercent) / 100 }

  /// 空格上滑是否弹扇形菜单。关掉后空格上滑回到「底行按键滑动」里的设置（出厂是上屏候选译文），
  /// 横滑移光标、下滑和长按语音一直不受影响。手势每次开始前读一次，改了设置不用重开键盘。
  static var isEnabled: Bool {
    get { defaults.object(forKey: enabledKey) as? Bool ?? defaultEnabled }
    set { defaults.set(newValue, forKey: enabledKey) }
  }
}

private extension ClosedRange where Bound: Comparable {
  func clamped(_ value: Bound) -> Bound {
    min(max(value, lowerBound), upperBound)
  }
}
