import ObjectiveC
import UIKit
import XCTest

/// 功能菜单（「功能」）是分页网格，所以没有东西藏在折叠线以下：每个工具都在某一页上，顺序与 Android 的 `FunctionPanelModel` 一致，翻页能到达每一个。这些测试固定这个顺序、每页数量，以及那些所做的事面板本身显示不出来的工具。
@MainActor
final class MorePanelFoldTests: XCTestCase {
  private var savedDefaults: [String: Any] = [:]
  private var savedSharedPreferences: [String: Any]?
  /// 「完成」写入共享文档的触屏几何参数，测试后恢复原值，免得之后的键盘画得更高。
  private var savedGeometry: [String: Any] = [:]
  private let geometryKeys = ["touch_key_spacing_tenths", "touch_row_spacing_tenths", "touch_keyboard_height_adjustment"]
  private let defaultsKeys = [
    KeyboardPrivacyPreference.incognitoKey, KeyboardFeedbackPreference.soundKey, KeyboardFeedbackPreference.hapticsKey,
    KeyboardLayoutPreference.heightAdjustmentKey, KeyboardLayoutPreference.bottomLiftKey,
    KeyboardLayoutPreference.widthPercentKey, KeyboardLayoutPreference.positionXKey,
    KeyboardLayoutPreference.oneHandedKey, KeyboardLayoutPreference.oneHandedDockedTabletKey,
    ImeModeMemoryPreference.enabledKey, ImeModeMemoryPreference.lastChineseKey,
  ]

  override func setUp() {
    super.setUp()
    for key in defaultsKeys {
      savedDefaults[key] = KeyboardFeedbackPreference.defaults.object(forKey: key)
    }
    // 功能菜单的可用性取决于新键盘初始化时的中英文模式；测试不能继承模拟器上一次运行留下的英文状态。
    KeyboardFeedbackPreference.defaults.set(true, forKey: ImeModeMemoryPreference.enabledKey)
    KeyboardFeedbackPreference.defaults.set(true, forKey: ImeModeMemoryPreference.lastChineseKey)
    // 键盘调整的用例从缺省开始：高度 0、摆放缺省、单手关；结束后上面存下的原值放回去。
    KeyboardLayoutPreference.heightAdjustment = 0
    for key in [KeyboardLayoutPreference.bottomLiftKey, KeyboardLayoutPreference.widthPercentKey,
                KeyboardLayoutPreference.positionXKey, KeyboardLayoutPreference.oneHandedKey] {
      KeyboardFeedbackPreference.defaults.removeObject(forKey: key)
    }
    let document = MetasequoiaInputSessionBridge.loadSharedPreferences() ?? [:]
    savedSharedPreferences = MetasequoiaInputSessionBridge.loadSharedPreferences()
    savedGeometry = document.filter { geometryKeys.contains($0.key) }
  }

  override func tearDown() {
    for key in defaultsKeys {
      if let value = savedDefaults[key] { KeyboardFeedbackPreference.defaults.set(value, forKey: key) }
      else { KeyboardFeedbackPreference.defaults.removeObject(forKey: key) }
    }
    let saved = savedGeometry, keys = geometryKeys
    MetasequoiaInputSessionBridge.updateSharedPreferences { document in
      for key in keys { document[key] = saved[key] }
    }
    if let savedSharedPreferences {
      _ = MetasequoiaInputSessionBridge.updateSharedPreferences { document in document = savedSharedPreferences }
    }
    savedSharedPreferences = nil
    super.tearDown()
  }

  /// 先是设计稿里的各项，再是在别处没有位置的 iOS 工具；振动相关的项只在有 Taptic Engine 的设备上出现。
  private var expectedTitles: [String] {
    let haptics = KeyboardFeedbackPreference.hapticsAvailable
    var titles: [String] = ["全角", "中文标点", "编码栏", "模糊音", "双拼键位提示", "繁体", "手写", "词库", "键盘调整", "设置", "按键音"]
    if haptics { titles.append("振动") }
    // 工具栏不放语音按钮，「语音输入」一直在菜单里。
    titles += ["单手模式", "隐私模式", "反馈", "关于", "AI 润色", "高情商回复", "本地输入", "语音输入"]
    if (try? VoiceTextHandoffStore().read()) != nil {
      titles.append("插入语音文字")
    }
    if haptics { titles.append("振动强度 \(KeyboardFeedbackPreference.hapticStrength.title)") }
    titles += ["表情", "宣传", "剪贴板历史", "清除候选缓存"]
    return titles
  }

  func testEveryToolIsReachableByPagingInTheDesignsOrder() throws {
    let controller = makeController(width: 390)
    let panel = try openMenu(in: controller)
    let grid = try XCTUnwrap(descendants(panel).compactMap { $0 as? KeyboardPagedGridView }.first)
    let scroll = try XCTUnwrap(descendants(panel).compactMap { $0 as? UIScrollView }.first)
    let tiles = descendants(panel).compactMap { $0 as? KeyboardFunctionTileView }

    // 像用户翻页那样，一页一页、一行一行地读出图块。
    let ordered = tiles.sorted {
      let a = $0.convert($0.bounds, to: scroll), b = $1.convert($1.bounds, to: scroll)
      let pageA = page(of: $0, in: scroll), pageB = page(of: $1, in: scroll)
      if pageA != pageB { return pageA < pageB }
      if abs(a.minY - b.minY) > 0.5 { return a.minY < b.minY }
      return a.minX < b.minX
    }
    XCTAssertEqual(ordered.map(\.tool.title), expectedTitles)
    XCTAssertEqual(panel.pageCount, (expectedTitles.count + 11) / 12)
    for index in 0..<panel.pageCount {
      XCTAssertEqual(tiles.filter { page(of: $0, in: scroll) == index }.count, min(12, expectedTitles.count - index * 12),
                     "page \(index + 1) holds 4 × 3 tiles")
    }
    // 翻页能让每个图块都进入视野。
    for tile in ordered {
      let target = page(of: tile, in: scroll)
      grid.scrollToPage(target, animated: false)
      XCTAssertEqual(panel.currentPage, target)
      let visible = scroll.convert(scroll.bounds, to: panel)
      XCTAssertTrue(visible.contains(tile.convert(tile.bounds, to: panel).insetBy(dx: 1, dy: 1)), tile.tool.title)
    }
    // 手机竖屏的键区按 44pt 键帽算，默认高度下三行图块按 `pickerLayout` 略微等比缩小（约 50pt），各格一样高，不小于 44pt。
    let tileHeight = tiles.first?.bounds.height ?? 0
    for tile in tiles { XCTAssertEqual(tile.bounds.height, tileHeight, accuracy: 0.5) }
    XCTAssertGreaterThanOrEqual(tileHeight, KeyboardPagedGridView.pickerMinTileHeight - 0.5)
    XCTAssertLessThanOrEqual(tileHeight, KeyboardFunctionTileView.height + 0.5)
    XCTAssertEqual(KeyboardFunctionTileView.height, 52)
    // Pin the default: the 201pt panel leaves a 173pt grid (see `testPickerPanelsFitTheRealKeyAreaHeight`), so three rows scale to 52 × 173 / 180 ≈ 50pt.
    let defaultLayout = KeyboardPagedGridView.pickerLayout(preferredRows: 3, height: 173, rowHeight: KeyboardFunctionTileView.height)
    XCTAssertEqual(defaultLayout.rows, 3)
    XCTAssertEqual(tileHeight, defaultLayout.rowHeight, accuracy: 0.5)
  }

  /// 三端共用的选择面板排布规则（Android `PagedTileGrid.pickerGrid`、HarmonyOS `FunctionPanelPolicy.pickerGrid` 用同一组向量）：高度够时满尺寸，不够时等比缩小，三行缩到 44pt 以下才改排两行，两行最多缩到 44pt。
  func testPickerLayoutFollowsTheSharedRule() {
    func check(_ preferred: Int, _ height: CGFloat, rows: Int, scale: CGFloat, line: UInt = #line) {
      let layout = KeyboardPagedGridView.pickerLayout(preferredRows: preferred, height: height, rowHeight: 52)
      XCTAssertEqual(layout.rows, rows, "preferred \(preferred), H \(height)", line: line)
      XCTAssertEqual(layout.scale, scale, accuracy: 0.0001, "preferred \(preferred), H \(height)", line: line)
      XCTAssertEqual(layout.rowHeight, 52 * scale, accuracy: 0.0001, line: line)
      XCTAssertEqual(layout.rowGap, KeyboardPagedGridView.pickerRowGap(rows: rows) * scale, accuracy: 0.0001, line: line)
    }
    check(3, 200, rows: 3, scale: 1)
    check(3, 180, rows: 3, scale: 1)
    check(3, 162, rows: 3, scale: 0.9)
    check(3, 152.4, rows: 3, scale: 152.4 / 180)
    check(3, 152, rows: 2, scale: 1)
    check(3, 100, rows: 2, scale: 44 / 52)
    check(2, 200, rows: 2, scale: 1)
    check(2, 110, rows: 2, scale: 110 / 120)
    // 正好缩到 44pt 的三行仍排三行。
    check(3, 180 * 44 / 52, rows: 3, scale: 44 / 52)
    XCTAssertEqual(KeyboardPagedGridView.pickerMinTileHeight, 44)
    XCTAssertEqual(KeyboardPagedGridView.pickerRowGap(rows: 3), 12)
    XCTAssertEqual(KeyboardPagedGridView.pickerRowGap(rows: 2), 16)
    // 行高本来就不超过 44pt 时两行不缩，也不放大。
    let small = KeyboardPagedGridView.pickerLayout(preferredRows: 2, height: 50, rowHeight: 40)
    XCTAssertEqual(small.rows, 2)
    XCTAssertEqual(small.scale, 1)
  }

  /// 面板装在键区里（`installPanel`：顶栏底边到键盘根视图底边），高度是顶栏下的间隔加按键区再加高度调整。两种选择面板都按这个真实高度排布：格子各行放得进滚动区、不能上下拖动，所有格子一样高，页码圆点不出面板。
  ///
  /// 手机竖屏所有键面都是 44pt 键帽。最矮的是行距 4pt、高度调到 -12pt：4 + 188 - 12 = 180pt，减去上下边距 14pt 和圆点 14pt 后格子只有 152pt，三行要缩到 44pt 以下，改排满尺寸的两行；默认行距 7pt、不调高度时是 201pt，格子 173pt，三行等比缩到约 0.96。手机横屏最矮是 140pt，两行缩到 112 / 120。
  func testPickerPanelsFitTheRealKeyAreaHeight() throws {
    let tools = (0..<20).map { index in KeyboardTool(id: "tool\(index)", title: "工具\(index)", face: .glyph("\(index)")) {} }
    func panelHeight(_ form: KeyboardFormFactor, landscape: Bool, letterKeys: Bool, rowSpacing: CGFloat, adjustment: CGFloat) -> CGFloat {
      form.topRowGap
        + KeyboardHeightPercent.keyBlockHeight(
          keyHeight: form.keyHeight(landscape: landscape, handwriting: false, letterKeys: letterKeys), rows: 4, rowSpacing: rowSpacing)
        + adjustment
    }
    let shortest = KeyboardHeightPercent.adjustmentRange.lowerBound
    let cases: [(form: KeyboardFormFactor, landscape: Bool, width: CGFloat, height: CGFloat, rows: Int, scaled: Bool)] = [
      (.phone, false, 375, panelHeight(.phone, landscape: false, letterKeys: true, rowSpacing: 4, adjustment: shortest), 2, false),
      (.phone, false, 375, panelHeight(.phone, landscape: false, letterKeys: false, rowSpacing: 4, adjustment: shortest), 2, false),
      (.phone, false, 375, panelHeight(.phone, landscape: false, letterKeys: true, rowSpacing: 7, adjustment: 0), 3, true),
      (.phone, true, 812, panelHeight(.phone, landscape: true, letterKeys: true, rowSpacing: 4, adjustment: shortest), 2, true),
      (.phone, true, 812, panelHeight(.phone, landscape: true, letterKeys: true, rowSpacing: 7, adjustment: 0), 2, false),
      (.tablet, false, 820, panelHeight(.tablet, landscape: false, letterKeys: true, rowSpacing: 4, adjustment: shortest), 3, false),
      // 比任何真实键盘都矮：三行要缩到 44pt 以下，改排满尺寸的两行。
      (.phone, false, 375, 150, 2, false),
    ]
    XCTAssertEqual(cases[0].height, 180)
    XCTAssertEqual(cases[3].height, 140)
    for item in cases {
      for build in [{ KeyboardMorePickerView(tools: tools, formFactor: item.form, landscape: item.landscape) as UIView },
                    { KeyboardSchemePickerView(selected: .quanpin, showsHeader: false, formFactor: item.form, landscape: item.landscape,
                                               onSelect: { _ in }, onClose: {}) as UIView }] {
        let panel = build()
        let label = "\(type(of: panel)) \(item.form) landscape \(item.landscape) in \(item.height)pt"
        panel.frame = CGRect(x: 0, y: 0, width: item.width, height: item.height)
        panel.layoutIfNeeded()
        let grid = try XCTUnwrap(descendants(panel).compactMap { $0 as? KeyboardPagedGridView }.first)
        let scroll = try XCTUnwrap(descendants(grid).compactMap { $0 as? UIScrollView }.first)
        XCTAssertEqual(grid.rows, item.rows, label)
        let layout = KeyboardPagedGridView.pickerLayout(
          preferredRows: KeyboardPagedGridView.pickerRows(formFactor: item.form, landscape: item.landscape),
          height: scroll.bounds.height, rowHeight: 52)
        XCTAssertEqual(layout.scale < 1, item.scaled, label)
        XCTAssertLessThanOrEqual(scroll.contentSize.height, scroll.bounds.height + 0.5, "no vertical scrolling: \(label)")
        let tiles = descendants(grid).filter { $0 is KeyboardFunctionTileView || $0 is KeyboardSchemeTileView }
        XCTAssertFalse(tiles.isEmpty, label)
        for tile in tiles {
          XCTAssertEqual(tile.bounds.height, layout.rowHeight, accuracy: 0.5, label)
          let frame = tile.convert(tile.bounds, to: scroll)
          XCTAssertGreaterThanOrEqual(frame.minY, -0.5, label)
          XCTAssertLessThanOrEqual(frame.maxY, scroll.bounds.height + 0.5, label)
          // 键面跟着格子缩小，文字不出格子。
          for text in descendants(tile).compactMap({ $0 as? UILabel }) where text.text?.isEmpty == false && !text.isHidden {
            XCTAssertLessThanOrEqual(text.frame.maxY, tile.bounds.height + 1, label)
          }
        }
        let dots = try XCTUnwrap(descendants(panel).compactMap { $0 as? KeyboardPagerDotsView }.first)
        XCTAssertLessThanOrEqual(dots.convert(dots.bounds, to: panel).maxY, item.height + 0.5, label)
        XCTAssertEqual(dots.count, grid.pageCount, label)
      }
    }
  }

  /// 缩小的图块整个键面按同一比例缩小：字号跟着格子高度缩放，触摸区域仍是整个格子，无障碍信息不变。
  func testFunctionTileScalesItsFaceWithTheCell() throws {
    let tool = KeyboardTool(id: "fullwidth", title: "全角", face: .glyph("全"), isToggle: true, selected: true) {}
    let tile = KeyboardFunctionTileView(tool: tool, skin: KeyboardTheme.current)
    tile.frame = CGRect(x: 0, y: 0, width: 80, height: 52)
    tile.layoutIfNeeded()
    let title = try XCTUnwrap(tile.subviews.compactMap { $0 as? UILabel }.first { $0.text == "全角" })
    XCTAssertEqual(title.font.pointSize, 12.5, accuracy: 0.01)
    let label = tile.accessibilityLabel, value = tile.accessibilityValue, traits = tile.accessibilityTraits
    tile.frame = CGRect(x: 0, y: 0, width: 80, height: 44)
    tile.layoutIfNeeded()
    XCTAssertEqual(title.font.pointSize, 12.5 * 44 / 52, accuracy: 0.01)
    XCTAssertLessThanOrEqual(title.frame.maxY, 45)
    XCTAssertEqual(tile.accessibilityLabel, label)
    XCTAssertEqual(tile.accessibilityValue, value)
    XCTAssertEqual(tile.accessibilityTraits, traits)
    XCTAssertTrue(tile.point(inside: CGPoint(x: 2, y: 42), with: nil), "the whole cell stays the touch target")
  }

  /// 高度变化让行数改变时网格重新分页，停在含有原来那一页第一个图块的页上，页码圆点跟着换数量。
  func testPickerGridRepagesWhenTheRowCountChanges() throws {
    let tools = (0..<20).map { index in KeyboardTool(id: "tool\(index)", title: "工具\(index)", face: .glyph("\(index)")) {} }
    let panel = KeyboardMorePickerView(tools: tools, formFactor: .phone)
    panel.frame = CGRect(x: 0, y: 0, width: 375, height: 230)
    panel.layoutIfNeeded()
    let grid = try XCTUnwrap(descendants(panel).compactMap { $0 as? KeyboardPagedGridView }.first)
    let dots = try XCTUnwrap(descendants(panel).compactMap { $0 as? KeyboardPagerDotsView }.first)
    XCTAssertEqual(grid.rows, 3)
    XCTAssertEqual(panel.pageCount, 2)
    grid.scrollToPage(1, animated: false)

    // 第 2 页从第 13 个图块开始；两行每页 8 个时它在第 2 页。
    panel.frame.size.height = 150
    panel.layoutIfNeeded()
    XCTAssertEqual(grid.rows, 2)
    XCTAssertEqual(panel.pageCount, 3)
    XCTAssertEqual(dots.count, 3)
    XCTAssertEqual(panel.currentPage, 1)
    let scroll = try XCTUnwrap(descendants(grid).compactMap { $0 as? UIScrollView }.first)
    XCTAssertEqual(scroll.contentOffset.x, scroll.bounds.width, accuracy: 0.5)

    // 两行的第 3 页从第 17 个图块开始；回到三行时它在第 2 页。
    grid.scrollToPage(2, animated: false)
    panel.frame.size.height = 230
    panel.layoutIfNeeded()
    XCTAssertEqual(grid.rows, 3)
    XCTAssertEqual(panel.pageCount, 2)
    XCTAssertEqual(dots.count, 2)
    XCTAssertEqual(panel.currentPage, 1)
    for tile in descendants(grid).compactMap({ $0 as? KeyboardFunctionTileView }) {
      XCTAssertEqual(tile.bounds.height, KeyboardFunctionTileView.height, accuracy: 0.5)
    }
  }

  /// iPad 键盘每页显示 6 × 3 个图块，手机竖屏 4 × 3，手机横屏放不下三行，仍是 4 × 2。
  func testTheTabletMenuHoldsEighteenTilesAPage() {
    let tools = (0..<20).map { index in KeyboardTool(id: "tool\(index)", title: "工具\(index)", face: .glyph("\(index)")) {} }
    let tablet = KeyboardMorePickerView(tools: tools, formFactor: .tablet)
    tablet.frame = CGRect(x: 0, y: 0, width: 820, height: 237)
    tablet.layoutIfNeeded()
    XCTAssertEqual(tablet.pageCount, 2)
    let phone = KeyboardMorePickerView(tools: tools, formFactor: .phone)
    phone.frame = CGRect(x: 0, y: 0, width: 380, height: 201)
    phone.layoutIfNeeded()
    XCTAssertEqual(phone.pageCount, 2)
    let grid = descendants(tablet).compactMap { $0 as? KeyboardPagedGridView }.first
    XCTAssertEqual(grid?.tilesPerPage, 18)
    let landscape = KeyboardMorePickerView(tools: tools, formFactor: .phone, landscape: true)
    XCTAssertEqual(descendants(landscape).compactMap { $0 as? KeyboardPagedGridView }.first?.tilesPerPage, 8)
    XCTAssertEqual(KeyboardPagedGridView.pickerRows(formFactor: .tablet, landscape: true), 3)
  }

  /// 翻页交给滚动视图自己的分页：分页打开，自带的 pan 开着、没有另装的拖动手势，从图块上开始的拖动能取消图块的触摸。
  func testPagedGridUsesSystemPagingFromTiles() throws {
    let tools = (0..<20).map { index in KeyboardTool(id: "tool\(index)", title: "工具\(index)", face: .glyph("\(index)")) {} }
    let panel = KeyboardMorePickerView(tools: tools, formFactor: .phone)
    panel.frame = CGRect(x: 0, y: 0, width: 380, height: 201)
    panel.layoutIfNeeded()
    let scroll = try XCTUnwrap(descendants(panel).compactMap { $0 as? UIScrollView }.first)
    let tile = try XCTUnwrap(descendants(panel).compactMap { $0 as? KeyboardFunctionTileView }.first)
    XCTAssertTrue(scroll.isPagingEnabled)
    XCTAssertTrue(scroll.panGestureRecognizer.isEnabled)
    XCTAssertEqual(scroll.gestureRecognizers?.filter { $0 is UIPanGestureRecognizer }.count, 1, "only the scroll view's own pan")
    XCTAssertFalse(scroll.delaysContentTouches)
    XCTAssertTrue(scroll.canCancelContentTouches)
    XCTAssertTrue(scroll.touchesShouldCancel(in: tile))
  }

  /// 反向拖动或布局中断减速时，分页网格必须回到最近的整页，避免下一次手势从半页继续。
  func testPagedGridSettlesAfterInterruptedDrag() throws {
    let tools = (0..<20).map { index in KeyboardTool(id: "tool\(index)", title: "工具\(index)", face: .glyph("\(index)")) {} }
    let panel = KeyboardMorePickerView(tools: tools, formFactor: .phone)
    panel.frame = CGRect(x: 0, y: 0, width: 380, height: 201)
    panel.layoutIfNeeded()
    let grid = try XCTUnwrap(descendants(panel).compactMap { $0 as? KeyboardPagedGridView }.first)
    let scroll = try XCTUnwrap(descendants(panel).compactMap { $0 as? UIScrollView }.first)
    let width = scroll.bounds.width
    grid.scrollToPage(1, animated: false)
    scroll.setContentOffset(CGPoint(x: width * 0.2, y: 0), animated: false)
    grid.scrollViewDidEndDragging(scroll, willDecelerate: false)
    XCTAssertEqual(scroll.contentOffset.x, 0, accuracy: 0.5)
    scroll.setContentOffset(CGPoint(x: width * 0.8, y: 0), animated: false)
    grid.scrollViewDidEndDragging(scroll, willDecelerate: false)
    XCTAssertEqual(scroll.contentOffset.x, width, accuracy: 0.5)
    XCTAssertEqual(grid.currentPage, 1)
  }

  /// Windows 上的 Ctrl+Shift+Alt+C 组合键在 iOS 上没有键可按，所以菜单把它放在最后一页；点这个图块会关闭菜单并提示已生效。
  func testTheClearCacheCardClearsAndSaysSo() throws {
    let controller = makeController(width: 390)
    // 清缓存要问会话，会话在键盘出现时才建（#10634）。
    controller.viewWillAppear(false)
    let panel = try openMenu(in: controller)
    let scroll = try XCTUnwrap(descendants(panel).compactMap { $0 as? UIScrollView }.first)
    let card = try tile("moreCard-清除候选缓存", in: controller)
    XCTAssertEqual(page(of: card, in: scroll), panel.pageCount - 1, "清除候选缓存 is on the last page")
    card.sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()

    XCTAssertFalse(
      descendants(controller.view).contains { $0.accessibilityIdentifier == "keyboardMorePicker" },
      "the panel stayed open over the message")
    let label = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "diagnosticLabel" } as? UILabel)
    XCTAssertEqual(label.text, "已清除候选缓存")
    XCTAssertFalse(label.isHidden)
  }

  /// 「隐私模式」是开关：点按后菜单不关闭，值存在 App Group 中，新建的键盘也保持这个状态。
  func testIncognitoIsASwitchThatPersists() throws {
    KeyboardPrivacyPreference.incognito = false
    let controller = makeController(width: 390)
    let panel = try openMenu(in: controller)
    let incognito = try tile("moreCard-隐私模式", in: controller)
    XCTAssertEqual(incognito.accessibilityValue, "已关闭")
    incognito.sendActions(for: .primaryActionTriggered)
    XCTAssertTrue(KeyboardPrivacyPreference.incognito)
    XCTAssertEqual(try tile("moreCard-隐私模式", in: controller).accessibilityValue, "已开启")
    XCTAssertNotNil(panel.superview, "a switch keeps the menu open")
    XCTAssertTrue(KeyboardFeedbackPreference.defaults.bool(forKey: KeyboardPrivacyPreference.incognitoKey))

    let next = makeController(width: 390)
    _ = try openMenu(in: next)
    XCTAssertEqual(try tile("moreCard-隐私模式", in: next).accessibilityValue, "已开启")
    try tile("moreCard-隐私模式", in: next).sendActions(for: .primaryActionTriggered)
    XCTAssertFalse(KeyboardPrivacyPreference.incognito)
  }

  /// 「模糊音」只对中文模式下的拼音方案有意义，所以其他情况下图块变暗。
  func testFuzzyPinyinFollowsTheScheme() throws {
    let previousScheme = InputSchemePreference.scheme
    let previousEnabled = InputSchemePreference.enabledSchemes
    defer {
      InputSchemePreference.enabledSchemes = previousEnabled
      InputSchemePreference.scheme = previousScheme
    }
    InputSchemePreference.enabledSchemes = ChineseInputScheme.allCases
    InputSchemePreference.scheme = .quanpin
    _ = InputSchemePreference.update { selection in
      selection.enabled = ChineseInputScheme.allCases
      selection.scheme = .quanpin
    }
    let controller = makeController(width: 390)
    _ = try openMenu(in: controller)
    XCTAssertTrue(try tile("moreCard-模糊音", in: controller).isEnabled)
    // 英文模式不动拼写规则。
    try button("moreShortcut", in: controller).sendActions(for: .primaryActionTriggered)
    try button("bottomLanguageKey", in: controller).sendActions(for: .primaryActionTriggered)
    _ = try openMenu(in: controller)
    XCTAssertFalse(try tile("moreCard-模糊音", in: controller).isEnabled)
    XCTAssertEqual(try tile("moreCard-模糊音", in: controller).accessibilityValue, "不可用")
  }

  /// 工具栏图标菜单里的「双拼键位提示」与设置页的同一行：点一下写成共享文档里的 `touch_shuangpin_key_hints`，
  /// 双拼 26 键的键面当场画上声母韵母、字母让出底部那一条，再点一下收起。
  func testShuangpinKeyHintsTileWritesTheSharedSwitch() throws {
    let previousScheme = InputSchemePreference.scheme
    let previousEnabled = InputSchemePreference.enabledSchemes
    let previousHints = KeyboardLayoutPreference.shuangpinKeyHints
    addTeardownBlock {
      InputSchemePreference.enabledSchemes = previousEnabled
      InputSchemePreference.scheme = previousScheme
      KeyboardLayoutPreference.shuangpinKeyHints = previousHints
    }
    selectScheme(.shuangpin)
    KeyboardLayoutPreference.shuangpinKeyHints = false
    XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences {
      $0[KeyboardLayoutPreference.shuangpinKeyHintsDocumentKey] = false
    })

    let controller = makeController(width: 390)
    controller.viewWillAppear(false)
    controller.view.layoutIfNeeded()
    let q = try XCTUnwrap(descendants(controller.view).first { $0.accessibilityLabel == "字母 Q" } as? KeyboardKeyButton)
    XCTAssertTrue(try XCTUnwrap(hint(of: q)).isHidden, "the face starts without hints")

    let panel = try openMenu(in: controller)
    XCTAssertTrue(try tile("moreCard-双拼键位提示", in: controller).isEnabled)
    XCTAssertEqual(try tile("moreCard-双拼键位提示", in: controller).accessibilityValue, "已关闭")
    try tile("moreCard-双拼键位提示", in: controller).sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(MetasequoiaInputSessionBridge.loadSharedPreferences()?[KeyboardLayoutPreference.shuangpinKeyHintsDocumentKey] as? Bool,
                   true, "the switch goes into the document the settings app reads")
    XCTAssertTrue(KeyboardLayoutPreference.shuangpinKeyHints, "the App Group mirror follows it")
    XCTAssertEqual(try tile("moreCard-双拼键位提示", in: controller).accessibilityValue, "已开启")
    XCTAssertNotNil(panel.superview, "a switch keeps the menu open")
    XCTAssertFalse(try XCTUnwrap(hint(of: q)).isHidden, "the key redraws without waiting for the keyboard to come back")
    XCTAssertEqual(q.configuration?.contentInsets.bottom, 11, "and the letter makes room for the hint")

    try tile("moreCard-双拼键位提示", in: controller).sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(MetasequoiaInputSessionBridge.loadSharedPreferences()?[KeyboardLayoutPreference.shuangpinKeyHintsDocumentKey] as? Bool,
                   false)
    XCTAssertTrue(try XCTUnwrap(hint(of: q)).isHidden)
    XCTAssertEqual(q.configuration?.contentInsets.bottom, 0)
  }

  /// 提示只画在双拼 26 键上：全拼、九键、五笔和英文模式下图块变暗但不隐藏，与「模糊音」一样。
  func testShuangpinKeyHintsTileIsDimmedAwayFromTheShuangpinLetterKeys() throws {
    let previousScheme = InputSchemePreference.scheme
    let previousEnabled = InputSchemePreference.enabledSchemes
    addTeardownBlock {
      InputSchemePreference.enabledSchemes = previousEnabled
      InputSchemePreference.scheme = previousScheme
    }
    selectScheme(.quanpin)
    let controller = makeController(width: 390)
    controller.viewWillAppear(false)
    _ = try openMenu(in: controller)
    XCTAssertFalse(try tile("moreCard-双拼键位提示", in: controller).isEnabled)
    XCTAssertEqual(try tile("moreCard-双拼键位提示", in: controller).accessibilityValue, "不可用")
  }

  /// 把共享文档里的输入方案设成 `scheme`：键盘出现时按文档对齐方案，只改 defaults 不够。
  private func selectScheme(_ scheme: ChineseInputScheme) {
    let written = InputSchemePreference.update { selection in
      selection.enabled = ChineseInputScheme.allCases
      selection.scheme = scheme
    }
    XCTAssertEqual(written?.scheme, scheme, "测试版本里有 \(scheme.title)，文档才会接受这一次选择")
  }

  /// 键面底部的双拼提示，即按键里那枚 9pt 的标签。
  private func hint(of key: UIButton) -> UILabel? {
    key.subviews.compactMap { $0 as? UILabel }.first { $0.font.pointSize == 9 }
  }

  /// 菜单自己的开关把 `fuzzy_pinyin` 同时写入会话和文档：用户选过的规则集保持不变，空的规则集则填满。
  func testFuzzyPinyinSwitchKeepsTheChosenRules() throws {
    let state = FileManager.default.temporaryDirectory
      .appendingPathComponent("msime-fuzzy-switch-\(UUID().uuidString)", isDirectory: true)
    defer { try? FileManager.default.removeItem(at: state) }
    XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences(stateRoot: state) {
      $0[FuzzyPinyinPreference.documentKey] = ["enabled": false, "seeded": true, "rules": ["z-zh", "n-l"]]
    })
    let bridge = MetasequoiaInputSessionBridge(stateRoot: state)
    XCTAssertTrue(bridge.setFuzzyPinyinEnabled(true))
    var stored = FuzzyPinyinPreference.settings(in: MetasequoiaInputSessionBridge.loadSharedPreferences(stateRoot: state))
    XCTAssertEqual(stored?.enabled, true)
    XCTAssertEqual(stored?.rules, ["z-zh", "n-l"])
    XCTAssertEqual(FuzzyPinyinPreference.settings(in: bridge.sharedPreferences), stored, "the session runs what the document says")
    XCTAssertEqual(bridge.fuzzyPinyinRulesApplied, stored?.bits)

    XCTAssertTrue(bridge.setFuzzyPinyinEnabled(false))
    stored = FuzzyPinyinPreference.settings(in: MetasequoiaInputSessionBridge.loadSharedPreferences(stateRoot: state))
    XCTAssertEqual(stored?.enabled, false)
    XCTAssertEqual(stored?.rules, ["z-zh", "n-l"], "switching off keeps the chosen rules for next time")
    XCTAssertEqual(bridge.fuzzyPinyinRulesApplied, 0)

    // 规则被全部清空的文档在打开开关时得到所有规则，所以打开开关总会有效果。
    XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences(stateRoot: state) {
      $0[FuzzyPinyinPreference.documentKey] = ["enabled": false, "seeded": true, "rules": [String]()]
    })
    let fresh = MetasequoiaInputSessionBridge(stateRoot: state)
    XCTAssertTrue(fresh.setFuzzyPinyinEnabled(true))
    stored = FuzzyPinyinPreference.settings(in: MetasequoiaInputSessionBridge.loadSharedPreferences(stateRoot: state))
    XCTAssertEqual(stored?.rules, Set(FuzzyPinyinPreference.ruleIDs))
    XCTAssertEqual(stored?.seeded, true)
  }

  /// 「键盘调整」在整块键盘上盖一层遮罩：下面的键盘照常画，但触摸都落在遮罩上；手机竖屏四个柄和三个按钮都在。上沿柄实时预览高度，不保存；「确认」才存下并关掉遮罩。
  func testKeyboardAdjustCoversTheKeyboardAndSavesOnConfirm() throws {
    let controller = makeController(width: 390)
    let heightConstraint = try XCTUnwrap(controller.view.constraints.first { $0.identifier == "keyboardHeight" })
    let start = heightConstraint.constant
    let overlay = try openAdjust(in: controller)
    XCTAssertFalse(descendants(controller.view).contains { $0.accessibilityIdentifier == "keyboardMorePicker" })
    XCTAssertEqual(overlay.frame, controller.view.bounds, "the overlay covers the whole keyboard view")
    XCTAssertTrue(overlay.accessibilityViewIsModal)
    XCTAssertEqual(overlay.keyboardFrame.maxY, controller.view.bounds.maxY, accuracy: 0.5, "键区贴着窗口底部")
    XCTAssertGreaterThan(overlay.keyboardFrame.minY, 0, "调整期间窗口比键区高一截，键区上方那段留给遮罩")
    let space = try button("spaceKey", in: controller)
    XCTAssertEqual(space.superview?.alpha, 1, "the keyboard stays drawn under the overlay as the preview")
    let center = space.convert(CGPoint(x: space.bounds.midX, y: space.bounds.midY), to: controller.view)
    XCTAssertTrue(controller.view.hitTest(center, with: nil)?.isDescendant(of: overlay) ?? false, "the keys take no touches")
    for identifier in ["keyboardAdjustTop", "keyboardAdjustBottom", "keyboardAdjustLeft", "keyboardAdjustRight",
                       "keyboardAdjustReset", "keyboardAdjustMove", "keyboardAdjustConfirm"] {
      XCTAssertFalse(try view(identifier, in: overlay).isHidden, identifier)
    }
    XCTAssertEqual(try view("keyboardAdjustTop", in: overlay).accessibilityLabel, "键盘高度")
    XCTAssertEqual(try view("keyboardAdjustBottom", in: overlay).accessibilityLabel, "键盘底部高度")
    XCTAssertEqual(try view("keyboardAdjustLeft", in: overlay).accessibilityLabel, "键盘宽度（左边）")
    XCTAssertEqual(try view("keyboardAdjustRight", in: overlay).accessibilityLabel, "键盘宽度（右边）")
    XCTAssertEqual(try view("keyboardAdjustMove", in: overlay).accessibilityCustomActions?.map(\.name), ["向左移", "向右移"])
    XCTAssertEqual(try view("keyboardAdjustReset", in: overlay).accessibilityLabel, "重置")
    XCTAssertEqual(try view("keyboardAdjustMove", in: overlay).accessibilityLabel, "移动")
    XCTAssertEqual(try view("keyboardAdjustConfirm", in: overlay).accessibilityLabel, "确认")
    XCTAssertEqual(accessibilityOrder(overlay), ["keyboardAdjustTop", "keyboardAdjustLeft", "keyboardAdjustReset", "keyboardAdjustMove",
                                                 "keyboardAdjustConfirm", "keyboardAdjustRight", "keyboardAdjustBottom"])

    // 读屏的增大对应 5% 的步长；只预览，不保存。窗口在打开时先往上撑出一段余量，键区在这段余量里升降，
    // 拖到顶住才再撑一截，所以 5% 这一小步窗口不动、键区自己长高，遮罩的上沿括号跟着键区走。
    let keyBlock = KeyboardViewController.keyBlockHeight(
      keyHeight: KeyboardHeightPercent.portraitKeyHeight(tablet: false), rows: 4, rowSpacing: CGFloat(KeyboardLayoutPreference.rowSpacing))
    let top = try view("keyboardAdjustTop", in: overlay)
    let afterOpen = heightConstraint.constant
    XCTAssertGreaterThan(afterOpen, start, "调整开始时窗口先往上撑出一段余量")
    XCTAssertEqual(top.accessibilityValue, "100%")
    XCTAssertEqual((try view("keyboardAdjustReadout", in: overlay) as? UILabel)?.text, "高度 100% · 抬高 0 点")
    top.accessibilityIncrement()
    let preview = KeyboardViewController.heightAdjustment(percent: 105, keyBlock: keyBlock)
    XCTAssertEqual(heightConstraint.constant, afterOpen, accuracy: 0.5, "一小步拖动还在余量里，窗口不动")
    XCTAssertEqual(overlay.keyboardFrame.height, start + preview, accuracy: 0.5, "键区真的跟着长高了预览这么多")
    XCTAssertEqual(overlay.keyboardFrame.maxY, controller.view.bounds.maxY, accuracy: 0.5, "键区仍然贴着窗口底部")
    XCTAssertEqual(top.accessibilityValue, "105%")
    XCTAssertEqual((try view("keyboardAdjustReadout", in: overlay) as? UILabel)?.text, "高度 105% · 抬高 0 点")
    XCTAssertEqual(KeyboardLayoutPreference.heightAdjustment, 0, "nothing is saved before 确认")

    try control("keyboardAdjustConfirm", in: overlay).sendActions(for: .primaryActionTriggered)
    XCTAssertFalse(descendants(controller.view).contains { $0 is KeyboardAdjustOverlay })
    XCTAssertEqual(KeyboardLayoutPreference.heightAdjustment, Double(preview))
    XCTAssertEqual(MetasequoiaInputSessionBridge.loadSharedPreferences()?["touch_keyboard_height_adjustment"] as? Int, Int(preview),
                   "the height goes to the shared document the settings app reads")
    XCTAssertEqual(heightConstraint.constant, start + preview, accuracy: 0.5)
  }

  /// 下沿柄抬高整块键盘，高度反向变化，所以键盘视图的高度（上沿）不变；抬起来的地方不是键盘。拖动期间键区就跟着抬起来、下方露出的是遮罩，收起键盘按确认保存后才真正落定；抬高只存本机。
  func testBottomHandleLiftsTheKeyboardWithTheTopEdgeFixedAndSavesWhenTheKeyboardGoesAway() throws {
    let controller = makeController(width: 390)
    let heightConstraint = try XCTUnwrap(controller.view.constraints.first { $0.identifier == "keyboardHeight" })
    let overlay = try openAdjust(in: controller)
    let afterOpen = heightConstraint.constant
    let bottom = try view("keyboardAdjustBottom", in: overlay)
    bottom.accessibilityIncrement()
    XCTAssertEqual(heightConstraint.constant, afterOpen, accuracy: 0.5, "the top edge stays put")
    try layoutAtRequestedHeight(controller)
    let height = controller.view.bounds.height
    XCTAssertEqual(try keyArea(controller).frame.maxY, height - 4 - KeyboardFormFactor.phone.padding.bottom, accuracy: 0.5,
                   "抬高在拖动时就作用在键区上")
    XCTAssertEqual(overlay.keyboardFrame.maxY, height - 4, accuracy: 0.5, "外框跟着抬高走")
    XCTAssertEqual(bottom.accessibilityValue, "抬高 4 点")
    XCTAssertTrue((try view("keyboardAdjustReadout", in: overlay) as? UILabel)?.text?.hasSuffix("抬高 4 点") ?? false,
                  "读数跟着抬高走")
    XCTAssertEqual(KeyboardLayoutPreference.placement, .standard, "nothing is saved yet")

    controller.viewWillDisappear(false)
    XCTAssertFalse(descendants(controller.view).contains { $0 is KeyboardAdjustOverlay })
    XCTAssertEqual(KeyboardLayoutPreference.placement.bottomLift, 4, "putting the keyboard away saves, as 确认 does")
    XCTAssertEqual(KeyboardLayoutPreference.heightAdjustment, -4)
    XCTAssertNil(MetasequoiaInputSessionBridge.loadSharedPreferences()?[KeyboardLayoutPreference.bottomLiftKey],
                 "the lift stays on this device")
  }

  /// 左右柄收窄整块键盘（工具栏和按键区一起），另一侧的边不动；空出来的地方点下去不落到键上。「重置」回到全宽居中，不保存。
  func testSideHandlesNarrowTheWholeKeyboardWithTheOtherEdgeFixed() throws {
    let controller = makeController(width: 390)
    let overlay = try openAdjust(in: controller)
    let padding = KeyboardFormFactor.phone.padding
    try view("keyboardAdjustLeft", in: overlay).accessibilityDecrement()
    try layoutAtRequestedHeight(controller)
    let root = try keyArea(controller)
    XCTAssertEqual(root.frame.maxX, 390 - padding.trailing, accuracy: 0.5, "the right edge stays put")
    XCTAssertEqual(root.frame.minX, 390 * 0.05 + padding.leading, accuracy: 0.5)
    XCTAssertEqual(try view("keyboardAdjustLeft", in: overlay).accessibilityValue, "95%")
    let toolbar = try view("keyboardShortcutBar", in: controller)
    XCTAssertGreaterThanOrEqual(toolbar.convert(toolbar.bounds, to: controller.view).minX, root.frame.minX - 0.5,
                                "the toolbar narrows with the keys")

    try view("keyboardAdjustRight", in: overlay).accessibilityDecrement()
    try layoutAtRequestedHeight(controller)
    XCTAssertEqual(root.frame.minX, 390 * 0.05 + padding.leading, accuracy: 0.5, "the left edge stays put")
    XCTAssertEqual(root.frame.maxX, 390 * 0.95 - padding.trailing, accuracy: 0.5)
    XCTAssertEqual(overlay.keyboardFrame.minX, 390 * 0.05, accuracy: 0.5)
    XCTAssertEqual(overlay.keyboardFrame.width, 390 * 0.9, accuracy: 0.5)

    try control("keyboardAdjustReset", in: overlay).sendActions(for: .primaryActionTriggered)
    try layoutAtRequestedHeight(controller)
    XCTAssertEqual(root.frame.minX, padding.leading, accuracy: 0.5)
    XCTAssertEqual(root.frame.maxX, 390 - padding.trailing, accuracy: 0.5)
    XCTAssertEqual(KeyboardLayoutPreference.placement, .standard)

    try view("keyboardAdjustRight", in: overlay).accessibilityDecrement()
    try view("keyboardAdjustRight", in: overlay).accessibilityDecrement()
    try control("keyboardAdjustConfirm", in: overlay).sendActions(for: .primaryActionTriggered)
    try layoutAtRequestedHeight(controller)
    XCTAssertEqual(KeyboardLayoutPreference.placement, KeyboardPlacement(bottomLift: 0, widthPercent: 90, positionX: 0))
    XCTAssertEqual(root.frame.maxX, 390 * 0.9 - padding.trailing, accuracy: 0.5)
    let gutter = CGPoint(x: 390 - 10, y: root.frame.midY)
    XCTAssertFalse(controller.view.hitTest(gutter, with: nil)?.isDescendant(of: root) ?? false, "the uncovered side is not a key")
  }

  /// iPhone 横屏不抬高、不收窄：只留上沿柄，没有「移动」；存下的摆放保留，但不画出来。
  func testPhoneLandscapeOnlyAdjustsTheHeight() throws {
    KeyboardLayoutPreference.placement = KeyboardPlacement(bottomLift: 40, widthPercent: 80, positionX: 0)
    let controller = KeyboardViewController()
    controller.traitOverrides.userInterfaceIdiom = .phone
    controller.traitOverrides.verticalSizeClass = .compact
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: 844, height: KeyboardViewController.keyboardHeight(.phone, landscape: true))
    controller.view.layoutIfNeeded()
    let overlay = try openAdjust(in: controller)
    XCTAssertFalse(try view("keyboardAdjustTop", in: overlay).isHidden)
    for identifier in ["keyboardAdjustBottom", "keyboardAdjustLeft", "keyboardAdjustRight", "keyboardAdjustMove"] {
      XCTAssertTrue(try view(identifier, in: overlay).isHidden, identifier)
    }
    XCTAssertEqual(accessibilityOrder(overlay), ["keyboardAdjustTop", "keyboardAdjustReset", "keyboardAdjustConfirm"],
                   "VoiceOver reaches only what is shown")
    // 存下的抬高和宽度都不画出来：外框还是整宽、贴着窗口底部。窗口在调整期间比键区高一截（那段余量留给拖动），所以不比整个视图。
    XCTAssertEqual(overlay.keyboardFrame.minX, 0, accuracy: 0.5)
    XCTAssertEqual(overlay.keyboardFrame.width, controller.view.bounds.width, accuracy: 0.5)
    XCTAssertEqual(overlay.keyboardFrame.maxY, controller.view.bounds.maxY, accuracy: 0.5,
                   "the stored lift is not drawn")
    try control("keyboardAdjustConfirm", in: overlay).sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(KeyboardLayoutPreference.placement, KeyboardPlacement(bottomLift: 40, widthPercent: 80, positionX: 0),
                   "and confirming keeps them for portrait")

    // 横屏里为了恢复高度点「重置」再确认（或直接收起键盘），竖屏的抬高、宽度和位置照样保留。
    let again = try openAdjust(in: controller)
    try view("keyboardAdjustTop", in: again).accessibilityIncrement()
    try control("keyboardAdjustReset", in: again).sendActions(for: .primaryActionTriggered)
    try control("keyboardAdjustConfirm", in: again).sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(KeyboardLayoutPreference.heightAdjustment, 0, "the height resets")
    XCTAssertEqual(KeyboardLayoutPreference.placement, KeyboardPlacement(bottomLift: 40, widthPercent: 80, positionX: 0),
                   "resetting in landscape leaves the portrait placement alone")
    let dismissed = try openAdjust(in: controller)
    try control("keyboardAdjustReset", in: dismissed).sendActions(for: .primaryActionTriggered)
    controller.viewWillDisappear(false)
    XCTAssertEqual(KeyboardLayoutPreference.placement, KeyboardPlacement(bottomLift: 40, widthPercent: 80, positionX: 0))
  }

  /// 单手模式时宽度和位置不生效：没有左右柄，「移动」只改抬高。
  func testOneHandedModeHidesTheSideHandlesAndMoveOnlyLifts() throws {
    KeyboardLayoutPreference.oneHanded = .right
    let controller = makeController(width: 390)
    let overlay = try openAdjust(in: controller)
    XCTAssertTrue(try view("keyboardAdjustLeft", in: overlay).isHidden)
    XCTAssertTrue(try view("keyboardAdjustRight", in: overlay).isHidden)
    XCTAssertFalse(try view("keyboardAdjustBottom", in: overlay).isHidden)
    let move = try view("keyboardAdjustMove", in: overlay)
    XCTAssertFalse(move.isHidden)
    XCTAssertNil(move.accessibilityCustomActions, "no sideways actions while the width does not apply")
    XCTAssertEqual(accessibilityOrder(overlay), ["keyboardAdjustTop", "keyboardAdjustReset", "keyboardAdjustMove",
                                                 "keyboardAdjustConfirm", "keyboardAdjustBottom"])
    move.accessibilityIncrement()
    XCTAssertEqual(move.accessibilityValue, "抬高 4 点")
    try control("keyboardAdjustConfirm", in: overlay).sendActions(for: .primaryActionTriggered)
    XCTAssertEqual(KeyboardLayoutPreference.placement, KeyboardPlacement(bottomLift: 4, widthPercent: 100, positionX: 500))
    XCTAssertEqual(KeyboardLayoutPreference.heightAdjustment, 0, "moving keeps the size")
  }

  /// 打开调整后才到的共享偏好重读不覆盖正在预览的高度（键盘出现时发出的重读可能晚到）；确认存的是预览值。
  func testAReloadedDocumentDoesNotReplaceThePreviewedHeight() throws {
    let controller = makeController(width: 390)
    let heightConstraint = try XCTUnwrap(controller.view.constraints.first { $0.identifier == "keyboardHeight" })
    let overlay = try openAdjust(in: controller)
    try view("keyboardAdjustTop", in: overlay).accessibilityIncrement()
    let previewed = heightConstraint.constant
    XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences { $0["touch_keyboard_height_adjustment"] = 30 })
    controller.viewWillAppear(false)
    let deadline = Date().addingTimeInterval(10)
    while KeyboardLayoutPreference.heightAdjustment != 30 && Date() < deadline {
      RunLoop.main.run(until: Date().addingTimeInterval(0.05))
    }
    XCTAssertEqual(KeyboardLayoutPreference.heightAdjustment, 30, "the reload arrived")
    XCTAssertTrue(descendants(controller.view).contains { $0 is KeyboardAdjustOverlay })
    XCTAssertEqual(heightConstraint.constant, previewed, accuracy: 0.5, "and left the preview alone")
    try control("keyboardAdjustConfirm", in: overlay).sendActions(for: .primaryActionTriggered)
    XCTAssertNotEqual(KeyboardLayoutPreference.heightAdjustment, 30, "确认 saves the previewed height")
  }

  /// 收窄到最窄（390 pt 宽时 62%，约 242 pt）时中间三个按钮仍排在左右柄之间：按钮在柄之上，盖住柄的中段时按住把手拖动会变成点「重置」或「确认」。
  func testTheNarrowestKeyboardKeepsTheButtonsClearOfTheSideHandles() throws {
    let controller = makeController(width: 390)
    let overlay = try openAdjust(in: controller)
    let left = try view("keyboardAdjustLeft", in: overlay)
    let right = try view("keyboardAdjustRight", in: overlay)
    for _ in 0..<10 { right.accessibilityDecrement() }
    try layoutAtRequestedHeight(controller)
    overlay.layoutIfNeeded()
    XCTAssertEqual(right.accessibilityValue, "\(KeyboardAdjustLayout.minimumWidthPercent(containerWidth: 390))%")
    XCTAssertLessThan(overlay.keyboardFrame.width, 250)
    for identifier in ["keyboardAdjustReset", "keyboardAdjustMove", "keyboardAdjustConfirm"] {
      let button = try view(identifier, in: overlay)
      XCTAssertFalse(button.isHidden, identifier)
      XCTAssertFalse(button.frame.intersects(left.frame), identifier)
      XCTAssertFalse(button.frame.intersects(right.frame), identifier)
      XCTAssertGreaterThanOrEqual(button.frame.width, 44, "\(identifier) stays a comfortable target")
    }
    XCTAssertTrue(overlay.hitTest(CGPoint(x: left.frame.midX, y: left.frame.midY), with: nil) === left, "the left grip drags")
    XCTAssertTrue(overlay.hitTest(CGPoint(x: right.frame.midX, y: right.frame.midY), with: nil) === right, "and so does the right")
  }

  /// 没打过字就打开「键盘调整」，再换到另一个输入框：遮罩关掉并按确认保存。验收时只有之前异步打过字母（记下了 `asynchronousInputDocument`）才会关。同一个输入框里的 `textDidChange`（宿主改了文字、移了光标）不关。
  func testSwitchingFieldsWithoutTypingClosesAndSavesTheAdjust() throws {
    let field = FieldProxy()
    try attach(field)
    let controller = makeController(width: 390)
    let overlay = try openAdjust(in: controller)
    try view("keyboardAdjustBottom", in: overlay).accessibilityIncrement()
    controller.textDidChange(nil)
    XCTAssertTrue(descendants(controller.view).contains { $0 is KeyboardAdjustOverlay }, "the same field keeps the overlay")
    XCTAssertEqual(KeyboardLayoutPreference.placement, .standard)

    field.documentIdentifier = UUID()
    controller.textDidChange(nil)
    XCTAssertFalse(descendants(controller.view).contains { $0 is KeyboardAdjustOverlay }, "another field closes it")
    XCTAssertEqual(KeyboardLayoutPreference.placement.bottomLift, 4, "and saves, as 确认 does")
    XCTAssertEqual(KeyboardLayoutPreference.heightAdjustment, -4)
  }

  /// 柄和「移动」在按下时就开始拖动，起点是按下的位置：`UIPanGestureRecognizer` 要先移动约 10 pt 才开始，边会一直落后手指这么多，更短的拖动不起作用。
  func testHandlesStartDraggingWhereTheFingerWentDown() throws {
    let controller = makeController(width: 390)
    let overlay = try openAdjust(in: controller)
    for identifier in ["keyboardAdjustTop", "keyboardAdjustBottom", "keyboardAdjustLeft", "keyboardAdjustRight", "keyboardAdjustMove"] {
      let recognizers = try view(identifier, in: overlay).gestureRecognizers ?? []
      XCTAssertFalse(recognizers.contains { $0 is UIPanGestureRecognizer }, identifier)
      let drags = recognizers.compactMap { $0 as? KeyboardAdjustOverlay.PartDrag }
      XCTAssertEqual(drags.count, 1, identifier)
      XCTAssertEqual(drags.first?.minimumPressDuration, 0, "\(identifier) begins on touch-down")
      XCTAssertEqual(drags.first?.allowableMovement, .greatestFiniteMagnitude, "\(identifier) is never cancelled by moving")
    }
  }

  /// 上沿把手的三道横线画在外框上沿与工具栏图标之间那一条里，与 Android 相同；收窄到最窄、图标挤到正中时也不压住图标。触摸区仍是上沿正中那一块。
  func testTheTopGripSitsAboveTheToolbarIcons() throws {
    let controller = makeController(width: 390)
    let overlay = try openAdjust(in: controller)
    let top = try view("keyboardAdjustTop", in: overlay)
    let right = try view("keyboardAdjustRight", in: overlay)
    for narrowed in [false, true] {
      if narrowed {
        for _ in 0..<10 { right.accessibilityDecrement() }
        try layoutAtRequestedHeight(controller)
      }
      overlay.layoutIfNeeded()
      top.layoutIfNeeded()
      let box = overlay.keyboardFrame
      XCTAssertEqual(top.frame.minY, box.minY, accuracy: 0.5)
      XCTAssertGreaterThanOrEqual(top.frame.height, 32, "the grip keeps its touch area")
      let lines = top.subviews.map { $0.convert($0.bounds, to: controller.view) }
      XCTAssertEqual(lines.count, 3)
      let bar = try view("keyboardShortcutBar", in: controller)
      let icons = bar.subviews.filter { !$0.isHidden && $0.bounds.width > 0 && $0 is UIButton }.map { button -> CGRect in
        let design = button is KeyboardBrandMarkButton ? KeyboardBrandMarkButton.discSide : KeyboardToolbarButton.iconSide
        let side = design * KeyboardToolbarButton.contentScale(rowHeight: button.bounds.height)
        let frame = button.convert(button.bounds, to: controller.view)
        return CGRect(x: frame.midX - side / 2, y: frame.midY - side / 2, width: side, height: side)
      }
      // 收窄后图标挤到正中，横线正下方就有图标，正是原来压住图标的情形。
      let below = icons.filter { icon in lines.contains { $0.minX < icon.maxX && icon.minX < $0.maxX } }
      if narrowed { XCTAssertFalse(below.isEmpty, "an icon sits under the grip once narrowed") }
      for line in lines {
        XCTAssertGreaterThanOrEqual(line.minY, box.minY, "narrowed \(narrowed): inside the frame")
        for icon in below {
          XCTAssertLessThanOrEqual(line.maxY, icon.minY, "narrowed \(narrowed): the grip stays above \(icon)")
        }
      }
    }
  }

  func testHeightPercentRoundTripsThroughPoints() {
    let keyBlock = KeyboardViewController.keyBlockHeight(keyHeight: 44, rows: 4, rowSpacing: 7)
    XCTAssertEqual(keyBlock, 197, "四排 44pt 手机按键与三个 7pt 行间距")
    XCTAssertEqual(KeyboardHeightPercent.portraitKeyBlockHeight(tablet: false, numberRow: true, rowSpacing: 7), keyBlock,
                   "a phone has no digit row")
    XCTAssertEqual(KeyboardHeightPercent.portraitKeyBlockHeight(tablet: true, numberRow: true, rowSpacing: 7), 5 * 54 + 4 * 7)
    XCTAssertEqual(KeyboardViewController.heightPercent(adjustment: 0, keyBlock: keyBlock), 100)
    XCTAssertEqual(KeyboardViewController.heightAdjustment(percent: 100, keyBlock: keyBlock), 0)
    // 按 197pt 的按键区换算：(197 - 12) / 197 ≈ 94%，(197 + 48) / 197 ≈ 124%。
    XCTAssertEqual(KeyboardViewController.heightPercent(adjustment: -12, keyBlock: keyBlock), 94)
    XCTAssertEqual(KeyboardViewController.heightPercent(adjustment: 48, keyBlock: keyBlock), 124)
    // 无论调节条要求多少，点数都限制在 iOS 的可调范围内，上限 80 对应 (197 + 80) / 197 ≈ 141%。
    XCTAssertEqual(KeyboardViewController.heightAdjustment(percent: 200, keyBlock: keyBlock), 80)
    XCTAssertEqual(KeyboardViewController.heightPercent(adjustment: 80, keyBlock: keyBlock), 141)
    XCTAssertEqual(KeyboardViewController.heightAdjustment(percent: 50, keyBlock: keyBlock), -12)
  }

  /// 读屏按顺序能走到的控件。
  private func accessibilityOrder(_ overlay: KeyboardAdjustOverlay) -> [String?] {
    (overlay.accessibilityElements ?? []).map { ($0 as? UIView)?.accessibilityIdentifier }
  }

  /// 只换 `documentIdentifier` 的输入框：测试宿主的 `textDocumentProxy` 没有文档，换它的标识就是宿主换了输入框（与 `EmailSuffixKeyboardTests` 的做法相同）。
  @MainActor
  private final class FieldProxy: NSObject, UITextDocumentProxy {
    var documentIdentifier = UUID()
    var documentContextBeforeInput: String? { "" }
    var documentContextAfterInput: String? { "" }
    var selectedText: String? { nil }
    var documentInputMode: UITextInputMode? { nil }
    var hasText: Bool { false }
    func insertText(_ text: String) {}
    func deleteBackward() {}
    func adjustTextPosition(byCharacterOffset offset: Int) {}
    func setMarkedText(_ markedText: String, selectedRange: NSRange) {}
    func unmarkText() {}
  }

  private static let proxySelector = #selector(getter: UIInputViewController.textDocumentProxy)

  /// 让 `KeyboardViewController` 的 `textDocumentProxy` 返回 `field`，用例结束时换回父类的实现。
  private func attach(_ field: FieldProxy) throws {
    let inherited = try XCTUnwrap(class_getInstanceMethod(UIInputViewController.self, Self.proxySelector))
    let original = method_getImplementation(inherited)
    let block: @convention(block) (AnyObject) -> AnyObject = { _ in field }
    let replacement = imp_implementationWithBlock(block)
    if !class_addMethod(KeyboardViewController.self, Self.proxySelector, replacement, method_getTypeEncoding(inherited)) {
      method_setImplementation(try XCTUnwrap(class_getInstanceMethod(KeyboardViewController.self, Self.proxySelector)), replacement)
    }
    addTeardownBlock {
      if let own = class_getInstanceMethod(KeyboardViewController.self, Self.proxySelector) {
        method_setImplementation(own, original)
      }
      imp_removeBlock(replacement)
    }
  }

  private func makeController(width: CGFloat) -> KeyboardViewController {
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: width, height: KeyboardViewController.defaultKeyboardHeight)
    controller.view.layoutIfNeeded()
    return controller
  }

  /// 从功能菜单打开「键盘调整」，按键盘请求的高度排好，返回遮罩。打开前把高度和摆放放回缺省。
  private func openAdjust(in controller: KeyboardViewController) throws -> KeyboardAdjustOverlay {
    _ = try openMenu(in: controller)
    try tile("moreCard-键盘调整", in: controller).sendActions(for: .primaryActionTriggered)
    try layoutAtRequestedHeight(controller)
    return try XCTUnwrap(descendants(controller.view).first { $0 is KeyboardAdjustOverlay } as? KeyboardAdjustOverlay)
  }

  /// 测试里的视图没有窗口，按高度约束的常量把它排好，与 `OneHandModeTests` 相同。
  private func layoutAtRequestedHeight(_ controller: KeyboardViewController) throws {
    controller.view.frame.size.height = try XCTUnwrap(controller.view.constraints.first { $0.identifier == "keyboardHeight" }).constant
    controller.view.layoutIfNeeded()
  }

  private func keyArea(_ controller: KeyboardViewController) throws -> KeyAreaStackView {
    try XCTUnwrap(descendants(controller.view).first { $0 is KeyAreaStackView } as? KeyAreaStackView)
  }

  private func view(_ identifier: String, in root: UIView) throws -> UIView {
    try XCTUnwrap(descendants(root).first { $0.accessibilityIdentifier == identifier }, "No view with accessibility identifier \(identifier).")
  }

  private func view(_ identifier: String, in controller: KeyboardViewController) throws -> UIView {
    try view(identifier, in: controller.view)
  }

  private func openMenu(in controller: KeyboardViewController) throws -> KeyboardMorePickerView {
    try button("moreShortcut", in: controller).sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
    return try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "keyboardMorePicker" } as? KeyboardMorePickerView)
  }

  private func page(of view: UIView, in scroll: UIScrollView) -> Int {
    guard scroll.bounds.width > 0 else { return 0 }
    return Int((view.convert(view.bounds, to: scroll).midX / scroll.bounds.width).rounded(.down))
  }

  private func descendants(_ view: UIView) -> [UIView] {
    [view] + view.subviews.flatMap { descendants($0) }
  }

  private func button(_ identifier: String, in controller: KeyboardViewController) throws -> UIButton {
    try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == identifier } as? UIButton,
      "No button with accessibility identifier \(identifier).")
  }

  private func tile(_ identifier: String, in controller: KeyboardViewController) throws -> UIControl {
    try control(identifier, in: controller.view)
  }

  private func control(_ identifier: String, in view: UIView) throws -> UIControl {
    try XCTUnwrap(
      descendants(view).first { $0.accessibilityIdentifier == identifier } as? UIControl,
      "No control with accessibility identifier \(identifier).")
  }
}
