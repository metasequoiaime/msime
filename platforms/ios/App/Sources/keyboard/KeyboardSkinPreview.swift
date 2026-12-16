import SwiftUI

/// 键盘预览在按键上方画什么。
enum KeyboardPreviewTopStrip: Equatable {
  /// 输入中的候选行，和键盘打字时显示的一样。
  case candidates
  /// 空闲时的工具栏：品牌圆片，依次是这些项目，最后是收起箭头。
  case toolbar([KeyboardPreviewToolbarItem])
  /// 完全不画顶栏，用于不需要保留键盘高度的预览。
  case hidden
  /// 不画工具栏内容，但保留 iOS 键盘稳定高度所需的顶栏空间。
  case reserved
}

/// 仅用于展示的键盘，不创建引擎会话，也不访问输入文档。字母层底行（26 键、14/18 键、9 键含右侧大回车）和顶部数字行按用户的「按键布局」画（`keyLayout`、`KeyboardPreviewLetterLayer`），与键盘对得上；不做高亮。
struct KeyboardSkinPreview: View {
  let skin: KeyboardTheme
  let nineKey: Bool
  /// 14 键或 18 键的字母网格；nil 画 26 键字母或九键。
  var letterGrid: LetterKeyGrid?
  var layout: KeyboardGeometry = KeyboardLayoutPreference.geometry
  var heightAdjustment: Double = 0
  var topStrip: KeyboardPreviewTopStrip = .candidates
  /// 「候选栏大小」的倍数：顶栏随它变矮或变高，按键不变；工具栏图标只随它缩小，与键盘的 `KeyboardToolbarButton.contentScale` 一致（#10137）。
  var stripScale: CGFloat = 1
  /// 在 q–p 键的上角画数字提示，和设计稿的键盘缩略图一样。
  var letterHints: Bool = false
  /// 字母层底行和顶部数字行按的「按键布局」（底行样式、「符」与「123」互换、顶部数字行）。默认读 App Group 镜像，即这台设备上用户自己的选择：皮肤、工具栏和 AI 皮肤各页想让人看到皮肤装到自己键盘上的样子，所以都按它画；键盘页按正在用的方案校正后传进来。中/英键跟 `layout.showsBottomLanguage`。
  var keyLayout: TouchKeyLayoutStyle = TouchKeyLayoutStyle.mirrored
  /// 九键双拼字母层空格后面的 0。
  var nineKeyZero: Bool = false
  /// 每个字母键的动作徽标（如「下滑·粘贴」），画在键下方；只传被单独改过动作的键，其余键不标。为 nil 时不启用。
  var letterBadges: [String: String]? = nil
  /// 点字母键的回调（参数是小写字母）；为 nil 时字母键不可点。仅 26 键字母层生效。
  var onLetterTap: ((String) -> Void)? = nil
  /// 点底行键的回调（空格、中/英、符、表情、回车、逗号、句号）；为 nil 时底行不可点。
  /// 键盘页用它让「点预览图里的空格」直接打开空格的上滑/下滑设置，与点字母键同一套。
  var onBottomKeyTap: ((TouchBottomRowLayout.Slot) -> Void)? = nil
  @Environment(\.colorScheme) private var colorScheme

  private var previewGeometry: KeyboardGeometry {
    skin.design?.iosLayout?.applying(to: layout) ?? layout
  }

  private var basePreviewPadding: NSDirectionalEdgeInsets {
    NSDirectionalEdgeInsets(top: 7, leading: 7, bottom: drawsHomeIndicator ? 0 : 7, trailing: 7)
  }

  private var previewPadding: NSDirectionalEdgeInsets {
    skin.design?.iosLayout?.applying(to: basePreviewPadding) ?? basePreviewPadding
  }

  private var keysWidth: CGFloat { 390 - previewPadding.leading - previewPadding.trailing }
  private var skinKeySpacing: CGFloat? { skin.design?.iosLayout?.keySpacing.map { CGFloat($0) } }

  private func color(_ value: UIColor) -> Color {
    Color(uiColor: resolved(value))
  }

  private func resolved(_ value: UIColor) -> UIColor {
    value.resolvedColor(with: UITraitCollection(userInterfaceStyle: colorScheme == .dark ? .dark : .light))
  }

  var body: some View {
    KeyboardPreviewCanvas(referenceHeight: canvasHeight) { keyboard }
      .accessibilityElement(children: .ignore)
      .accessibilityLabel("\(skin.title)，\(layoutTitle)完整键盘预览")
      .accessibilityIdentifier("fullKeyboardSkinPreview")
  }

  /// 390 点宽时的画布高度。带工具栏和无顶栏两种变体是设计稿的键盘缩略图（390 × 292，去掉工具栏为 234），按键下方以主屏指示条区域收尾；候选行变体保持原先的 260，不带该区域。
  private var referenceHeight: CGFloat {
    switch topStrip {
    case .candidates: 260 - Self.candidateStripHeight * (1 - stripScale)
    case .toolbar: 292 - Self.toolbarStripHeight * (1 - stripScale)
    case .hidden: 234
    case .reserved: 292 - Self.toolbarStripHeight * (1 - stripScale)
    }
  }

  /// 画布高度：设计稿高度加上用户拖出的高度调整；画顶部数字行时再加一排字母行和一道行距，字母键的大小因此不变，就像键盘打开数字行时整块变高一排。
  private var canvasHeight: CGFloat {
    let rowGaps: CGFloat = topStrip == .hidden ? 3 : 4
    let rowDelta = rowGaps * CGFloat(previewGeometry.rowSpacing - layout.rowSpacing)
    let padDelta = previewPadding.top + previewPadding.bottom - basePreviewPadding.top - basePreviewPadding.bottom
    let height: CGFloat = referenceHeight + heightAdjustment + rowDelta + padDelta
    guard letterLayer.numberRow else { return height }
    let spacing = CGFloat(previewGeometry.rowSpacing)
    let strip: CGFloat = switch topStrip {
    case .candidates: Self.candidateStripHeight * stripScale + spacing
    case .toolbar, .reserved: Self.toolbarStripHeight * stripScale + spacing
    case .hidden: 0
    }
    let padding = previewPadding.top + previewPadding.bottom + (drawsHomeIndicator ? Self.homeIndicatorHeight : 0)
    // 底行以上三排字母行和它们之间两道行距的高度。
    let letters = height - padding - strip - spacing - Self.bottomRowHeight
    return height + max((letters - 2 * spacing) / 3, 0) + spacing
  }

  /// 设计稿缩略图里两种顶栏的高度；缩放顶栏时画布高度同步增减这一段，按键大小因此不变。
  private static let candidateStripHeight: CGFloat = 32
  private static let toolbarStripHeight: CGFloat = 46
  private static let homeIndicatorHeight: CGFloat = 24
  private static let bottomRowHeight: CGFloat = 44
  /// 14 键第三排两端的功能键宽度，与真实手机键盘保持一致。
  private static let letterGridEdgeWidth: CGFloat = 44

  /// 26 键字母键宽度：第 1 排 10 个字母键在按键区里均分，三排字母键都取这个宽度，与真实键盘一致（第 3 排多出的宽度变成 ⇧/Z、M/⌫ 之间的空隙，而不是把字母键加宽）。键距跟随 `previewGeometry.keySpacing`。
  private var letterKeyWidth: CGFloat { (keysWidth - CGFloat(previewGeometry.keySpacing) * 9) / 10 }

  /// 工具栏图标和标志只随顶栏缩小、不随它放大。
  private var toolbarContentScale: CGFloat { min(1, stripScale) }

  private var drawsHomeIndicator: Bool { topStrip != .candidates }

  private var layoutTitle: String { nineKey ? "9 键" : letterGrid?.title ?? "26 键" }

  // Match the native nine-key sidebar proportions within the 390-point canvas.
  private var nineKeySidebarWidth: CGFloat { keysWidth * previewGeometry.sidebarRatio }

  private var keyboard: some View {
    VStack(spacing: 0) {
      VStack(spacing: previewGeometry.rowSpacing) {
        if topStrip != .hidden { strip }
        keys
      }
      .padding(.horizontal, previewPadding.leading)
      .padding(.top, previewPadding.top).padding(.bottom, previewPadding.bottom)
      if drawsHomeIndicator { homeIndicator }
    }
    .foregroundStyle(color(skin.keyForeground))
    .background(KeyboardSkinBackdrop(skin: skin))
    .clipShape(RoundedRectangle(cornerRadius: 12))
  }

  @ViewBuilder
  private var strip: some View {
    switch topStrip {
    case .candidates: candidateStrip
    case .toolbar(let items): toolbarStrip(items)
    case .hidden: EmptyView()
    case .reserved: Color.clear.frame(height: Self.toolbarStripHeight * stripScale)
    }
  }

  private var candidateStrip: some View {
    HStack(spacing: 10) {
      Text("ni hao").font(.caption).foregroundStyle(color(skin.accent))
      Text("你好").font(.subheadline.weight(.medium))
      Text("你号").font(.subheadline)
      Spacer(minLength: 0)
      Text(nineKey ? "九键" : letterGrid?.title ?? "全拼").font(.caption)

    }.padding(.horizontal, 6).frame(height: Self.candidateStripHeight * stripScale)
      .background(color(skin.keyBackground).opacity(0.6), in: RoundedRectangle(cornerRadius: 8))
  }

  /// 用皮肤配色画的空闲工具栏：品牌圆片，各项目等宽排列，最后是收起箭头。
  private func toolbarStrip(_ items: [KeyboardPreviewToolbarItem]) -> some View {
    HStack(spacing: 0) {
      brandMark.frame(maxWidth: .infinity)
      ForEach(Array(items.enumerated()), id: \.offset) { _, item in
        Group {
          if let symbol = item.symbol {
            Image(systemName: symbol).font(.system(size: 17 * toolbarContentScale))
          } else {
            Text(item.character).font(.system(size: 16 * toolbarContentScale, weight: .medium))
          }
        }
        .frame(maxWidth: .infinity)
      }
      Image(systemName: "chevron.down").font(.system(size: 15 * toolbarContentScale, weight: .semibold))
        .frame(maxWidth: .infinity)
    }
    .foregroundStyle(color(skin.panelForeground))
    .lineLimit(1)
    .frame(height: Self.toolbarStripHeight * stripScale)
  }

  /// 键盘品牌键：固定配色的水杉标志本身就是外框，不再垫圆片；占位仍是原来 22 点的圆片，标志按原来的 13 点画。
  private var brandMark: some View {
    MSIMELogoMark()
      .frame(width: 13 * toolbarContentScale, height: 13 * toolbarContentScale)
      .frame(width: 22 * toolbarContentScale, height: 22 * toolbarContentScale)
  }

  /// 按键下方系统画主屏指示条的区域，指示条用按键色。
  private var homeIndicator: some View {
    Capsule().fill(color(skin.keyForeground).opacity(0.85))
      .frame(width: 134, height: 5)
      .frame(maxWidth: .infinity).frame(height: Self.homeIndicatorHeight)
  }

  /// 字母层的框架、顶部数字行和底行，按用户在「按键布局」里选的样式（`keyLayout`）和中/英键、逗号句号、符号键盘设置排，与键盘取自同一张表（`KeyboardPreviewLetterLayer`）。
  private var letterLayer: KeyboardPreviewLetterLayer {
    KeyboardPreviewLetterLayer(nineKey: nineKey, letterGrid: letterGrid != nil, style: keyLayout,
                               language: previewGeometry.showsBottomLanguage, nineKeyZero: nineKeyZero,
                               hidePunctuation: previewGeometry.hidesPunctuation, hideSymbol: previewGeometry.hidesSymbol)
  }

  /// 带工具栏或不带顶栏的 26 键与 14/18 键缩略图照设计稿画底行键面：空格上是麦克风和方案名，回车是图标；候选行变体和九键写「空格」「换行」。
  private var miniatureBottomRow: Bool { drawsHomeIndicator && !nineKey }

  @ViewBuilder
  private var keys: some View {
    let layer = letterLayer
    if layer.tallReturn {
      nineKeyTallReturn(layer)
    } else {
      letterBlock(layer)
      bottomRow(layer.bottomRow, width: keysWidth)
    }
  }

  /// 底行以上的按键：九键是符号栏、九宫格和右列，其余是（顶部数字行和）字母行。
  @ViewBuilder
  private func letterBlock(_ layer: KeyboardPreviewLetterLayer) -> some View {
    if nineKey {
      HStack(spacing: skinKeySpacing ?? 6) {
        nineKeySidebar(layer.nineKeySidebar)
        nineKeyGrid
        nineKeyControls(layer.nineKeyControls)
      }.frame(maxHeight: .infinity)
    } else if letterGrid == .eighteenKey {
      GeometryReader { proxy in
        VStack(spacing: previewGeometry.rowSpacing) {
          if layer.numberRow { numberRow }
          ForEach(Array(EighteenKeyLayout.rows.enumerated()), id: \.offset) { index, keys in
            letterGridPreviewRow(keys, index: index, width: proxy.size.width, eighteen: true)
          }
        }
      }.frame(maxHeight: .infinity)
    } else if letterGrid == .fourteenKey {
      VStack(spacing: previewGeometry.rowSpacing) {
        if layer.numberRow { numberRow }
        ForEach(Array(FourteenKeyLayout.rows.enumerated()), id: \.offset) { index, keys in
          letterGridPreviewRow(keys, index: index, width: nil, eighteen: false)
        }
      }.frame(maxHeight: .infinity)
    } else {
      VStack(spacing: previewGeometry.rowSpacing) {
        if layer.numberRow { numberRow }
        // 第一行在皮肤页（letterHints）画数字角标 1–0；按键布局页（onLetterTap）画真实角标符号。
        letterRow(Array("qwertyuiop").map(String.init),
                  hints: letterHints ? Array("1234567890").map(String.init) : nil)
        letterRow(Array("asdfghjkl").map(String.init)).padding(.horizontal, keysWidth * previewGeometry.letterInsetRatio)
        HStack(spacing: CGFloat(previewGeometry.keySpacing)) {
          key("⇧", function: true).frame(width: Self.letterGridEdgeWidth)
          Spacer(minLength: 0)
          letterRow(Array("zxcvbnm").map(String.init), keyWidth: letterKeyWidth)
          Spacer(minLength: 0)
          key("⌫", function: true).frame(width: Self.letterGridEdgeWidth)
        }.frame(maxWidth: .infinity)
      }.frame(maxHeight: .infinity)
    }
  }

  /// 14/18 键预览按共享的等宽/宽窄偏好分配三排字母键；空白格只用于展示，真实键盘由 `KeyGapRouting` 转发触摸。
  @ViewBuilder
  private func letterGridPreviewRow(_ keys: [FourteenKeyLayout.Key], index: Int, width: CGFloat?, eighteen: Bool) -> some View {
    let varied = keyLayout.letterWidths == .varied
    let first = (eighteen ? EighteenKeyLayout.rows : FourteenKeyLayout.rows)[0]
    let firstTotal = first.reduce(CGFloat.zero) { $0 + keyLayout.letterWidths.weight(for: $1.letters) }
    let currentTotal = keys.reduce(CGFloat.zero) { $0 + keyLayout.letterWidths.weight(for: $1.letters) }
    let rest = varied ? max(0, (firstTotal - currentTotal) / 2) : 0
    let totalWidth = width ?? keysWidth
    let spacing = skinKeySpacing ?? 5
    let unit = (totalWidth - spacing * CGFloat(first.count - 1)) / firstTotal
    let gapCorrection = varied ? -CGFloat(max(0, first.count - keys.count)) * spacing / 2 : 0
    let spacerWidth = max(0, rest * unit + gapCorrection)
    let equalEdgeWidth = Self.letterGridEdgeWidth
    let edgeWidth = varied ? spacerWidth : equalEdgeWidth
    let cells = (index == 2 ? ["符"] : []) + keys.map(\.face) + (index == 2 ? ["⌫"] : [])
    let fixedEdges = index == 2 && !eighteen ? 2 * equalEdgeWidth : 0
    let equalUnit = (totalWidth - spacing * CGFloat(cells.count - 1) - fixedEdges)
      / CGFloat(eighteen && index == 2 ? cells.count : keys.count)
    HStack(spacing: spacing) {
      if index < 2 && varied && rest > 0 { Color.clear.frame(width: spacerWidth) }
      ForEach(Array(cells.enumerated()), id: \.offset) { cellIndex, face in
        let isEdge = index == 2 && (cellIndex == 0 || cellIndex == cells.count - 1)
        let letterIndex = min(max(cellIndex - (index == 2 ? 1 : 0), 0), keys.count - 1)
        let letterWidth = varied ? unit * keyLayout.letterWidths.weight(for: keys[letterIndex].letters) : equalUnit
        let fixedWidth: CGFloat? = isEdge ? (varied ? edgeWidth : (eighteen ? equalUnit : equalEdgeWidth)) : letterWidth
        key(face, function: isEdge, letterSpacing: !isEdge && face.count > 1 ? 2.4 : 0)
          .frame(width: fixedWidth)
          .frame(maxHeight: .infinity)
      }
      if index < 2 && varied && rest > 0 { Color.clear.frame(width: spacerWidth) }
    }
    .frame(width: totalWidth)
  }

  /// 「按键布局」的顶部数字行：一排等宽的 1 到 0，与热力图同一张表。
  private var numberRow: some View {
    row(TypingKeyHeatmap.numberRow.map(\.face))
  }

  /// 九键左侧的标点栏，标点自上而下各占一格。
  private func nineKeySidebar(_ marks: [String]) -> some View {
    VStack(spacing: skin.design?.iosLayout?.rowSpacing ?? 5) {
      ForEach(Array(marks.enumerated()), id: \.offset) { _, mark in key(mark) }
    }.frame(width: nineKeySidebarWidth)
  }

  // Same frame as the keyboard's pinyin grid: key 1 opens symbols, the right column holds ⌫, the syllable separator and the closing mark.
  private var nineKeyGrid: some View {
    VStack(spacing: previewGeometry.rowSpacing) {
      row(["@#", "ABC", "DEF"])
      row(["GHI", "JKL", "MNO"])
      row(["PQRS", "TUV", "WXYZ"])
    }
  }

  /// 九键右列在九宫格旁的几格，都画成功能键。
  private func nineKeyControls(_ titles: [String]) -> some View {
    VStack(spacing: previewGeometry.rowSpacing) {
      ForEach(Array(titles.enumerated()), id: \.offset) { _, title in key(title, function: true) }
    }.frame(width: nineKeySidebarWidth)
  }

  /// 九键「右侧大回车」：符号栏下方是 符，九宫格下方是底行中间几格，右列 ⌫ 和分词下面的回车从第三行一直伸到底行，与键盘和「按键布局」页的画法相同。整块占九宫格加底行的高度，回车的高度是一排九宫格、一道行距和底行之和。
  private func nineKeyTallReturn(_ layer: KeyboardPreviewLetterLayer) -> some View {
    let side = nineKeySidebarWidth
    let keySpacing = skinKeySpacing ?? 6
    let gridWidth = keysWidth - side * 2 - keySpacing * 2
    let spacing = CGFloat(previewGeometry.rowSpacing)
    return GeometryReader { proxy in
      let rowHeight = max((proxy.size.height - Self.bottomRowHeight - spacing * 3) / 3, 0)
      HStack(alignment: .top, spacing: keySpacing) {
        VStack(spacing: spacing) {
          nineKeySidebar(layer.nineKeySidebar)
          if let symbols = layer.bottomRow.first { bottomKey(symbols.slot).frame(height: Self.bottomRowHeight) }
        }.frame(width: side)
        VStack(spacing: spacing) {
          nineKeyGrid
          bottomRow(Array(layer.bottomRow.dropFirst().dropLast()), width: gridWidth)
        }.frame(width: gridWidth)
        VStack(spacing: spacing) {
          ForEach(Array(layer.nineKeyControls.enumerated()), id: \.offset) { _, title in
            key(title, function: true).frame(height: rowHeight)
          }
          if let enter = layer.bottomRow.last {
            bottomKey(enter.slot).frame(height: rowHeight + spacing + Self.bottomRowHeight)
          }
        }.frame(width: side)
      }
    }.frame(maxHeight: .infinity)
  }

  /// 一排按份额分宽的底行键：`width` 扣掉键距后按 `TouchBottomRowLayout` 的份额分给各键。
  private func bottomRow(_ keys: [TouchBottomRowLayout.Key], width: CGFloat) -> some View {
    let spacing: CGFloat = skinKeySpacing ?? (miniatureBottomRow ? 5 : 6)
    let total = keys.reduce(0) { $0 + $1.weight }
    let unit = total > 0 ? max(width - spacing * CGFloat(max(keys.count - 1, 0)), 0) / total : 0
    return HStack(spacing: spacing) {
      ForEach(Array(keys.enumerated()), id: \.offset) { _, key in
        // 键盘页让底行也可点（`onBottomKeyTap`）：点空格就打开空格的上滑/下滑设置。其余页面不装手势，保持纯展示。
        Group {
          if let onBottomKeyTap {
            bottomKey(key.slot)
              .contentShape(Rectangle())
              .onTapGesture { onBottomKeyTap(key.slot) }
          } else {
            bottomKey(key.slot)
          }
        }
        .frame(width: unit * key.weight)
      }
    }
    .frame(height: Self.bottomRowHeight)
  }

  /// 底行一格的键面，与键盘一致：符、123、表情键和 中 是功能键，回车用操作色。
  @ViewBuilder
  private func bottomKey(_ slot: TouchBottomRowLayout.Slot) -> some View {
    switch slot {
    case .symbols: key("符", function: true)
    case .layer: key("123", function: true)
    case .globe: symbolKey("globe", function: true)
    case .emoji: symbolKey("face.smiling", function: true)
    case .comma: key("，")
    case .period: key("。")
    case .zero: key("0")
    case .language: key("中", function: true)
    case .space:
      if miniatureBottomRow {
        ZStack {
          keySurface()
          HStack(spacing: 3) {
            Image(systemName: "mic.fill").font(.system(size: 11))
            Text(letterGrid?.title ?? "全拼").font(.system(size: 11))
          }
          .foregroundStyle(color(skin.secondary))
        }
      } else {
        key("空格")
      }
    case .returnKey:
      if miniatureBottomRow { symbolKey("return", emphasized: true) } else { key("换行", emphasized: true) }
    }
  }

  /// 画图标的按键，底色规则同 `key`。
  private func symbolKey(_ name: String, emphasized: Bool = false, function: Bool = false) -> some View {
    ZStack {
      keySurface(emphasized: emphasized, function: function)
      Image(systemName: name).font(.system(size: 15, weight: .medium))
        .foregroundStyle(color(emphasized ? skin.actionForeground : skin.keyForeground))
    }
  }

  /// 一行等宽按键；`hints` 每个键各有一个时，把角标提示和对应标题配对。
  private func row(_ titles: [String], hints: [String] = []) -> some View {
    HStack(spacing: CGFloat(previewGeometry.keySpacing)) {
      ForEach(Array(titles.enumerated()), id: \.offset) { index, title in
        key(title, hint: index < hints.count ? hints[index] : nil)
      }
    }
  }

  /// 26 键字母行：按键布局页（`onLetterTap` 非 nil）时每个键右上角画真实角标符号（`LetterHintSymbols`）并标动作徽标、
  /// 可点；否则保持纯展示——皮肤页只给第一行画 `hints` 里的数字角标，其余行不画。键面字母显示大写，与真实键盘一致。
  /// `keyWidth` 给定时每个字母键固定成这个宽度（第 3 排 7 键与第 1 排 10 键等宽），不给定时整行均分。
  private func letterRow(_ titles: [String], hints: [String]? = nil, keyWidth: CGFloat? = nil) -> some View {
    HStack(spacing: CGFloat(previewGeometry.keySpacing)) {
      ForEach(Array(titles.enumerated()), id: \.offset) { index, title in
        let lower = title.lowercased()
        // 可点（按键布局页）时画真实符号；否则只画显式传入的数字角标，与原来的展示行为一致。
        let hint = onLetterTap != nil
          ? LetterHintSymbols.hint(for: lower)
          : (hints.flatMap { index < $0.count ? $0[index] : nil })
        let badge = letterBadges?[lower]
        letterKey(title.uppercased(), hint: hint, badge: badge, letter: lower)
          .frame(width: keyWidth)
      }
    }
  }

  /// 一个可选的字母键：角标画在右上角，动作徽标叠在键下方，点按回调。徽标和点击都只在提供时才生效。
  @ViewBuilder
  private func letterKey(_ title: String, hint: String?, badge: String?, letter: String) -> some View {
    if let badge, onLetterTap != nil {
      key(title, hint: hint)
        .overlay(alignment: .bottom) {
          Text(badge).font(.system(size: 8)).foregroundStyle(color(skin.secondary))
            .lineLimit(1).minimumScaleFactor(0.6).padding(.bottom, 1)
        }
        .contentShape(Rectangle())
        .onTapGesture { onLetterTap?(letter) }
    } else if onLetterTap != nil {
      key(title, hint: hint)
        .contentShape(Rectangle())
        .onTapGesture { onLetterTap?(letter) }
    } else {
      key(title, hint: hint)
    }
  }

  /// 一个按键。`function` 标记 shift、删除、123、中等功能键，键盘用 `functionKeyBackground`（设计稿的 `kb.spec`）填充它们，而不是字母键颜色；`emphasized` 是用操作色的回车键。
  private func key(_ title: String, emphasized: Bool = false, function: Bool = false, hint: String? = nil,
                   letterSpacing: CGFloat = 0) -> some View {
    Text(title).font(.system(size: nineKey ? 13 : 15, weight: .medium, design: skin.usesMonospacedFont ? .monospaced : .default))
      .kerning(letterSpacing)
      .lineLimit(1).minimumScaleFactor(0.7)
      .frame(maxWidth: .infinity, maxHeight: .infinity)
      .foregroundStyle(color(emphasized ? skin.actionForeground : skin.keyForeground))
      .background(keySurface(emphasized: emphasized, function: function))
      .overlay(alignment: .topTrailing) {
        if let hint {
          Text(hint).font(.system(size: 9)).foregroundStyle(color(skin.secondary))
            .padding(.top, 2).padding(.trailing, 3)
        }
      }
  }
  @ViewBuilder
  private func keySurface(emphasized: Bool = false, function: Bool = false) -> some View {
    if let design = skin.design {
      // 键盘设计里的功能键和字母键画法相同，正如 `functionKeyBackground` 所规定。
      SkinKeySurface(design: design, action: emphasized)
    } else {
    RoundedRectangle(cornerRadius: skin.cornerRadius)
      .fill(color(emphasized ? skin.actionBackground : function ? skin.functionKeyBackground : skin.keyBackground))
      .overlay(RoundedRectangle(cornerRadius: skin.cornerRadius).stroke(color(skin.borderColor), lineWidth: skin.borderWidth))
      .shadow(color: skin.hasShadow ? color(skin.shadowColor) : .clear, radius: skin.shadowRadius, y: skin.shadowOffset)
    }
  }
}

struct SkinDesignThumbnail: View {
  let skin: KeyboardTheme
  var body: some View {
    HStack(spacing: 4) {
      ForEach(["A", "S", "↵"], id: \.self) { title in
        Text(title).font(.system(size: 15, weight: .medium, design: skin.usesMonospacedFont ? .monospaced : .default))
          .foregroundStyle(Color(uiColor: title == "↵" ? skin.actionForeground : skin.keyForeground))
          .frame(width: 23, height: 32)
          .background {
            if let design = skin.design {
              SkinKeySurface(design: design, action: title == "↵", scale: 0.6)
            } else {
            RoundedRectangle(cornerRadius: skin.cornerRadius * 0.6)
              .fill(Color(uiColor: title == "↵" ? skin.actionBackground : skin.keyBackground))
              .overlay(RoundedRectangle(cornerRadius: skin.cornerRadius * 0.6)
                .stroke(Color(uiColor: skin.borderColor), lineWidth: skin.borderWidth))
              .shadow(color: skin.hasShadow ? Color(uiColor: skin.shadowColor) : .clear, radius: skin.shadowRadius, y: skin.shadowOffset)
            }
          }
      }
    }
    .padding(7).frame(width: 94, height: 56)
    .background(KeyboardSkinBackdrop(skin: skin))
    .clipShape(RoundedRectangle(cornerRadius: 9))
    .accessibilityHidden(true)
  }
}
