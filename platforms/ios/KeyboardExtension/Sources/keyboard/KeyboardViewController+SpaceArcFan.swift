import UIKit

/// 空格键弧形上滑：按住空格往上弧滑，弹出左右镜像的两层五格扇形菜单，松手落在哪一格就执行哪一格。
/// 手势识别在这一文件，几何、绘制和命中判定在 `SpaceArcFanMenu.swift`，空格原有的横滑移光标、下滑和长按语音不变。
extension KeyboardViewController {
  static let spaceArcFanPanName = "spaceArcFanPan"

  /// 上滑分量够大才接管弧滑；横滑移光标（spaceCursorPan）、下滑和长按语音仍走原路径。
  /// 扇形 pan 与横滑 pan 同时挂在空格上，这里和 `gestureRecognizerShouldBegin` 的 spaceCursorPan 分支用同一个判据。
  /// 「键盘设置 → 手势」里关掉这个菜单时一律不接管：空格上滑回到 `BottomKeySwipePreference` 的设置。
  func spaceArcFanClaims(_ velocity: CGPoint) -> Bool {
    let w = view.bounds.width
    let h = view.bounds.height
    return SpaceArcFanPreference.isEnabled
      && w > 0 && h > 2 * SpaceArcFanGeometry.ringWidth && w >= h
      && velocity.x.isFinite && velocity.y.isFinite
      && velocity.y < -120 && abs(velocity.y) > abs(velocity.x) * 0.35
  }

  func installSpaceArcFan(on space: UIButton) {
    let pan = UIPanGestureRecognizer(target: self, action: #selector(handleSpaceArcFanPan(_:)))
    pan.name = Self.spaceArcFanPanName
    pan.maximumNumberOfTouches = 1
    // 接管这次触摸：按钮不会把松手当成点按输入空格，也不会再执行空格的上滑动作。
    pan.cancelsTouchesInView = true
    pan.delegate = self
    space.addGestureRecognizer(pan)
  }

  @objc private func handleSpaceArcFanPan(_ pan: UIPanGestureRecognizer) {
    guard pan.view != nil else { return }
    switch pan.state {
    case .began:
      // 按下空格时按键自己已经按设置振过一次，这里只预热，避免第一次换格时振动慢半拍。
      if hapticsEnabled { keyFeedback.prepare() }
      // pan 进 began 时已滑出系统门槛（约 10pt），起点要退回按下位置：translation 的零点才是手指按下处，
      // 否则 0.2h 的判向门槛会被这约 10pt 提前吃掉；横屏的圆心偏移也按这个真正的起点算。
      let point = pan.location(in: view)
      let translation = pan.translation(in: view)
      let start = CGPoint(x: point.x - translation.x, y: point.y - translation.y)
      guard let geometry = spaceArcFanGeometry(start: start) else { return }
      spaceArcFan.begin(geometry: geometry, start: start, in: view)
    case .changed:
      spaceArcFan.move(point: pan.location(in: view))
      arcFanFeedbackIfNeeded(spaceArcFan.cell(at: pan.location(in: view)))
    case .ended:
      let cell = spaceArcFan.cell(at: pan.location(in: view))
      // 松手落在最后高亮的那一格时不再重复振；一次手势都没换过格也要给一次落格反馈。
      arcFanFeedbackIfNeeded(cell)
      spaceArcFan.finish()
      if let cell { performSwipeAction(cell.action) }
    case .cancelled, .failed:
      spaceArcFan.finish()
    default:
      break
    }
  }

  /// 右盘圆心在键盘底边，外半径到键盘顶边；左盘竖轴镜像。两圈各 60pt：外半径 h、分界 h−60、内半径 h−120。
  /// 竖屏键盘宽不到两个半径，圆心钉在底角；横屏键盘够宽，圆心跟着滑动起点走：右盘圆心 = 起点 + 半径（内缩
  /// `leadingRatio`），左盘镜像，扇面因此落在手指上方而不是挤到屏幕最右边，手指也落在扇面内侧而不是边缘。
  /// 两个圆心都 clamp 到「扇面完整落在键盘内」的范围，起点靠边时退回贴边。
  /// 底行（约 16% 高）那条水平带裁掉：起点取中弧（分界 h−60）与底行裁剪线的交点方向，
  /// asin(底行高 / 中弧半径) 就是起点偏离水平线的角度；三圈共用这组径向线、五等分扫到顶边。
  /// 这样底边是水平裁剪线而不是径向线，不盖住底排按钮，内圈首格被裁后仍留有可见弧段。
  private func spaceArcFanGeometry(start: CGPoint) -> SpaceArcFanGeometry? {
    let w = view.bounds.width
    let h = view.bounds.height
    let ringWidth = SpaceArcFanGeometry.ringWidth
    guard w > 0, h > 2 * ringWidth, w >= h else { return nil }
    let divider = h - ringWidth
    // 中弧与底行上沿交点：从圆心看，水平向左偏下的角度。
    let bottomRow = h * SpaceArcFanGeometry.bottomRowRatio
    let inset = asin(min(1, bottomRow / divider)) * 180 / CGFloat.pi
    // 键盘宽不到两个半径时（竖屏）没有跟随空间，圆心退回底角；够宽（横屏）才随起点偏移。
    let followsStart = w >= 2 * h
    let offset = h * (1 - SpaceArcFanGeometry.leadingRatio)
    let rightX = followsStart ? min(w, max(h, start.x + offset)) : w
    let leftX = followsStart ? min(w - h, max(0, start.x - offset)) : 0
    let right = CGPoint(x: rightX, y: h)
    let left = CGPoint(x: leftX, y: h)
    return SpaceArcFanGeometry(leftCenter: left, rightCenter: right,
                               innerRadius: h - 2 * ringWidth, outerRadius: h,
                               rightStart: 180 + inset, leftStart: 360 - inset)
  }

  /// 换格才振，沿用键盘设置里的「按键振动」开关与强度，不另造一套触觉。
  private func arcFanFeedbackIfNeeded(_ cell: SpaceArcFanCell?) {
    guard spaceArcFan.feedbackCellChanged(cell), hapticsEnabled else { return }
    hapticStrength.impact(keyFeedback)
    keyFeedback.prepare()
  }
}