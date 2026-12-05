import UIKit

/// 删除键手势的三条提示文案。
enum BackspaceGestureHint {
  static let clear = "清空"
  static let undo = "撤销"
  static let horizontal = "按住左滑删除、右滑撤销删除"
}

/// 删除键手势提示：跟内存读数气泡同一副深色胶囊，但没有接住点击的遮罩，也不拦触摸，
/// 气泡盖着的地方手势照常送到按键。三条提示都只在手势按住期间显示，松手或系统取消时由调用方收掉，
/// 不设定时器——和字母键的上滑角标预览一样跟着触摸状态走。
final class KeyboardGestureHintBubble: UIView {
  private static let cornerRadius: CGFloat = 12
  private static let pillInsets = UIEdgeInsets(top: 8, left: 14, bottom: 8, right: 14)
  private static let horizontalMargin: CGFloat = 12
  private static let fadeDuration: TimeInterval = 0.15

  private let pill = UIView()
  private let label = UILabel()
  private var finished = false

  let text: String
  var onDismiss: (() -> Void)?
  /// 气泡上沿在容器里的位置；`nil` 时放在键盘上方三分之一处。与 `KeyboardMemoryBubble` 同名字段，
  /// 键盘按品牌键的位置算好设进来，两种气泡的高度才对得上。
  var pillTop: CGFloat? {
    didSet { if pillTop != oldValue { setNeedsLayout() } }
  }

  init(text: String) {
    self.text = text
    super.init(frame: .zero)
    backgroundColor = .clear
    isUserInteractionEnabled = false
    accessibilityIdentifier = "gestureHintBubble"

    pill.backgroundColor = UIColor.black.withAlphaComponent(0.82)
    pill.layer.cornerRadius = Self.cornerRadius
    pill.layer.cornerCurve = .continuous
    pill.isUserInteractionEnabled = false
    addSubview(pill)

    label.text = text
    label.font = .systemFont(ofSize: 13, weight: .medium)
    label.textColor = .white
    label.textAlignment = .center
    label.numberOfLines = 2
    label.isAccessibilityElement = true
    label.accessibilityLabel = text
    pill.addSubview(label)
  }

  required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

  override func layoutSubviews() {
    super.layoutSubviews()
    guard bounds.width > 0, bounds.height > 0 else { return }
    let textWidth = bounds.width - 2 * Self.horizontalMargin - Self.pillInsets.left - Self.pillInsets.right
    let textSize = label.sizeThatFits(CGSize(width: max(textWidth, 1), height: .greatestFiniteMagnitude))
    let pillWidth = min(textSize.width, textWidth) + Self.pillInsets.left + Self.pillInsets.right
    let pillHeight = textSize.height + Self.pillInsets.top + Self.pillInsets.bottom
    let top = min(max(pillTop ?? bounds.height / 3, 8), bounds.height - pillHeight - 8)
    pill.frame = CGRect(x: ((bounds.width - pillWidth) / 2).rounded(), y: top,
                        width: pillWidth, height: pillHeight)
    label.frame = CGRect(x: Self.pillInsets.left, y: Self.pillInsets.top,
                         width: pillWidth - Self.pillInsets.left - Self.pillInsets.right, height: textSize.height)
  }

  /// 关掉气泡：淡出摘掉，重复调用只生效一次。
  func dismiss() {
    guard !finished else { return }
    finished = true
    UIView.animate(withDuration: Self.fadeDuration, animations: { self.alpha = 0 }) { _ in
      self.removeFromSuperview()
      self.onDismiss?()
    }
  }
}
