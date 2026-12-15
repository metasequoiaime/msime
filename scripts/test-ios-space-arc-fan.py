#!/usr/bin/env python3
"""空格键弧形上滑扇形菜单的本地契约检查。

本机没有 Xcode，无法编译 Swift；这些断言钉住几何/动作表/手势共存的代码约定，
真正的编译和手感仍要靠 iOS CI 与装包验收。
"""

import math
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
KEYBOARD = ROOT / "platforms/ios/KeyboardExtension/Sources/keyboard"
MENU = (KEYBOARD / "SpaceArcFanMenu.swift").read_text(encoding="utf-8")
CONTROLLER = (KEYBOARD / "KeyboardViewController.swift").read_text(encoding="utf-8")
HANDLER = (KEYBOARD / "KeyboardViewController+SpaceArcFan.swift").read_text(encoding="utf-8")
SHARED = ROOT / "platforms/ios/SharedUI"
PREF = (SHARED / "preferences/SpaceArcFanPreference.swift").read_text(encoding="utf-8")
SETTINGS = (ROOT / "platforms/ios/App/Sources/keyboard/SpaceArcFanSettingsView.swift").read_text(encoding="utf-8")


class SpaceArcFanContract(unittest.TestCase):
    def test_two_rings_five_cells_with_fixed_order(self):
        # 默认十格：内圈五格在前。第一格内外对调（内圈剪切、外圈候选译文），内圈第 5 格是功能面板。
        self.assertIn('"cut", "copy", "paste", "selectAll", "functionPanel",', PREF)
        self.assertIn('"commitTranslation", "phrases", "clipboard", "emoji", "language",', PREF)
        # id 是 LetterSwipeAction 的 rawValue：候选译文在共享枚举里叫 commitTranslation，不是 translation。
        self.assertNotIn('"translation",', PREF)
        # 动作类型就是上下滑动那一套，扇形用共享枚举、不另立一套。
        self.assertIn("let action: LetterSwipeAction", MENU)
        self.assertNotIn("enum SpaceArcFanActionKind", MENU)
        self.assertIn("guard let action = LetterSwipeAction(rawValue: id) else { return nil }", MENU)
        # 格子写动作自己的短名，与滑动预览气泡一致。
        self.assertIn("return (action.shortTitle(), action)", MENU)
        self.assertIn("static let cellsPerRing = 5", MENU)
        # 这一格的动作在键盘里真有落地路径（走 performSwipeAction 的同一个 case）。
        for kind in ("commitTranslation", "copy", "paste", "selectAll", "functionPanel",
                     "cut", "phrases", "clipboard", "emoji", "language"):
            self.assertIn("case .{}:".format(kind), CONTROLLER, kind)

    def test_actions_are_shared_with_swipe(self):
        # 设置页的可选动作直接取共享清单，而不是自己再列一份。
        self.assertIn("static let actionOptions: [LetterSwipeAction] = LetterSwipeAction.allCases.filter {", PREF)
        self.assertIn("$0 != .symbol && $0 != .text", PREF)
        self.assertIn("SpaceArcFanPreference.actionOptions.map { DesignOption(title: $0.title(), value: $0.rawValue) }",
                      SETTINGS)
        # 工具栏的每个按钮动作都能在滑动/扇形里选到。
        for case in ("functionPanel", "appSettings", "skin", "schemePicker", "dismissKeyboard"):
            self.assertIn("case .{}:".format(case), CONTROLLER, case)
        # 工具栏那几项落地成与按钮相同的那一个函数。
        self.assertIn("case .functionPanel:\n      showMorePicker()", CONTROLLER)
        self.assertIn("case .appSettings:\n      openApp(KeyboardAppLauncher.homeURL)", CONTROLLER)
        self.assertIn("case .skin:\n      showSkinPicker()", CONTROLLER)
        self.assertIn("case .schemePicker:\n      showSchemePicker()", CONTROLLER)
        self.assertIn("case .dismissKeyboard:\n      dismissOrReturnToKeys()", CONTROLLER)
        # 「App 设置」打开应用首页，深链接要在 App 侧认。
        launcher = (KEYBOARD / "KeyboardAppLauncher.swift").read_text(encoding="utf-8")
        self.assertIn('static let homeURL = URL(string: "\\(MSIMEAppEdition.urlScheme)://home")!', launcher)
        app = (ROOT / "platforms/ios/App/Sources/MetasequoiaImeApp.swift").read_text(encoding="utf-8")
        self.assertIn('if url.host == "home" {', app)
        self.assertIn("navigation.settingsReselection += 1", app)

    def test_mirrored_side_angles(self):
        self.assertIn("side == .right ? rightStart : leftStart", MENU)
        # 分格角度随键盘高度变化：从 geometry 的计算属性取，不写死。
        self.assertIn("var sweep: CGFloat { 270 - rightStart }", MENU)
        self.assertIn("var cellSweep: CGFloat { sweep / CGFloat(SpaceArcFanLayout.cellsPerRing) }", MENU)
        self.assertIn("let step = geometry.cellSweep", MENU)
        self.assertIn("let sweep = geometry.sweep", MENU)
        self.assertNotIn("static let cellSweep: CGFloat = 18", MENU)
        self.assertNotIn("static let sweep: CGFloat = 90", MENU)
        # 右盘从起始角递增、左盘递减，index 0 都靠空格，五格等分。
        h, divider, bottom = 290.0, 230.0, 290.0 * 0.16
        inset = math.degrees(math.asin(bottom / divider))
        right_start, left_start = 180 + inset, 360 - inset
        sweep = 270 - right_start
        step = sweep / 5
        self.assertAlmostEqual(left_start - 270, sweep, places=6)  # 左右盘扫过角度相等
        for side, start in (("right", right_start), ("left", left_start)):
            for index in range(5):
                angle = start + step * (index + 0.5) if side == "right" else start - step * (index + 0.5)
                self.assertGreaterEqual(angle, start - sweep if side == "left" else start)
                self.assertLess(angle, start + sweep if side == "right" else start + 1)
        self.assertIn("let offset: CGFloat", MENU)
        self.assertIn("offset = base - normalized", MENU)

    def test_center_follows_swipe_start(self):
        # 横屏键盘够宽时圆心跟着起点走：右盘 = 起点 + 半径（再内缩 leadingRatio），左盘镜像；
        # 竖屏键盘宽不到两个半径，圆心退回底角，行为和改动前一致。
        self.assertIn("private func spaceArcFanGeometry(start: CGPoint) -> SpaceArcFanGeometry?", HANDLER)
        self.assertIn("let followsStart = w >= 2 * h", HANDLER)
        self.assertIn("let offset = h * (1 - SpaceArcFanGeometry.leadingRatio)", HANDLER)
        self.assertIn("let rightX = followsStart ? min(w, max(h, start.x + offset)) : w", HANDLER)
        self.assertIn("let leftX = followsStart ? min(w - h, max(0, start.x - offset)) : 0", HANDLER)
        self.assertIn("static let leadingRatio: CGFloat = 0.25", MENU)
        self.assertIn("spaceArcFanGeometry(start: start)", HANDLER)
        self.assertIn("let ringWidth = SpaceArcFanGeometry.ringWidth", HANDLER)
        self.assertIn("innerRadius: h - 2 * ringWidth, outerRadius: h", HANDLER)
        self.assertIn("static let ringWidth: CGFloat = 60", MENU)
        self.assertNotIn("spaceArcFanAnchorKeys()", HANDLER)
        self.assertNotIn("func spaceArcFanAnchorKeys", CONTROLLER)

        def centers(w, h, sx):
            follow = w >= 2 * h
            offset = h * (1 - 0.25)
            rx = min(w, max(h, sx + offset)) if follow else w
            lx = min(w - h, max(0, sx - offset)) if follow else 0.0
            return rx, lx

        # 横屏 932×220、起点 373：扇面左沿落在起点左侧 0.25R = 55pt，右沿仍在键盘内。
        w, h, sx = 932.0, 220.0, 373.0
        rx, lx = centers(w, h, sx)
        self.assertAlmostEqual(rx, 538.0, places=6)
        self.assertAlmostEqual(sx - (rx - h), 55.0, places=6)
        self.assertGreaterEqual(rx - h, 0.0)
        self.assertLessEqual(rx, w)
        # 左盘镜像：起点落在扇面右沿内侧 55pt。
        self.assertAlmostEqual(lx + h - sx, 55.0, places=6)
        self.assertLessEqual(lx + h, w)
        # 手指横滑 78 / 150pt、上移 130pt 后仍在扇面角度区间内（270° 是上限，再多就出界）。
        inset = math.degrees(math.asin(h * 0.16 / (h - 60)))
        a0 = 180 + inset
        for lateral in (78.0, 150.0):
            angle = math.degrees(math.atan2(-130.0, sx + lateral - rx)) % 360
            self.assertGreaterEqual(angle, a0, lateral)
            self.assertLessEqual(angle, 270.0, lateral)
        # 内缩再多就出界：0.4R 时同样的 150pt 横滑越过 270°。
        rx_wide = min(w, max(h, sx + h * 0.6))
        self.assertGreater(math.degrees(math.atan2(-130.0, sx + 150.0 - rx_wide)) % 360, 270.0)
        # 起点贴边时 clamp 到扇面完整落在键盘内的范围。
        self.assertEqual(centers(w, h, 0.0)[0], h)
        self.assertEqual(centers(w, h, w)[0], w)
        self.assertEqual(centers(w, h, w)[1], w - h)

        # 竖屏 390×290：宽不到两个半径（580），圆心退回底角，扇面仍从上到下铺满。
        self.assertFalse(390.0 >= 2 * 290.0)
        self.assertEqual(centers(390.0, 290.0, 150.0), (390.0, 0.0))
        self.assertEqual(centers(390.0, 290.0, 270.0), (390.0, 0.0))
        self.assertAlmostEqual(290.0 - 2 * 60, 170.0)  # 内半径
        self.assertAlmostEqual(290.0 - 60, 230.0)  # 分界（中弧）

    def test_bottom_row_clip_only_gates_hits(self):
        # 绘制不裁底行：内圈首格在裁剪线以下的那一小段也要画出来，扇环底边是它自己的内弧，
        # 不留一条横着的断口。裁剪线只留在命中判定上：松手落在底排按钮上不执行动作。
        self.assertNotIn("UIRectClip(", MENU)
        self.assertIn("guard point.y <= geometry.clipY else { return nil }", MENU)
        self.assertIn("var clipY: CGFloat { rightCenter.y * (1 - Self.bottomRowRatio) }", MENU)
        self.assertIn("static let bottomRowRatio: CGFloat = 0.16", MENU)
        # 起点 = 中弧与底行裁剪线交点：asin(底行高/中弧半径)。
        self.assertIn("let divider = h - ringWidth", HANDLER)
        self.assertIn("let bottomRow = h * SpaceArcFanGeometry.bottomRowRatio", HANDLER)
        self.assertIn("asin(min(1, bottomRow / divider))", HANDLER)
        self.assertIn("rightStart: 180 + inset, leftStart: 360 - inset", HANDLER)

        h, divider, bottom = 290.0, 230.0, 290.0 * 0.16
        clip_y = h - bottom
        inset = math.degrees(math.asin(bottom / divider))
        right_start, left_start = 180 + inset, 360 - inset
        step = (270 - right_start) / 5
        self.assertAlmostEqual(clip_y, 243.6, places=6)
        self.assertAlmostEqual(inset, 11.6387, places=3)
        self.assertAlmostEqual(right_start, 191.6387, places=3)
        self.assertAlmostEqual(left_start, 348.3613, places=3)
        self.assertAlmostEqual(step, 15.6723, places=3)
        # 中弧与裁剪线的交点 x 落在底行 123/符 之间偏右，端点在键盘内。
        a0 = 180 + math.degrees(math.asin(bottom / divider))
        mid_x = divider * math.cos(math.radians(a0))
        self.assertTrue(0 <= -mid_x <= 390)  # 相对圆心的 x 偏移
        # 三圈首格可见弧段：外圈完整、中圈整格、内圈被裁后仍有 >0。
        for name, r in (("外", h), ("中", divider), ("内", h - 120)):
            arc_start = 180 + math.degrees(math.asin(bottom / r))
            visible = right_start + step - arc_start
            self.assertGreater(visible, 0, name)
        # 内圈首格标签点落在裁剪线以上，不被裁掉。
        r_label = (170.0 + 230.0) / 2
        a_label = math.radians(right_start + step / 2)
        label_y = h + r_label * math.sin(a_label)
        self.assertLess(label_y, clip_y)

    def test_two_rings_equal_width(self):
        self.assertIn("(inner, (inner + outer) / 2, outer)", MENU)
        self.assertIn("func radii() -> (inner: CGFloat, divider: CGFloat, outer: CGFloat)", MENU)
        self.assertIn("SpaceArcFanLayout.radii(inner: innerRadius, outer: outerRadius)", MENU)
        h = 290.0
        inner, outer = h - 120, h
        divider = (inner + outer) / 2
        self.assertAlmostEqual(divider - inner, outer - divider)  # 两圈等宽
        self.assertAlmostEqual(divider, h - 60)  # 分界正是中弧，起点按它算

    def test_label_font_follows_cell_chord(self):
        # 越靠圆心弦长越短：字号按格子的弦长往下收，长标题不压格线。
        self.assertIn("let chord = 2 * radius * sin(geometry.cellSweep / 2 * CGFloat.pi / 180)", MENU)
        self.assertIn("Self.labelFont(for: title, fitting: chord * 0.86)", MENU)
        self.assertIn("private static func labelFont(for title: NSString, fitting width: CGFloat) -> UIFont", MENU)
        self.assertIn("cell.ring == 0 ? (r.inner + r.divider) / 2 : (r.divider + r.outer) / 2", MENU)

    def test_direction_waits_for_distance_then_follows_trajectory(self):
        # 方向由「起点→当前点」这条弦决定，不是起手几 pt 的横向抖动：起手那点位移会先闪错盘。
        self.assertIn("static let activationRatio: CGFloat = 0.2", MENU)
        self.assertIn("var activationDistance: CGFloat { rightCenter.y * Self.activationRatio }", MENU)
        self.assertIn("guard span >= geometry.activationDistance else { return nil }", MENU)
        self.assertIn("let lean = dx / span", MENU)
        self.assertIn("static let leanThreshold: CGFloat = 0.10", MENU)
        self.assertIn("guard abs(lean) > Self.leanThreshold else {", MENU)
        self.assertIn("let candidate: SpaceArcFanSide = lean > 0 ? .right : .left", MENU)
        self.assertIn("return pendingFrames >= Self.confirmFrames ? candidate : nil", MENU)

        # 实测两条拇指轨迹（右手向右弯、左手向左弯）：58pt 处弦的横向偏离已足够定方向。
        w, h = 390.0, 290.0
        activation = h * 0.2
        self.assertAlmostEqual(activation, 58.0)
        right = ((386.0, 547.0), (399.8, 490.7))   # 起点 → 58pt 弧长处
        left = ((492.0, 561.0), (478.0, 504.7))
        for label, (start, point), expected in (("右手", right, "right"), ("左手", left, "left")):
            dx, dy = point[0] - start[0], point[1] - start[1]
            span = math.hypot(dx, dy)
            self.assertGreaterEqual(span, activation - 0.5, label)
            lean = dx / span
            self.assertGreater(abs(lean), 0.10, label)  # 过得了死区
            self.assertEqual("right" if lean > 0 else "left", expected, label)
        # 纯竖直上滑没有横向偏离：不判向，菜单不出。
        pure = abs(0.0 / 58.0)
        self.assertLess(pure, 0.10)

    def test_menu_stays_hidden_until_direction_resolved(self):
        # 方向定下来之前不弹菜单：begin 只接管手势，dimView/menuView 都保持隐藏。
        self.assertIn("func begin(geometry: SpaceArcFanGeometry, start: CGPoint, in parent: UIView)", MENU)
        self.assertIn("tracking = true", MENU)
        self.assertIn("startPoint = start", MENU)
        begin_body = MENU[MENU.index("func begin(geometry: SpaceArcFanGeometry, start: CGPoint"):]
        begin_body = begin_body[:begin_body.index("func move(point: CGPoint)")]
        self.assertIn("isActive = false", begin_body)
        self.assertIn("dimView.isHidden = true", begin_body)
        self.assertIn("menuView.isHidden = true", begin_body)
        self.assertNotIn("dimView.isHidden = false", begin_body)
        # 方向解析成功才在 show 里显示。
        show_body = MENU[MENU.index("private func show(side: SpaceArcFanSide)"):]
        show_body = show_body[:show_body.index("func cell(at point: CGPoint)")]
        self.assertIn("isActive = true", show_body)
        self.assertIn("dimView.isHidden = false", show_body)
        self.assertIn("menuView.isHidden = false", show_body)
        # 未显示时命中判定返回 nil：松手不执行任何动作。
        self.assertIn("func cell(at point: CGPoint) -> SpaceArcFanCell? {", MENU)
        cell_body = MENU[MENU.index("func cell(at point: CGPoint) -> SpaceArcFanCell? {"):]
        self.assertIn("guard isActive else { return nil }", cell_body)

    def test_pan_start_point_is_touch_down_not_began_position(self):
        # pan 进 began 时已滑出系统门槛，起点要退回按下位置，否则 0.2h 门槛会被吃掉约 10pt。
        self.assertIn("let start = CGPoint(x: point.x - translation.x, y: point.y - translation.y)", HANDLER)
        self.assertIn("spaceArcFan.begin(geometry: geometry, start: start, in: view)", HANDLER)
        self.assertNotIn("translation: pan.translation(in: view), in: view", HANDLER)

    def test_redraw_clears_old_menu_and_overlay(self):
        # clear 色配普通填充不会擦像素，必须走 .clear 混合模式，否则左右两盘和高亮会叠在一起。
        self.assertIn("UIRectFillUsingBlendMode(rect, .clear)", MENU)
        # 每次 configure 都无条件重绘，避免修改十格动作或切换皮肤后同侧弹出显示旧内容。
        self.assertIn("setNeedsDisplay()", MENU)
        self.assertIn("menuView.configure(side: side, geometry: geometry)", MENU)

    def test_dim_overlay_is_separate_opaque_free_view(self):
        # UIView 默认 isOpaque=true，直接在 draw 里铺半透明黑会被当不透明层画成纯黑。
        self.assertIn("static let dimAlpha: CGFloat = 0.15", MENU)
        self.assertIn("static func makeDimView() -> UIView", MENU)
        self.assertIn("view.backgroundColor = UIColor.black.withAlphaComponent(dimAlpha)", MENU)
        self.assertEqual(MENU.count("isOpaque = false"), 3)  # makeDimView + 两个 init
        self.assertEqual(MENU.count("backgroundColor = .clear"), 2)
        self.assertNotIn("UIColor.black.withAlphaComponent(Self.dimAlpha).setFill()", MENU)
        self.assertIn("private let dimView = SpaceArcFanMenuView.makeDimView()", MENU)
        self.assertIn("for view in [dimView, menuView]", MENU)
        self.assertIn("dimView.isHidden = false", MENU)
        self.assertIn("parentView?.bringSubviewToFront(dimView)", MENU)
        self.assertIn("dimView.isHidden = true", MENU)

    def test_background_alpha_setting_reaches_menu(self):
        self.assertIn('static let backgroundAlphaKey = "keyboard.spaceArcFan.backgroundAlpha"', PREF)
        self.assertIn("static let defaultBackgroundPercent = 80", PREF)
        self.assertIn("static let backgroundPercentRange = 30...100", PREF)
        self.assertIn("static var backgroundAlpha: Double { Double(backgroundPercent) / 100 }", PREF)
        self.assertIn("CGFloat(SpaceArcFanPreference.backgroundAlpha)", MENU)
        self.assertIn("self.backgroundAlpha = CGFloat(SpaceArcFanPreference.backgroundAlpha)", MENU)
        self.assertIn("skin.keyBackground.withAlphaComponent(backgroundAlpha)", MENU)
        self.assertIn("skin.actionBackground.withAlphaComponent(backgroundAlpha)", MENU)

    def test_settings_page_and_preference_are_wired(self):
        self.assertIn('static let actionsKey = "keyboard.spaceArcFan.actions"', PREF)
        self.assertIn('static let enabledKey = "keyboard.spaceArcFan.enabled"', PREF)
        self.assertIn("static let defaultEnabled = false", PREF)
        self.assertIn("static var keys: [String] { [enabledKey, actionsKey, backgroundAlphaKey] }", PREF)
        self.assertIn("ids.allSatisfy", PREF)
        # 解释性说明收进组标题旁的「?」（info），不常驻在卡片下方 footer。
        self.assertIn('DesignGroup(title: "外观", info:', SETTINGS)
        self.assertNotIn('DesignGroup(title: "外观", footer:', SETTINGS)
        # 「重置所有设置」一并清掉扇形菜单的本机偏好键。
        developer = (ROOT / "platforms/ios/App/Sources/settings/DeveloperOptionsView.swift").read_text(encoding="utf-8")
        self.assertIn("(SpaceArcFanPreference.defaults, SpaceArcFanPreference.keys)", developer)
        # SwiftUI View 是 struct：计算属性带 setter 时在里面写回会报 'self' is immutable，
        # 因此 actions 只读，Binding.set 直接写 @AppStorage 的 storedActions。
        self.assertIn("storedActions = next.joined(separator: \",\")", SETTINGS)
        self.assertNotIn("actions = next", SETTINGS)
        self.assertIn("next[index] = value", SETTINGS)
        self.assertIn("backgroundPercent = Int($0.rounded())", SETTINGS)
        # 版式跟着其它设置页走：画布底色 + 16pt 横向内边距。少了画布底色，这一页会比键盘设置白一大截。
        self.assertIn(".designCanvasBackground()", SETTINGS)
        self.assertIn(".padding(.horizontal, 16)", SETTINGS)
        # 设置页按五格分组：index < 5 是内圈，取模 5，第 5 格后画分隔线。
        self.assertIn('let ring = index < 5 ? "内圈" : "外圈"', SETTINGS)
        self.assertIn("let slot = index % 5 + 1", SETTINGS)
        self.assertIn("if index == 4 { DesignDivider() }", SETTINGS)
        layout = (ROOT / "platforms/ios/App/Sources/keyboard/KeyboardLayoutSettingsView.swift").read_text(encoding="utf-8")
        self.assertIn("SpaceArcFanSettingsView()", layout)
        # 开关和入口都在「手势」一组里，紧跟在「长按空格语音输入」下面。
        gesture_group = layout.index('DesignGroup(title: "手势"')
        voice_row = layout.index('"长按空格语音输入"')
        fan_switch = layout.index('"空格弧滑扇形菜单"')
        fan_link = layout.index("NavigationLink(destination: SpaceArcFanSettingsView())")
        self.assertLess(gesture_group, voice_row)
        self.assertLess(voice_row, fan_switch)
        self.assertLess(fan_switch, fan_link)
        self.assertIn('accessibilityIdentifier("appSpaceArcFanSwitch")', layout)
        self.assertIn('accessibilityIdentifier("spaceArcFanSettingsLink")', layout)
        self.assertNotIn('DesignGroup(title: "更多") {\n      NavigationLink(destination: SpaceArcFanSettingsView())', layout)

    def test_hit_test_uses_polar_ring_and_angle(self):
        self.assertIn("let distance = hypot(dx, dy)", MENU)
        self.assertIn("guard distance >= r.inner, distance <= r.outer else { return nil }", MENU)
        self.assertIn("var degrees = atan2(dy, dx) * 180 / CGFloat.pi", MENU)
        self.assertIn("guard let index = SpaceArcFanLayout.index(at: degrees, side: side, geometry: geometry) else { return nil }", MENU)
        self.assertIn("ring: distance < r.divider ? 0 : 1", MENU)

        # 新几何：圆心在键盘底角，外半径 h、两圈各 60pt，起点取中弧裁剪角。
        w, h = 390.0, 290.0
        r_inner, r_outer = h - 120, h
        r_divider = (r_inner + r_outer) / 2
        bottom, clip_y = h * 0.16, h * 0.84
        inset = math.degrees(math.asin(bottom / r_divider))
        right_start, left_start = 180 + inset, 360 - inset
        sweep = 270 - right_start
        step = sweep / 5

        def point(cx, cy, radius, angle):
            t = math.radians(angle)
            return (cx + radius * math.cos(t), cy + radius * math.sin(t))

        def hit(pt, side):
            cx, cy = (w, h) if side == "right" else (0.0, h)
            if pt[1] > clip_y:
                return None
            dx, dy = pt[0] - cx, pt[1] - cy
            distance = math.hypot(dx, dy)
            if not r_inner <= distance <= r_outer:
                return None
            degrees = math.degrees(math.atan2(dy, dx)) % 360
            base = right_start if side == "right" else left_start
            if side == "right":
                normalized = degrees + 360 if degrees < base - 180 else degrees
                if not base <= normalized <= base + sweep:
                    return None
                offset = normalized - base
            else:
                normalized = degrees - 360 if degrees > base + 180 else degrees
                if not base - sweep <= normalized <= base:
                    return None
                offset = base - normalized
            index = min(int(offset / step), 4)
            return (0 if distance < r_divider else 1, index)

        # 右盘：内圈 index 0 靠中弧裁剪线、index 4 靠顶边。
        r_in = (r_inner + r_divider) / 2
        self.assertEqual(hit(point(w, h, r_in, right_start + step / 2), "right"), (0, 0))
        self.assertEqual(hit(point(w, h, r_in, right_start + step * 4.5), "right"), (0, 4))
        # 左盘镜像：index 0 靠右下、index 4 靠顶边。
        self.assertEqual(hit(point(0, h, r_in, left_start - step / 2), "left"), (0, 0))
        self.assertEqual(hit(point(0, h, r_in, left_start - step * 4.5), "left"), (0, 4))
        # 外圈：同一角度换成外圈半径，ring 应为 1。
        r_out = (r_divider + r_outer) / 2
        self.assertEqual(hit(point(w, h, r_out, right_start + step / 2), "right"), (1, 0))
        # 半径之外不命中。
        self.assertIsNone(hit((w + r_outer * 2, h - r_outer * 2), "right"))
        # 底行裁剪：内圈首格前半段角度落在裁剪线以下，命中判定必须返回 nil。
        clipped = point(w, h, r_in, 193.0)
        self.assertGreater(clipped[1], clip_y)  # 确认这点确实在底行带里
        self.assertIsNone(hit(clipped, "right"))

    def test_arc_gesture_takes_over_only_upward_swipe(self):
        self.assertIn('pan.name = Self.spaceArcFanPanName', HANDLER)
        self.assertIn('static let spaceArcFanPanName = "spaceArcFanPan"', HANDLER)
        self.assertIn("pan.cancelsTouchesInView = true", HANDLER)
        self.assertIn("pan.delegate = self", HANDLER)
        self.assertIn("velocity.y < -120 && abs(velocity.y) > abs(velocity.x) * 0.35", HANDLER)
        # delegate 里上滑判据与横滑移光标共用，弧滑时横滑让位，纯横滑不受影响。
        self.assertIn('if gestureRecognizer.name == Self.spaceArcFanPanName', CONTROLLER)
        self.assertIn("abs(velocity.x) > abs(velocity.y) && !spaceArcFanClaims(velocity)", CONTROLLER)

    def test_space_key_swipe_up_disabled_down_kept(self):
        self.assertIn("installSpaceArcFan(on: space)", CONTROLLER)
        self.assertIn("if key == .space {", CONTROLLER)
        self.assertIn("guard direction == .down || !SpaceArcFanPreference.isEnabled else { return nil }", CONTROLLER)
        self.assertIn("原来上滑的候选译文挪进菜单第一格", CONTROLLER)
        # 关掉开关后空格上滑回到「底行按键滑动」的配置；pan 本身也随之不接管（claims 里读同一个开关）。
        self.assertIn("SpaceArcFanPreference.isEnabled", HANDLER)

    def test_cells_execute_shared_swipe_path(self):
        # 十格不另造上屏路径：落格直接走 performSwipeAction，和上下滑动同一个函数。
        self.assertIn("func performSwipeAction(_ action: LetterSwipeAction) {", CONTROLLER)
        self.assertNotIn("performSpaceArcFanAction", CONTROLLER)
        for call in (
            "commitHighlightedCandidateTranslation()",
            "copySelectedText(cutting: false)",
            "pasteClipboardText()",
            "selectAllDocumentText()",
            "showKeyboardAI()",
            "copySelectedText(cutting: true)",
            "showPhrasesPanel()",
            "showClipboardHistory()",
            "showEmojiPicker()",
            "toggleInputMode()",
        ):
            self.assertIn(call, CONTROLLER, call)

    def test_menu_is_overlay_without_blocking_keys(self):
        self.assertEqual(MENU.count("isUserInteractionEnabled = false"), 3)  # dimView + 两个 init
        self.assertIn("parent.addSubview(view)", MENU)
        self.assertIn("parentView?.bringSubviewToFront(menuView)", MENU)
        self.assertIn("let menuView = SpaceArcFanMenuView()", MENU)
        self.assertIn("let spaceArcFan = SpaceArcFanMenuController()", CONTROLLER)

    def test_appearance_follows_keyboard_skin(self):
        # 与键盘按键、App 里的键盘预览读同一份主题；原生皮肤下落到系统键盘 token。
        self.assertIn("let skin = KeyboardTheme.current", MENU)
        for token in ("skin.keyBackground", "skin.keyForeground", "skin.actionBackground",
                      "skin.actionForeground", "skin.hairline", "skin.borderWidth", "skin.borderColor"):
            self.assertIn(token, MENU, token)
        for wrong in ("UIColor.label", "UIColor.systemBlue", "UIColor.secondarySystemBackground", "UIColor.separator"):
            self.assertNotIn(wrong, MENU, wrong)

    def test_haptics_reuse_keyboard_setting(self):
        self.assertIn("if hapticsEnabled { keyFeedback.prepare() }", HANDLER)
        self.assertIn("spaceArcFan.feedbackCellChanged(cell)", HANDLER)
        self.assertIn("hapticStrength.impact(keyFeedback)", HANDLER)
        self.assertIn("func feedbackCellChanged(_ cell: SpaceArcFanCell?) -> Bool", MENU)
        self.assertEqual(MENU.count("lastFeedbackCell = nil"), 2)
        # 振动相关项只在支持的设备上出现：这里没有绕过 KeyboardFeedbackPreference 直接建 generator。
        self.assertNotIn("UIImpactFeedbackGenerator(", HANDLER)

    def test_release_commits_highlighted_cell_only(self):
        self.assertIn("let cell = spaceArcFan.cell(at: pan.location(in: view))", HANDLER)
        self.assertIn("if let cell { performSwipeAction(cell.action) }", HANDLER)
        self.assertIn("case .cancelled, .failed:", HANDLER)
        self.assertIn("menuView.highlight(nil)", MENU)
        # 键盘收起与横竖屏切换时收起扇形菜单，避免遮罩滞留。
        self.assertEqual(CONTROLLER.count("spaceArcFan.finish()"), 2)
        # 圆心只是镜像参考点：不发送回车、不切数字页。
        self.assertNotIn("handleReturn()", HANDLER)
        self.assertNotIn("showKeyboardLayer", HANDLER)


if __name__ == "__main__":
    unittest.main(verbosity=2)