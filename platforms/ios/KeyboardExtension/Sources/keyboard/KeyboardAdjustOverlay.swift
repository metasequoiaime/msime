import UIKit

/// 「键盘调整」的遮罩：铺满整个键盘视图，接住所有触摸，下面的键盘照常画成实时预览。三端同一套界面：
///
/// - 整个键盘视图盖约 45% 不透明的黑色，四角按键盘外框画皮肤强调色的直角括号。键盘调整期间窗口会往上撑高一截
///   （见键盘的 `growAdjustWindowIfNeeded`），撑出来的那段也在遮罩里，不然会露出键盘底板、看着像多了一条空条。
/// - 外框以内：上沿正中、下沿正中各一个横向把手（三道横线），左右两沿垂直居中各一个竖向把手（两道竖线）。每个柄只动它那条边，换算在 `KeyboardAdjustSession`。
/// - 正中一排三个白色图标加文字的按钮：「重置」「移动」（按住拖动整块键盘）「确认」。没有「取消」。
///
/// 不生效的项不显示对应的柄（`KeyboardAdjustCapabilities`）。这个视图自己不存任何数据：拖动、读屏调节和按钮都交给键盘，键盘改完预览后把新的外框和读屏数值设回来。
///
/// 按钮是普通控件而不是 `UIButton`：键盘的皮肤处理会把带底色配置的 `UIButton` 画成键帽。
final class KeyboardAdjustOverlay: UIView {
  typealias Part = KeyboardAdjustSession.Part

  static let dimAlpha: CGFloat = 0.45
  private static let bracketLength: CGFloat = 18
  private static let bracketWidth: CGFloat = 3
  /// 横向把手的触摸区，竖向把手转过来用。
  private static let handleTouchSize = CGSize(width: 96, height: 32)
  private static let buttonSize = CGSize(width: 72, height: 58)
  private static let buttonSpacing: CGFloat = 28
  private static let minimumButtonSpacing: CGFloat = 4
  private static let readoutHeight: CGFloat = 22
  /// 读数文字左右的留白。
  private static let readoutPadding: CGFloat = 10

  /// 键盘外框在这个视图里的位置，由键盘在每次布局之后设置。
  var keyboardFrame: CGRect = .zero {
    didSet { if keyboardFrame != oldValue { setNeedsLayout() } }
  }

  var capabilities = KeyboardAdjustCapabilities.all {
    didSet { if capabilities != oldValue { applyCapabilities() } }
  }

  /// 外框上沿到工具栏图标上沿的高度，由键盘按顶栏算好设进来。上沿把手的三道横线画在这一条里、图标之上，与 Android 相同；触摸区仍是外框上沿那一块 96×32。为 0 时横线在触摸区里居中。
  var topGripStrip: CGFloat = 0 {
    didSet { if topGripStrip != oldValue { topHandle.strip = topGripStrip } }
  }

  /// 拖动 `part`：`dx` 向右为正、`rise` 向上为正，都是从按下到现在、在屏幕上不动的坐标里的位移。
  var onDrag: ((Part, UIGestureRecognizer.State, _ dx: CGFloat, _ rise: CGFloat) -> Void)?
  /// 读屏对 `part` 的增减（上下方向）。
  var onStep: ((Part, _ increment: Bool) -> Void)?
  /// 读屏让「移动」左右移一步。
  var onStepPosition: ((_ right: Bool) -> Void)?
  var onReset: (() -> Void)?
  var onConfirm: (() -> Void)?

  private let dim = UIView()
  private let brackets = CAShapeLayer()
  /// 拖动时显示的读数，把高度百分比和抬高点数说清楚。
  private let readout = UILabel()
  // 读屏文字三端相同。
  private let topHandle = Handle(part: .top, label: "键盘高度", hint: "上下拖动调整键盘高度")
  private let bottomHandle = Handle(part: .bottom, label: "键盘底部高度", hint: "上下拖动抬高或放低键盘，上沿不动")
  private let leftHandle = Handle(part: .left, label: "键盘宽度（左边）", hint: "左右拖动调整宽度，右边不动")
  private let rightHandle = Handle(part: .right, label: "键盘宽度（右边）", hint: "左右拖动调整宽度，左边不动")
  private let resetButton = ActionButton(title: "重置", symbol: "arrow.counterclockwise")
  private let moveButton = ActionButton(title: "移动", symbol: "arrow.up.and.down.and.arrow.left.and.right")
  private let confirmButton = ActionButton(title: "确认", symbol: "checkmark.circle")

  override init(frame: CGRect) {
    super.init(frame: frame)
    accessibilityIdentifier = "keyboardAdjustOverlay"
    accessibilityViewIsModal = true
    backgroundColor = .clear

    dim.backgroundColor = UIColor.black.withAlphaComponent(Self.dimAlpha)
    dim.isUserInteractionEnabled = false
    addSubview(dim)
    brackets.fillColor = nil
    brackets.lineWidth = Self.bracketWidth
    brackets.lineCap = .butt
    brackets.lineJoin = .miter
    layer.addSublayer(brackets)

    readout.accessibilityIdentifier = "keyboardAdjustReadout"
    readout.font = .systemFont(ofSize: 13, weight: .medium)
    readout.textColor = .white
    readout.textAlignment = .center
    readout.backgroundColor = UIColor.black.withAlphaComponent(0.55)
    readout.layer.cornerRadius = 11
    readout.clipsToBounds = true
    readout.isUserInteractionEnabled = false
    // 读屏的数值在柄上（`setAccessibilityValues`），这一行只是画给人看的。
    readout.isAccessibilityElement = false
    addSubview(readout)

    topHandle.accessibilityIdentifier = "keyboardAdjustTop"
    bottomHandle.accessibilityIdentifier = "keyboardAdjustBottom"
    leftHandle.accessibilityIdentifier = "keyboardAdjustLeft"
    rightHandle.accessibilityIdentifier = "keyboardAdjustRight"
    resetButton.accessibilityIdentifier = "keyboardAdjustReset"
    moveButton.accessibilityIdentifier = "keyboardAdjustMove"
    confirmButton.accessibilityIdentifier = "keyboardAdjustConfirm"
    moveButton.accessibilityHint = "按住拖动整块键盘"
    moveButton.accessibilityTraits = [.button, .adjustable]
    for handle in [topHandle, bottomHandle, leftHandle, rightHandle] {
      addSubview(handle)
      track(handle, part: handle.part)
      handle.onStep = { [weak self] part, increment in self?.onStep?(part, increment) }
    }
    for button in [resetButton, moveButton, confirmButton] { addSubview(button) }
    track(moveButton, part: .move)
    moveButton.onStep = { [weak self] increment in self?.onStep?(.move, increment) }
    // 上下方向（增减）调抬高；能左右移时另有「向左移」「向右移」两个自定义操作调位置。
    moveButton.accessibilityCustomActions = [
      UIAccessibilityCustomAction(name: "向左移") { [weak self] _ in self?.onStepPosition?(false); return true },
      UIAccessibilityCustomAction(name: "向右移") { [weak self] _ in self?.onStepPosition?(true); return true },
    ]
    resetButton.addAction(UIAction { [weak self] _ in self?.onReset?() }, for: .primaryActionTriggered)
    confirmButton.addAction(UIAction { [weak self] _ in self?.onConfirm?() }, for: .primaryActionTriggered)
    apply(skin: KeyboardTheme.current)
    applyCapabilities()
  }

  required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

  /// 四角的括号用皮肤的强调色。
  func apply(skin: KeyboardTheme) {
    brackets.strokeColor = skin.accent.resolvedColor(with: traitCollection).cgColor
  }

  /// 各柄朗读的当前值，由键盘按预览算好设进来。
  func setAccessibilityValues(height: String, bottom: String, width: String, move: String) {
    topHandle.accessibilityValue = height
    bottomHandle.accessibilityValue = bottom
    leftHandle.accessibilityValue = width
    rightHandle.accessibilityValue = width
    moveButton.accessibilityValue = move
  }

  /// 中间那行可见读数，例如「高度 108% · 抬高 12 点」，由键盘按预览算好设进来。
  func setReadout(_ text: String) {
    guard readout.text != text else { return }
    readout.text = text
    setNeedsLayout()
  }

  private func applyCapabilities() {
    bottomHandle.isHidden = !capabilities.showsBottomHandle
    leftHandle.isHidden = !capabilities.showsSideHandles
    rightHandle.isHidden = !capabilities.showsSideHandles
    moveButton.isHidden = !capabilities.showsMove
    moveButton.positionActionsEnabled = capabilities.width
    // 显式的读屏顺序不看 `isHidden`：只列出显示的控件，不然横屏里藏起的柄和「移动」照样能被读屏点到。
    let ordered: [UIView] = [topHandle, leftHandle, resetButton, moveButton, confirmButton, rightHandle, bottomHandle]
    accessibilityElements = ordered.filter { !$0.isHidden }
    setNeedsLayout()
  }

  override func layoutSubviews() {
    super.layoutSubviews()
    let box = keyboardFrame
    // 整块视图都盖住：调整期间窗口往上撑出来的那段不属于键盘外框，但也不想让它露出底板。
    dim.frame = bounds
    brackets.frame = bounds
    brackets.path = Self.bracketPath(box)
    let horizontal = Self.handleTouchSize
    let vertical = CGSize(width: horizontal.height, height: horizontal.width)
    // 正常情况下窗口撑得比键区高，预览框上沿一定在视图里；撑高到上限还不够时兜底夹在顶边，免得手柄被裁到抓不住。
    topHandle.frame = CGRect(x: box.midX - horizontal.width / 2, y: max(0, box.minY),
                             width: horizontal.width, height: horizontal.height)
    bottomHandle.frame = CGRect(x: box.midX - horizontal.width / 2, y: box.maxY - horizontal.height,
                                width: horizontal.width, height: horizontal.height)
    leftHandle.frame = CGRect(x: box.minX, y: box.midY - vertical.height / 2, width: vertical.width, height: vertical.height)
    rightHandle.frame = CGRect(x: box.maxX - vertical.width, y: box.midY - vertical.height / 2,
                               width: vertical.width, height: vertical.height)
    let buttons = [resetButton, moveButton, confirmButton].filter { !$0.isHidden }
    // 按钮排在左右两个柄之间：收窄到 240 pt 左右时三个按钮按原尺寸排不下，会盖住左右柄的中段（按钮在柄之上），按住柄的把手拖动就成了点「重置」或「确认」。排不下时先收间距、再收按钮宽度。
    // 与柄之间也留最小间距，不让按钮贴着柄的边。
    let sides = capabilities.showsSideHandles ? 2 * (vertical.width + Self.minimumButtonSpacing) : 0
    let (width, spacing) = Self.buttonRow(count: buttons.count, available: box.width - sides)
    let height = Self.buttonSize.height
    let rowWidth = CGFloat(buttons.count) * width + CGFloat(max(buttons.count - 1, 0)) * spacing
    var x = box.midX - rowWidth / 2
    for button in buttons {
      button.frame = CGRect(x: x, y: box.midY - height / 2, width: width, height: height)
      x += width + spacing
    }
    // 读数在按钮行上方，宽度按文字取、最多占满外框两边各留 12 pt；位置夹在视图里，不跟着外框上沿出去。
    let readoutHeight = Self.readoutHeight
    let readoutRoom = max(0, box.width - 24)
    let readoutWidth = min(readout.sizeThatFits(CGSize(width: readoutRoom, height: .greatestFiniteMagnitude)).width
                           + Self.readoutPadding * 2, readoutRoom)
    let bottomLimit = min(bounds.height, box.maxY) - readoutHeight - 8
    let readoutY = max(8, min(box.midY - height / 2 - 8 - readoutHeight, bottomLimit))
    readout.frame = CGRect(x: box.midX - readoutWidth / 2, y: readoutY, width: readoutWidth, height: readoutHeight)
  }

  /// 中间一排 `count` 个按钮在 `available` 宽里的按钮宽和间距：排得下按原尺寸；排不下先把间距收到 `minimumButtonSpacing`，还不够再把剩下的宽度平分给按钮。
  private static func buttonRow(count: Int, available: CGFloat) -> (width: CGFloat, spacing: CGFloat) {
    guard count > 1 else { return (min(buttonSize.width, max(0, available)), 0) }
    let gaps = CGFloat(count - 1)
    let spacing = min(buttonSpacing, max(minimumButtonSpacing, (available - CGFloat(count) * buttonSize.width) / gaps))
    let width = min(buttonSize.width, max(0, (available - gaps * spacing) / CGFloat(count)))
    return (width, spacing)
  }

  override func traitCollectionDidChange(_ previousTraitCollection: UITraitCollection?) {
    super.traitCollectionDidChange(previousTraitCollection)
    apply(skin: KeyboardTheme.current)
  }

  /// 外框四角向内的直角括号。
  private static func bracketPath(_ box: CGRect) -> CGPath {
    let path = UIBezierPath()
    guard box.width > 0, box.height > 0 else { return path.cgPath }
    let inset = bracketWidth / 2
    let rect = box.insetBy(dx: inset, dy: inset)
    let arm = min(bracketLength, rect.width / 2, rect.height / 2)
    let corners: [(CGPoint, CGFloat, CGFloat)] = [
      (CGPoint(x: rect.minX, y: rect.minY), 1, 1), (CGPoint(x: rect.maxX, y: rect.minY), -1, 1),
      (CGPoint(x: rect.minX, y: rect.maxY), 1, -1), (CGPoint(x: rect.maxX, y: rect.maxY), -1, -1),
    ]
    for (corner, dx, dy) in corners {
      path.move(to: CGPoint(x: corner.x + dx * arm, y: corner.y))
      path.addLine(to: corner)
      path.addLine(to: CGPoint(x: corner.x, y: corner.y + dy * arm))
    }
    return path.cgPath
  }

  /// 给 `view` 装上拖动：位移按手指到窗口底边的高度和窗口里的横坐标算。键盘长高、抬高和收窄都会挪动柄本身，窗口的底边和左右却不动，所以不会追着拖动自己引起的变化跑。
  ///
  /// 用按下即开始的长按（时长 0、不限移动距离）而不是 `UIPanGestureRecognizer`：拖动手势要手指先移动约 10 pt 才开始，从那时算位移，边就一直落后手指这么多，比这短的拖动也根本不起作用。长按在按下时就开始，起点就是按下的位置，边跟着手指 1:1 走。
  private func track(_ view: UIView, part: Part) {
    let drag = PartDrag(target: self, action: #selector(handleDrag(_:)))
    drag.part = part
    drag.minimumPressDuration = 0
    drag.allowableMovement = .greatestFiniteMagnitude
    view.addGestureRecognizer(drag)
  }

  private func stablePoint(_ recognizer: UIGestureRecognizer) -> CGPoint {
    guard let window else {
      let point = recognizer.location(in: self)
      return CGPoint(x: point.x, y: -point.y)
    }
    let point = recognizer.location(in: window)
    return CGPoint(x: point.x, y: window.bounds.maxY - point.y)
  }

  @objc private func handleDrag(_ recognizer: UILongPressGestureRecognizer) {
    guard let drag = recognizer as? PartDrag, let part = drag.part else { return }
    let point = stablePoint(recognizer)
    if recognizer.state == .began { drag.start = point }
    let start = drag.start ?? point
    onDrag?(part, recognizer.state, point.x - start.x, point.y - start.y)
    if recognizer.state != .began && recognizer.state != .changed { drag.start = nil }
  }

  /// 柄和「移动」的拖动，见 `track`。
  final class PartDrag: UILongPressGestureRecognizer {
    fileprivate(set) var part: Part?
    fileprivate var start: CGPoint?
  }

  /// 拖动柄：横向的画三道横线，竖向的画两道竖线，都是半透明白色。读屏里是可调节元素。
  private final class Handle: UIView {
    let part: Part
    var onStep: ((Part, Bool) -> Void)?
    /// 只用于上沿柄：横线画在触摸区顶上这么高的一条里（`topGripStrip`），为 0 时在触摸区里居中。
    var strip: CGFloat = 0 {
      didSet { if strip != oldValue { setNeedsLayout() } }
    }
    private let lines: [UIView]

    init(part: Part, label: String, hint: String) {
      self.part = part
      lines = (0..<(part == .left || part == .right ? 2 : 3)).map { _ in UIView() }
      super.init(frame: .zero)
      for line in lines {
        line.backgroundColor = UIColor.white.withAlphaComponent(0.85)
        line.isUserInteractionEnabled = false
        line.layer.cornerRadius = 0.75
        addSubview(line)
      }
      isAccessibilityElement = true
      accessibilityLabel = label
      accessibilityHint = hint
      accessibilityTraits = .adjustable
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override func layoutSubviews() {
      super.layoutSubviews()
      let thickness: CGFloat = 1.5, length: CGFloat = 22
      let vertical = part == .left || part == .right
      let gaps = CGFloat(lines.count - 1)
      var gap: CGFloat = 3.5
      var center = vertical ? bounds.midX : bounds.midY
      if part == .top && strip > 0 {
        // 上下各留 1 pt，排不下时收窄线距，最窄 1 pt。
        gap = min(gap, max(1, (strip - 2 - CGFloat(lines.count) * thickness) / gaps))
        center = strip / 2
      }
      let span = CGFloat(lines.count) * thickness + gaps * gap
      for (index, line) in lines.enumerated() {
        let offset = CGFloat(index) * (thickness + gap) - span / 2
        line.frame = vertical
          ? CGRect(x: center + offset, y: bounds.midY - length / 2, width: thickness, height: length)
          : CGRect(x: bounds.midX - length / 2, y: center + offset, width: length, height: thickness)
      }
    }

    override func accessibilityIncrement() { onStep?(part, true) }
    override func accessibilityDecrement() { onStep?(part, false) }
  }

  /// 中间一排的按钮：白色 SF Symbol 在上，白色文字在下；按住时变淡。
  private final class ActionButton: UIControl {
    var onStep: ((Bool) -> Void)?
    /// 宽度不生效时不朗读左右移的自定义操作。
    var positionActionsEnabled = true
    private var positionActions: [UIAccessibilityCustomAction]?

    override var accessibilityCustomActions: [UIAccessibilityCustomAction]? {
      get { positionActionsEnabled ? positionActions : nil }
      set { positionActions = newValue }
    }
    private let icon = UIImageView()
    private let label = UILabel()

    init(title: String, symbol: String) {
      super.init(frame: .zero)
      icon.image = UIImage(systemName: symbol, withConfiguration: UIImage.SymbolConfiguration(pointSize: 24, weight: .regular))
      icon.tintColor = .white
      icon.contentMode = .center
      icon.isUserInteractionEnabled = false
      label.text = title
      label.font = .systemFont(ofSize: 13)
      label.textColor = .white
      label.textAlignment = .center
      label.isUserInteractionEnabled = false
      addSubview(icon)
      addSubview(label)
      isAccessibilityElement = true
      accessibilityLabel = title
      accessibilityTraits = .button
      // `UIControl` 只报告触摸；点按变成 primary action，所以点按和 `sendActions(for: .primaryActionTriggered)` 走同一个处理函数。
      addAction(UIAction { [weak self] _ in self?.sendActions(for: .primaryActionTriggered) }, for: .touchUpInside)
    }

    required init?(coder: NSCoder) { fatalError("init(coder:) has not been implemented") }

    override var isHighlighted: Bool {
      didSet { alpha = isHighlighted ? 0.55 : 1 }
    }

    override func layoutSubviews() {
      super.layoutSubviews()
      let labelHeight: CGFloat = 18
      icon.frame = CGRect(x: 0, y: 0, width: bounds.width, height: bounds.height - labelHeight - 4)
      label.frame = CGRect(x: 0, y: bounds.height - labelHeight, width: bounds.width, height: labelHeight)
    }

    override func accessibilityIncrement() { onStep?(true) }
    override func accessibilityDecrement() { onStep?(false) }
  }
}
