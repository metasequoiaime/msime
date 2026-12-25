import UIKit

struct KeyboardCandidateAnnotation: Equatable {
  let text: String
  let accessibilityDescription: String

  static let none = KeyboardCandidateAnnotation(text: "", accessibilityDescription: "")

  /// 坐了首选的双拼纠错（`confident_correction`）在候选条和展开网格里的读屏标签都以它结尾，Android 与鸿蒙念同一句。
  static let confidentCorrectionSpoken = "，已纠正"
}

extension UIColor {
  /// 按下态表面的 CSS `filter: brightness(factor)`：每个颜色通道乘以 `factor`，alpha 不变，并针对每种 trait 重新解析，动态主题色因此仍是动态的。
  func keyboardPressedBrightness(_ factor: CGFloat) -> UIColor {
    UIColor { traits in
      var red: CGFloat = 0, green: CGFloat = 0, blue: CGFloat = 0, alpha: CGFloat = 0
      self.resolvedColor(with: traits).getRed(&red, green: &green, blue: &blue, alpha: &alpha)
      return UIColor(red: red * factor, green: green * factor, blue: blue * factor, alpha: alpha)
    }
  }
}

// 引擎返回的全部候选，排成网格。
//
// 候选条一次显示九个，箭头一次翻九个，所以像 `yi` 这样返回 351 个候选的查询，末尾要点三十九下才能到。没人会翻到那里，看起来就像词库里没有这个词。这里改为一次显示整个列表。
//
// 网格就是设计稿的 `repeat(auto-fill, minmax(64px, 1fr))`，间隔 6pt、内边距 2pt：在不窄于 64pt 的前提下放尽可能多的等宽列，44pt 的格子画得像按键。比一列宽的候选按自身文字所需占多列，带注释的候选至少占两列，让翻译或标记行保持可读（Android 出于同样原因把这个列表排成换行布局）。系统样式例外：短释义仍只占一列以保住一页六格，只有释义单行放不进一列时才补到两列——一行的高度取该行最高的格子，让长释义挤在一列里换行会把整行抬高。占几列只取决于候选文字和释义的单行宽度，与注释到没到无关，所以晚到的注释不会改变页面尺寸。
//
// 带标题栏时（默认）面板独自盖住整个键盘：顶部是品牌标志、拼写、候选数和收起箭头。不带标题栏时（`showsHeader: false`）面板用满候选条下方的按键区，拼写和收起箭头由候选条保留，不另放底部按钮。
//
// 传 `expandsInPlace: true` 时面板改为铺在候选条那一行上，看起来是候选栏原地向下展开：右侧多一条窄列放收起、手写、删除，网格止于那一列，候选条那一行的内容由键盘控制器清空。卡片与系统样式共用这条布局，区别只在格子怎么画（卡片是按键式的面与边框，系统样式是纯文字、选中格照候选条首选块画）。
//
// 传入 `columns` 时是全拼九键的三栏面板：左边拼音栏、中间候选网格、右边功能键，同样位于按键区；读音留在上面的候选栏里，所以不画标题栏，返回和退格在右栏里，也不画底栏。
final class KeyboardCandidatePanelView: CandidateCanvasHostView, UICollectionViewDataSource {
  static let minimumCellWidth: CGFloat = 64
  static let cellSpacing: CGFloat = 6
  static let cellHeight: CGFloat = 44
  static let gridPadding: CGFloat = 2
  /// 带注释的候选至少占的列数。
  private static let annotatedSpan = 2
  private static let cellInsets = NSDirectionalEdgeInsets(top: 6, leading: 8, bottom: 6, trailing: 8)

  /// 系统样式的固定列数：系统的拼音面板在 375pt 宽的机器上就是六列。
  static let systemColumns = 6
  /// 系统样式的格子高度与间隔。格子只有字，所以比按键式的 44pt 高一点、间隔小一点，一屏正好六行。
  /// 上下各 4pt：候选一行加释义一行正好放进 46pt，长释义在格子里截断而不换行，首块边框高度才不会因释义长短而变。
  static let systemCellHeight: CGFloat = 46
  static let systemCellSpacing: CGFloat = 2
  static let systemCellInsets = NSDirectionalEdgeInsets(top: 4, leading: 10, bottom: 4, trailing: 4)
  /// 原地展开时右侧那一窄列：收起、手写、删除三个按钮竖着排。卡片与系统样式共用。
  static let inlineTrailingColumnWidth: CGFloat = 44

  private var style: CandidatePanelStylePreference.Style
  /// 展开后的面板就铺在候选条那一行上，看起来是候选栏原地向下展开。卡片与系统样式共用这条布局，只有格子的画法不同。
  private let inlineLayout: Bool

  private var candidates: [String]
  private let candidateScale: CGFloat
  private let candidateFamilies: [String]
  private var annotations: [KeyboardCandidateAnnotation]
  private var markers: [[CandidateMarker]]
  /// 在线占位行（AI 的「…」或云的「☁」）的下标：画成次要色，读屏念状态，不当成真候选（#6888）。
  private var aiPlaceholders: Set<Int>
  /// 坐了首选的双拼纠错（`confident_correction`）的下标：字和纠错注释用强调色，读屏在末尾念「已纠正」。
  private var confidentCorrections: Set<Int>
  /// 引擎改过拼写的候选（`corrected`）的下标：候选字后面画 `*`，注释里的原串已经由键盘控制器去掉（#11844）。
  private var corrections: Set<Int>
  private let display: (String) -> String
  private var onSelect: (Int) -> Void
  /// 长按候选块：打开释义卡片（#10915），参数是候选在列表里的位置。与候选条共用：在候选条里能看释义、管理词条的长按，展开列表后不应失效。
  private let onLongPress: (Int) -> Void
  /// 以选中样式绘制的候选（`accentSoft` 底、强调色半粗体文字），即候选条中高亮的那个，默认是第一个。
  private let selectedIndex: Int
  private let showsHeader: Bool
  private var skin: KeyboardTheme { KeyboardTheme.current }
  private var palette: CandidatePalette?
  private let gridLayout = CandidateGridLayout()
  private lazy var scrollView = UICollectionView(frame: .zero, collectionViewLayout: gridLayout)
  private let measurementChip = CandidateGridButton(frame: .zero)
  private let count = UILabel()
  private var laidOutWidth: CGFloat = 0
  private var pendingScrollOffset: CGPoint?
  private var headerGap: NSLayoutConstraint?
  private let onHandwriting: (() -> Void)?
  private let onDelete: (() -> Void)?
  /// 删除键上那个滑动手势：键盘控制器把自己的 `backspaceSwipe` 交进来，于是面板里的删除与底部 ⌫ 是同一套——按住往左滑逐格删、往上滑越过待命线松手清空。手势的决定权（起手方向、能不能滑）留在家控制器里，视图只负责挂上去。
  private let deleteSwipeGesture: UIPanGestureRecognizer?

  /// 原地展开的卡片网格右边让出了 44pt 的窄列，可用宽度少一条：仍按 64pt 排就只有四列，一屏空得厉害。这里放宽到 58pt——375/390pt 的机器恢复五列，430pt 六列，SE 的 320pt 仍是四列（五列每格才五十来点，放不下两个字）。
  static let inlineMinimumCellWidth: CGFloat = 58

  /// 宽 `width` 的网格有几列：CSS auto-fill 的列数，即按 `minimumCellWidth` 列宽、6pt 间隔能放下几列，至少一列。系统样式固定六列。
  static func columns(width: CGFloat, style: CandidatePanelStylePreference.Style = .card,
                      minimumCellWidth: CGFloat = KeyboardCandidatePanelView.minimumCellWidth) -> Int {
    if style == .system { return systemColumns }
    return max(1, Int((width + cellSpacing) / (minimumCellWidth + cellSpacing)))
  }

  /// 一个候选占几列：足够容纳 `titleWidth`（第一行宽度加上格子内边距），带注释时至少两列，且不超过一行的总列数。
  ///
  /// 系统样式下短释义仍只占一列（六列一页才放得下六个词）；只有释义单行放不进一列时才补到两列：
  /// 一行的高度取该行最高的格子，硬把长释义挤在一列里换行会把整行抬高，还会把释义截成多行。
  /// `glossWidth` 是释义最长一行的宽度，`horizontalInsets` 是格子左右内边距之和。
  static func span(titleWidth: CGFloat, annotated: Bool, columns: Int, columnWidth: CGFloat,
                   style: CandidatePanelStylePreference.Style = .card,
                   glossWidth: CGFloat = 0, horizontalInsets: CGFloat = 0) -> Int {
    let needed = columnWidth > 0 ? Int(((titleWidth + cellSpacing) / (columnWidth + cellSpacing)).rounded(.up)) : 1
    let annotatedMinimum: Int
    if style == .system {
      let available = max(0, columnWidth - horizontalInsets)
      annotatedMinimum = annotated && glossWidth > available ? annotatedSpan : 1
    } else {
      annotatedMinimum = annotatedSpan
    }
    return min(columns, max(needed, annotated ? annotatedMinimum : 1, 1))
  }

  /// 按顺序把占 `spans` 列的格子装进 `columns` 列的各行，返回每格的行、起始列和实际占的列数。一行剩下的列放不下下一格时换行，与不开启 dense 填充的 CSS 网格一样；换行前那一格拉宽到行尾，网格右边不留空。最后一行不拉宽，一两个候选不会被撑成一整条。Android（`CandidateGridPolicy.place`）与鸿蒙（`ExpandedCandidateLayout.rows`）是同一条规则。
  static func place(spans: [Int], columns: Int) -> [(row: Int, column: Int, span: Int)] {
    var cells: [(row: Int, column: Int, span: Int)] = []
    var row = 0, column = 0
    for span in spans {
      if column > 0, column + span > columns {
        if let last = cells.indices.last { cells[last].span = columns - cells[last].column }
        row += 1
        column = 0
      }
      cells.append((row, column, span))
      column += span
    }
    return cells
  }

  init(candidates: [String], preedit: String, annotations: [KeyboardCandidateAnnotation] = [],
       markers: [[CandidateMarker]] = [], aiPlaceholders: Set<Int> = [], confidentCorrections: Set<Int> = [],
       corrections: Set<Int> = [],
       candidateScale: CGFloat = 1, preeditScale: CGFloat = 1, candidateFamilies: [String] = [],
       selectedIndex: Int = 0, showsHeader: Bool = true, palette: CandidatePalette? = nil,
       canvas: ExternalCandidateSkin.Canvas? = nil,
       display: @escaping (String) -> String,
       onLongPress: @escaping (Int) -> Void = { _ in },
       onSelect: @escaping (Int) -> Void, onClose: @escaping () -> Void,
       style: CandidatePanelStylePreference.Style = .card,
       onHandwriting: (() -> Void)? = nil, onDelete: (() -> Void)? = nil,
       deleteSwipeGesture: UIPanGestureRecognizer? = nil,
       expandsInPlace: Bool = false,
       columns: (leading: UIView, trailing: UIView)? = nil) {
    self.candidates = candidates
    self.candidateScale = candidateScale
    self.candidateFamilies = candidateFamilies
    self.annotations = annotations
    self.markers = markers
    self.aiPlaceholders = aiPlaceholders
    self.confidentCorrections = confidentCorrections
    self.corrections = corrections
    self.display = display
    self.onLongPress = onLongPress
    self.onSelect = onSelect
    self.selectedIndex = selectedIndex
    self.showsHeader = showsHeader
    self.style = style
    self.onHandwriting = onHandwriting
    self.onDelete = onDelete
    self.deleteSwipeGesture = deleteSwipeGesture
    self.palette = palette
    self.inlineLayout = expandsInPlace && columns == nil
    super.init(frame: .zero)
    self.canvas = canvas
    // 原地展开的面板铺在候选条那一行上，候选条里的内容在它打开期间清空（键盘控制器 `panelCoversCompositionRow`），所以面板自己不铺底色：透出的就是候选条那一行原来的底色，展开前后背景不会变。
    minimumContentHeight = style == .system && columns == nil ? Self.systemCellHeight : Self.cellHeight
    accessibilityIdentifier = "candidatePanel"
    // 在按键区里透出键盘自己的背景，与它所替代的按键下方一样。原地展开时盖住的那一行内容已经清空，同样什么都不铺。
    backgroundColor = canvas?.panelLoaded == true ? .clear : palette?.surface
      ?? (inlineLayout ? .clear
          : (showsHeader && columns == nil ? skin.keyBackground.withAlphaComponent(0.98) : .clear))

    scrollView.translatesAutoresizingMaskIntoConstraints = false
    scrollView.alwaysBounceVertical = false
    scrollView.backgroundColor = .clear
    scrollView.dataSource = self
    scrollView.register(CandidateGridCell.self, forCellWithReuseIdentifier: "candidate")
    scrollView.disableEdgeEffects()
    scrollView.contentInsetAdjustmentBehavior = .never
    addSubview(scrollView)
    if let columns {
      // 两栏各占面板宽度的 15%，贴着按键区的左右边；面板底色透明，留给后面的键盘皮肤，被盖住的按键由键盘控制器藏起来（`installPanel`）。
      for column in [columns.leading, columns.trailing] {
        column.translatesAutoresizingMaskIntoConstraints = false
        addSubview(column)
        NSLayoutConstraint.activate([
          column.topAnchor.constraint(equalTo: candidateContentGuide.topAnchor),
          column.bottomAnchor.constraint(equalTo: candidateContentGuide.bottomAnchor),
          column.widthAnchor.constraint(equalTo: widthAnchor, multiplier: 0.15),
        ])
      }
      NSLayoutConstraint.activate([
        columns.leading.leadingAnchor.constraint(equalTo: candidateContentGuide.leadingAnchor),
        columns.trailing.trailingAnchor.constraint(equalTo: candidateContentGuide.trailingAnchor),
        scrollView.leadingAnchor.constraint(equalTo: columns.leading.trailingAnchor, constant: Self.cellSpacing),
        scrollView.trailingAnchor.constraint(equalTo: columns.trailing.leadingAnchor, constant: -Self.cellSpacing),
        scrollView.topAnchor.constraint(equalTo: candidateContentGuide.topAnchor),
        scrollView.bottomAnchor.constraint(equalTo: candidateContentGuide.bottomAnchor),
      ])
      rebuildChips()
      return
    }
    if inlineLayout {
      let column = makeTrailingColumn(onClose: onClose)
      NSLayoutConstraint.activate([
        column.topAnchor.constraint(equalTo: candidateContentGuide.topAnchor),
        column.bottomAnchor.constraint(equalTo: candidateContentGuide.bottomAnchor),
        column.trailingAnchor.constraint(equalTo: candidateContentGuide.trailingAnchor),
        column.widthAnchor.constraint(equalToConstant: Self.inlineTrailingColumnWidth),
        scrollView.leadingAnchor.constraint(equalTo: candidateContentGuide.leadingAnchor),
        scrollView.trailingAnchor.constraint(equalTo: column.leadingAnchor),
        scrollView.topAnchor.constraint(equalTo: candidateContentGuide.topAnchor),
        scrollView.bottomAnchor.constraint(equalTo: candidateContentGuide.bottomAnchor),
      ])
      rebuildChips()
      return
    }
    NSLayoutConstraint.activate([
      scrollView.leadingAnchor.constraint(equalTo: candidateContentGuide.leadingAnchor, constant: showsHeader ? 12 : 0),
      scrollView.trailingAnchor.constraint(equalTo: candidateContentGuide.trailingAnchor, constant: showsHeader ? -12 : 0),
    ])
    if showsHeader {
      let header = makeHeader(preedit: preedit, preeditScale: preeditScale, onClose: onClose)
      let gap = scrollView.topAnchor.constraint(equalTo: header.bottomAnchor, constant: canvas?.lineGap ?? 4)
      headerGap = gap
      NSLayoutConstraint.activate([
        gap,
        scrollView.bottomAnchor.constraint(equalTo: candidateContentGuide.bottomAnchor, constant: -8),
      ])
    } else {
      NSLayoutConstraint.activate([
        scrollView.topAnchor.constraint(equalTo: candidateContentGuide.topAnchor, constant: 0),
        scrollView.bottomAnchor.constraint(equalTo: candidateContentGuide.bottomAnchor, constant: 0),
      ])
    }
    rebuildChips()
  }

  @available(*, unavailable)
  required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

  // 品牌标志位于标题栏开头，与 macOS 候选窗顶行的做法一样：16pt，与拼写之间隔 6pt。它只是装饰（图片视图不接收触摸，也不是无障碍元素），和快捷栏的品牌按钮一样是固定配色的完整标志，不随皮肤着色。
  private func makeHeader(preedit: String, preeditScale: CGFloat, onClose: @escaping () -> Void) -> UIView {
    let brandMark = UIImageView(image: KeyboardViewController.brandMark(side: 16))
    brandMark.contentMode = .scaleAspectFit
    brandMark.isUserInteractionEnabled = false
    brandMark.isAccessibilityElement = false
    brandMark.accessibilityIdentifier = "candidatePanelBrandIcon"
    brandMark.translatesAutoresizingMaskIntoConstraints = false
    brandMark.setContentHuggingPriority(.required, for: .horizontal)
    brandMark.setContentCompressionResistancePriority(.required, for: .horizontal)

    let spelling = UILabel()
    spelling.text = preedit
    spelling.font = CandidateFontPreference.font(.subheadline, scale: preeditScale)
    spelling.adjustsFontForContentSizeCategory = true
    spelling.textColor = skin.panelAccent
    spelling.accessibilityIdentifier = "candidatePanelSpelling"

    count.text = "\(candidates.count) 个候选"
    count.font = .preferredFont(forTextStyle: .footnote)
    count.adjustsFontForContentSizeCategory = true
    count.textColor = skin.panelForeground.withAlphaComponent(0.6)

    var closeConfiguration = UIButton.Configuration.plain()
    closeConfiguration.image = UIImage(systemName: "chevron.up")
    closeConfiguration.baseForegroundColor = skin.panelForeground
    let close = UIButton(
      configuration: closeConfiguration,
      primaryAction: UIAction { _ in onClose() })
    close.accessibilityIdentifier = "closeCandidatePanel"
    close.accessibilityLabel = "收起候选"
    close.setContentHuggingPriority(.required, for: .horizontal)

    let header = UIStackView(arrangedSubviews: [brandMark, spelling, count, UIView(), close])
    header.axis = .horizontal
    header.alignment = .center
    header.spacing = 8
    header.setCustomSpacing(6, after: brandMark)
    header.translatesAutoresizingMaskIntoConstraints = false
    addSubview(header)
    NSLayoutConstraint.activate([
      header.leadingAnchor.constraint(equalTo: candidateContentGuide.leadingAnchor, constant: 12),
      header.trailingAnchor.constraint(equalTo: candidateContentGuide.trailingAnchor, constant: -12),
      header.topAnchor.constraint(equalTo: candidateContentGuide.topAnchor, constant: 6),
      header.heightAnchor.constraint(equalToConstant: 32),
      brandMark.widthAnchor.constraint(equalToConstant: 16),
      brandMark.heightAnchor.constraint(equalToConstant: 16),
    ])
    return header
  }

  /// 原地展开时右侧那一窄列：顶部收起、中部手写、底部删除。手写和删除用键盘自己的图标（与工具栏、回车键同一套），不换成系统符号。两种样式共用。
  private func makeTrailingColumn(onClose: @escaping () -> Void) -> UIView {
    let column = UIView()
    column.translatesAutoresizingMaskIntoConstraints = false
    column.accessibilityIdentifier = "candidatePanelSideColumn"
    addSubview(column)
    let close = systemColumnButton(UIImage(systemName: "chevron.up") ?? UIImage(), label: "收起候选",
                                   identifier: "closeCandidatePanel", action: onClose)
    column.addSubview(close)
    NSLayoutConstraint.activate([
      close.topAnchor.constraint(equalTo: column.topAnchor, constant: 4),
      close.centerXAnchor.constraint(equalTo: column.centerXAnchor),
    ])
    if let onHandwriting {
      let handwriting = systemColumnButton(KeyboardIcon.handwriting.image(pointSize: 22), label: "手写输入",
                                           identifier: "candidatePanelHandwriting", action: onHandwriting)
      column.addSubview(handwriting)
      NSLayoutConstraint.activate([
        handwriting.centerXAnchor.constraint(equalTo: column.centerXAnchor),
        handwriting.centerYAnchor.constraint(equalTo: column.centerYAnchor, constant: -24),
      ])
    }
    if let onDelete {
      let delete = systemColumnButton(KeyboardIcon.backspace.image(pointSize: 22), label: "删除",
                                      identifier: "candidatePanelDelete", action: onDelete)
      // 与底部 ⌫ 同一个手势：按住横滑逐格删、上滑清空。挂在这里的手势由键盘控制器创建并当代理，面板只出按键。
      if let deleteSwipeGesture {
        delete.addGestureRecognizer(deleteSwipeGesture)
        delete.accessibilityHint = "向左滑动连续删除，向上滑动清空输入"
      }
      column.addSubview(delete)
      NSLayoutConstraint.activate([
        delete.centerXAnchor.constraint(equalTo: column.centerXAnchor),
        delete.bottomAnchor.constraint(equalTo: column.bottomAnchor, constant: -20),
      ])
    }
    return column
  }

  private func systemColumnButton(_ image: UIImage, label: String, identifier: String,
                                  action: @escaping () -> Void) -> UIButton {
    var configuration = UIButton.Configuration.plain()
    configuration.image = image
    configuration.baseForegroundColor = skin.keyForeground
    configuration.contentInsets = NSDirectionalEdgeInsets(top: 8, leading: 8, bottom: 8, trailing: 8)
    let button = UIButton(configuration: configuration, primaryAction: UIAction { _ in action() })
    button.translatesAutoresizingMaskIntoConstraints = false
    button.accessibilityLabel = label
    button.accessibilityIdentifier = identifier
    return button
  }

  func applyAppearance(palette: CandidatePalette?, canvas: ExternalCandidateSkin.Canvas?) {
    self.palette = palette
    self.canvas = canvas
    headerGap?.constant = canvas?.lineGap ?? 4
    // 原地展开时盖住的候选条那一行内容已经清空，面板自己什么都不铺，展开前后的背景就是同一块。
    backgroundColor = canvas?.panelLoaded == true ? .clear : palette?.surface
      ?? (inlineLayout ? .clear : showsHeader ? skin.keyBackground : .clear)
    rebuildChips()
    setNeedsLayout()
  }

  func updateAnnotations(_ annotations: [KeyboardCandidateAnnotation]) {
    self.annotations = annotations
    rebuildChips()
    // 候选块刚被替换，重新出现的那些还没有 frame。主动请求一次布局，而不是等下一次碰巧让面板变脏的操作。
    setNeedsLayout()
  }

  /// 换成另一代候选，面板不关。九键面板里选拼音、退格或筛选之后回到列表开头；只是 AI 行变了（回答插进第一页最后一格、多出来的接在末尾）时 `keepingScrollPosition` 留在原处，不跳回开头（#6888）。
  func reload(candidates: [String], annotations: [KeyboardCandidateAnnotation], markers: [[CandidateMarker]],
              aiPlaceholders: Set<Int> = [], confidentCorrections: Set<Int> = [], corrections: Set<Int> = [],
              keepingScrollPosition: Bool = false, onSelect: ((Int) -> Void)? = nil) {
    self.candidates = candidates
    self.annotations = annotations
    self.markers = markers
    self.aiPlaceholders = aiPlaceholders
    self.confidentCorrections = confidentCorrections
    self.corrections = corrections
    if let onSelect { self.onSelect = onSelect }
    count.text = "\(candidates.count) 个候选"
    if !keepingScrollPosition { scrollView.setContentOffset(.zero, animated: false) }
    rebuildChips()
    setNeedsLayout()
  }

  // 布局只保存几何；UICollectionView 负责可见按钮、滚动、菜单和无障碍的生命周期。
  override func layoutSubviews() {
    super.layoutSubviews()
    let available = scrollView.bounds.width
    if available > 0, available != laidOutWidth {
      laidOutWidth = available
      layoutGrid(width: available)
    }
    scrollView.layoutIfNeeded()
  }

  private func rebuildChips() {
    pendingScrollOffset = scrollView.contentOffset
    laidOutWidth = 0
    gridLayout.replace(frames: [], size: .zero)
    scrollView.reloadData()
    setNeedsLayout()
  }

  func collectionView(_ collectionView: UICollectionView, numberOfItemsInSection section: Int) -> Int {
    candidates.count
  }

  func collectionView(_ collectionView: UICollectionView, cellForItemAt indexPath: IndexPath) -> UICollectionViewCell {
    let cell = collectionView.dequeueReusableCell(withReuseIdentifier: "candidate", for: indexPath) as! CandidateGridCell
    _ = makeChip(candidate: candidates[indexPath.item], index: indexPath.item, reusing: cell.chip)
    return cell
  }

  /// 手指是不是正按着某一格。
  var isCandidateHeld: Bool {
    scrollView.visibleCells.contains { ($0 as? CandidateGridCell)?.chip.isTracking == true }
  }

  private func layoutGrid(width: CGFloat) {
    let tight = style == .system
    let padding = tight ? 0 : Self.gridPadding
    let spacing = palette?.layout?.itemGap?.dip(fontSize: CandidateFontPreference.font(.body, scale: candidateScale).pointSize)
      ?? (tight ? Self.systemCellSpacing : Self.cellSpacing)
    let content = max(0, width - padding * 2)
    // 原地展开的卡片网格右边是窄列，列宽下限跟着放宽，见 `inlineMinimumCellWidth`。
    let columns = Self.columns(width: content, style: style,
                               minimumCellWidth: !tight && inlineLayout ? Self.inlineMinimumCellWidth : Self.minimumCellWidth)
    let columnWidth = max(0, (content - spacing * CGFloat(columns - 1)) / CGFloat(columns))
    let spanInsets = style == .system ? Self.systemCellInsets : Self.cellInsets
    let spans = candidates.indices.map { index in
      let chip = makeChip(candidate: candidates[index], index: index, reusing: measurementChip, interactive: false)
      return Self.span(titleWidth: chip.titleWidth, annotated: chip.glossLines > 0,
                       columns: columns, columnWidth: columnWidth, style: style,
                       glossWidth: chip.glossWidth,
                       horizontalInsets: spanInsets.leading + spanInsets.trailing)
    }
    let cells = Self.place(spans: spans, columns: columns)
    var frames = [CGRect](repeating: .zero, count: candidates.count)
    var y = padding, rowStart = 0
    while rowStart < cells.count {
      var rowEnd = rowStart + 1
      while rowEnd < cells.count, cells[rowEnd].row == cells[rowStart].row { rowEnd += 1 }
      var height = tight ? Self.systemCellHeight : Self.cellHeight
      for index in rowStart..<rowEnd {
        let chip = makeChip(candidate: candidates[index], index: index, reusing: measurementChip, interactive: false)
        height = max(height, cellHeight(for: chip, width: cellWidth(span: cells[index].span, columnWidth: columnWidth, spacing: spacing)))
      }
      for index in rowStart..<rowEnd {
        let cell = cells[index]
        frames[index] = CGRect(x: padding + CGFloat(cell.column) * (columnWidth + spacing), y: y,
                               width: cellWidth(span: cell.span, columnWidth: columnWidth, spacing: spacing), height: height)
      }
      y += height + spacing
      rowStart = rowEnd
    }
    gridLayout.replace(frames: frames, size: CGSize(width: width, height: max(0, y - spacing) + padding))
    scrollView.layoutIfNeeded()
    // 旋转或换代后收窄偏移，避免旧列表末尾的偏移把较短的新列表留在空白处。
    let offset = min(max(0, (pendingScrollOffset ?? scrollView.contentOffset).y),
                     max(0, gridLayout.collectionViewContentSize.height - scrollView.bounds.height))
    pendingScrollOffset = nil
    scrollView.setContentOffset(CGPoint(x: 0, y: offset), animated: false)
  }

  private func cellWidth(span: Int, columnWidth: CGFloat, spacing: CGFloat) -> CGFloat {
    columnWidth * CGFloat(span) + spacing * CGFloat(span - 1)
  }

  /// 44pt，或者标题加注释行需要更高时取所需高度：一页中带注释的候选块无论注释到没到，高度都一致。
  private func cellHeight(for chip: CandidateGridButton, width: CGFloat) -> CGFloat {
    let verticalInsets = style == .system ? Self.systemCellInsets : Self.cellInsets
    let insets = verticalInsets.top + verticalInsets.bottom
    let lines = chip.titleLineHeight + CGFloat(chip.glossLines) * UIFont.preferredFont(forTextStyle: .caption2).lineHeight
    if style == .system {
      // 系统样式按行数定高，不拿字串量出来的高度抬高整行：中文候选下的英文释义和英文候选下的中文释义都是一行，首块边框就该一样高。
      return ceil(max(Self.systemCellHeight, insets + lines + 2))
    }
    let measured = chip.sizeThatFits(CGSize(width: width, height: .greatestFiniteMagnitude)).height
    return ceil(max(Self.cellHeight, insets + lines + 2, chip.glossLines > 0 ? measured : 0))
  }

  private func makeChip(candidate: String, index: Int, reusing chip: CandidateGridButton,
                        interactive: Bool = true) -> CandidateGridButton {
    let number = index + 1
    let text = display(candidate)
    let markedText = CandidateCorrectionPolicy.markedWord(text, corrected: corrections.contains(index))
    let annotation = annotations.indices.contains(index) ? annotations[index] : .none
    let marks = markers.indices.contains(index) ? markers[index] : []
    let selected = index == selectedIndex
    let system = style == .system
    let secondary = (selected ? palette?.selectedTranslation : nil) ?? palette?.secondary
      ?? (system && !selected ? skin.panelSecondary : skin.secondary)
    // 坐了首选的双拼纠错：字按固定词的规则取强调色，注释行（纠错前的拼写和释义）也用强调色，和没坐首选的纠错区分开。选中格画在调色板的选中底色上，调色板给了那里的翻译色或文字色（选中翻译色，其次选中文字色）就照用，都没给才用强调色：微信外观的选中底色就是强调色，强调色的注释会看不见。与候选条同一条规则。
    let confidentCorrection = confidentCorrections.contains(index)
    let annotationColor = confidentCorrection
      ? (selected ? palette?.selectedTranslation ?? palette?.selectedText : nil)
        ?? palette?.accent ?? (system && !selected ? skin.panelAccent : skin.accent) : secondary
    let paragraph = NSMutableParagraphStyle()
    paragraph.lineBreakMode = .byTruncatingTail
    // 系统样式的格子是纯文字、左对齐；卡片样式每个格子画得像按键，居中才对称。
    paragraph.alignment = style == .system ? .left : .center
    let insets = style == .system ? Self.systemCellInsets : Self.cellInsets
    var font = CandidateFontPreference.font(.body, scale: candidateScale, families: candidateFamilies)
    // 首选（空格会上屏的那个）在候选条里是半粗体，展开网格里同样加粗，高亮的样子前后一致。
    if selected { font = Self.semibold(font) }
    var title = AttributedString(markedText, attributes: AttributeContainer([.font: font, .paragraphStyle: paragraph]))
    title += KeyboardViewController.markerRun(marks, color: secondary, scale: candidateScale)
    let titleWidth = ceil(NSAttributedString(title).size().width) + insets.leading + insets.trailing
    let glossTextLines: [Substring] = annotation.text.isEmpty
      ? [] : annotation.text.split(separator: "\n", omittingEmptySubsequences: false)
    let glossLines = glossTextLines.count
    let captionFont = UIFont.preferredFont(forTextStyle: .caption2)
    // 与候选条同一套量法：取最长一行的宽度，系统样式据此判断要不要给释义多一列（见 `span`）。
    let glossWidth = glossTextLines.map {
      ceil((String($0) as NSString).size(withAttributes: [.font: captionFont]).width)
    }.max() ?? 0
    if glossLines > 0 {
      for line in glossTextLines {
        title += AttributedString("\n" + String(line), attributes: AttributeContainer([
          .font: captionFont, .paragraphStyle: paragraph,
          .foregroundColor: annotationColor,
        ]))
      }
    }
    var configuration = UIButton.Configuration.plain()
    configuration.attributedTitle = title
    if system {
      // 系统样式的选中格与候选条的首选词块同一套画法（同样的底色、圆角和字色），展开前后高亮不会换样子；其余格子只有文字，钉住和坐首位纠错仍用强调色。
      configuration.baseForegroundColor = selected
        ? palette?.selectedText ?? palette?.accent ?? skin.candidateAccent
        : marks.contains(where: \.pinned) || confidentCorrection
          ? palette?.accent ?? skin.panelAccent : palette?.text ?? skin.panelForeground
    } else {
      configuration.baseForegroundColor = selected || marks.contains(where: \.pinned) || confidentCorrection
        ? (selected ? palette?.selectedText : nil) ?? palette?.accent ?? skin.accent : palette?.text ?? skin.keyForeground
    }
    let aiPlaceholder = aiPlaceholders.contains(index)
    if aiPlaceholder { configuration.baseForegroundColor = secondary }
    configuration.contentInsets = system
      ? insets : palette?.layout?.chipInsets(fontSize: font.pointSize, fallback: Self.cellInsets) ?? Self.cellInsets
    configuration.background.cornerRadius = skin.cornerRadius
    let nativeStyle = palette?.usesKeyboardStyle ?? true
    // 系统样式的格子只有文字，选中时铺候选条首选词块那块底（桌面调色板与候选条同一条取色规则）；卡片样式是按键面和强调色底。
    let systemSelectedFill = palette.map { canvas?.panelLoaded == true ? $0.selected : $0.hover } ?? skin.keyBackground
    // 卡片样式的格子底按设置里的「候选格子不透明度」调淡，调到 0 就只剩文字。选中那一格不跟着淡，否则调低之后看不出哪个是首选。
    let chipOpacity = style == .card ? CandidatePanelChipOpacityPreference.opacity : 1
    let keyFace = skin.keyBackground.withAlphaComponent(skin.keyBackground.cgColor.alpha * chipOpacity)
    let fill = system
      ? (selected ? systemSelectedFill : UIColor.clear)
      : selected ? palette?.selected ?? skin.accentSoft : nativeStyle ? keyFace : UIColor.clear
    configuration.background.backgroundColor = fill
    if selected, !system, let palette, palette.showSelectedBar {
      configuration.background.customView = CandidateSelectionBarView(color: palette.selectedBar ?? palette.accent, layout: palette.layout, fontSize: font.pointSize)
    }
    configuration.background.strokeWidth = system ? 0 : nativeStyle ? 0 : palette?.layout?.borderWidth ?? 1
    configuration.background.strokeColor = system ? .clear : palette?.border ?? .clear
    configuration.background.cornerRadius = system
      ? KeyboardViewController.candidateChipRadius : palette?.layout?.itemRadius ?? canvas?.itemCornerRadius ?? skin.cornerRadius
    // 格子随单元格复用，被手指按过的格子再套用 configuration 时 UIKit 会给标题挂 0.25s 的淡入淡出（`CATransition` fade），面板重新载入后新旧两个词叠着渐变。候选按 #10330 立即呈现，换字放在不带动画的块里做完；只用来量尺寸的格子不上屏，不必立即布局。
    UIView.performWithoutAnimation {
      chip.configuration = configuration
      // 套用 configuration 会重建标题标签，这里立即钉住行数：系统样式的长释义因此被截在一行内，不会换行把首块边框撑高。测量用的格子也要钉住，否则量出来的高度是上一次复用留下的行数。
      chip.titleLabel?.numberOfLines = 1 + glossLines
      if interactive { chip.layoutIfNeeded() }
    }
    chip.configurationUpdateHandler = { button in
      button.configuration?.background.backgroundColor = button.isHighlighted ? fill.keyboardPressedBrightness(0.88) : fill
    }
    chip.titleWidth = titleWidth
    chip.titleLineHeight = font.lineHeight
    chip.glossWidth = glossWidth
    chip.glossLines = glossLines
    chip.titleLineCount = 1 + glossLines
    // 选中的格子平铺在它的底色上；其余格子都画得像按键，包括阴影。格子底被调淡之后不再带阴影：半透明的按键投一块实心影子会很脏。
    chip.drawsKeyShadow = !system && nativeStyle && !selected && skin.hasShadow && chipOpacity > 0.99
    chip.accessibilityIdentifier = "panelCandidate-\(number)"
    chip.accessibilityLabel = annotation.accessibilityDescription.isEmpty
      ? "候选词 \(number)：\(text)"
      : "候选词 \(number)：\(text)，\(annotation.accessibilityDescription)"
    for marker in marks { chip.accessibilityLabel? += "，\(marker.spoken)" }
    if confidentCorrection { chip.accessibilityLabel? += KeyboardCandidateAnnotation.confidentCorrectionSpoken }
    if aiPlaceholder { chip.accessibilityLabel = "候选词 \(number)：\(CandidateMarker.pendingSpoken(candidate, markers: marks))" }
    chip.accessibilityTraits = selected ? [.button, .selected] : [.button]
    // 测量复用同一个按钮，不创建交互闭包；复用可见格子时先移除上一条候选的选择动作。
    if interactive {
      let action = UIAction.Identifier("candidateSelect")
      chip.removeAction(identifiedBy: action, for: .primaryActionTriggered)
      chip.addAction(UIAction(identifier: action) { [onSelect] _ in onSelect(index) }, for: .primaryActionTriggered)
      chip.candidateIndex = index
      if chip.gestureRecognizers?.contains(where: { $0 is UILongPressGestureRecognizer }) != true {
        let hold = UILongPressGestureRecognizer(target: self, action: #selector(holdCandidate(_:)))
        hold.minimumPressDuration = 0.5
        chip.addGestureRecognizer(hold)
      }
      chip.accessibilityCustomActions = [
        UIAccessibilityCustomAction(name: "查看释义") { [weak self, weak chip] _ in
          guard let self, let chip else { return false }
          onLongPress(chip.candidateIndex)
          return true
        },
      ]
    }
    return chip
  }

  @objc private func holdCandidate(_ hold: UILongPressGestureRecognizer) {
    guard hold.state == .began, let chip = hold.view as? CandidateGridButton else { return }
    onLongPress(chip.candidateIndex)
  }

  private static func semibold(_ font: UIFont) -> UIFont {
    let descriptor = font.fontDescriptor.addingAttributes([
      .traits: [UIFontDescriptor.TraitKey.weight: UIFont.Weight.semibold.rawValue],
    ])
    return UIFont(descriptor: descriptor, size: font.pointSize)
  }
}

/// 单元格只持有一个可复用按钮；候选身份在配置时绑定到完整列表的位置。
private final class CandidateGridCell: UICollectionViewCell {
  let chip = CandidateGridButton(frame: .zero)

  override init(frame: CGRect) {
    super.init(frame: frame)
    contentView.addSubview(chip)
    chip.autoresizingMask = [.flexibleWidth, .flexibleHeight]
  }

  @available(*, unavailable)
  required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

  override func layoutSubviews() {
    super.layoutSubviews()
    chip.frame = contentView.bounds
  }
}

/// 布局保留全部几何，按纵向有序的行二分查找可见范围，不在每次滚动时遍历整个候选列表。
private final class CandidateGridLayout: UICollectionViewLayout {
  private var frames: [CGRect] = []
  private var size = CGSize.zero

  func replace(frames: [CGRect], size: CGSize) {
    self.frames = frames
    self.size = size
    invalidateLayout()
  }

  override var collectionViewContentSize: CGSize { size }

  override func layoutAttributesForItem(at indexPath: IndexPath) -> UICollectionViewLayoutAttributes? {
    guard frames.indices.contains(indexPath.item) else { return nil }
    let attributes = UICollectionViewLayoutAttributes(forCellWith: indexPath)
    attributes.frame = frames[indexPath.item]
    return attributes
  }

  override func layoutAttributesForElements(in rect: CGRect) -> [UICollectionViewLayoutAttributes]? {
    var lower = 0, upper = frames.count
    while lower < upper {
      let middle = lower + (upper - lower) / 2
      if frames[middle].maxY < rect.minY { lower = middle + 1 } else { upper = middle }
    }
    var attributes: [UICollectionViewLayoutAttributes] = []
    while lower < frames.count, frames[lower].minY <= rect.maxY {
      if frames[lower].intersects(rect), let item = layoutAttributesForItem(at: IndexPath(item: lower, section: 0)) {
        attributes.append(item)
      }
      lower += 1
    }
    return attributes
  }
}

/// 网格中的一个格子：类似按键的按钮，标题保持行数，阴影跟随键盘的按键阴影。
private final class CandidateGridButton: UIButton {
  /// 格子随单元格复用，长按时按它找到当前显示的是哪个候选。
  var candidateIndex = 0
  /// 第一行加上格子内边距后的宽度，决定占几列。
  var titleWidth: CGFloat = 0
  var titleLineHeight: CGFloat = 0
  /// 释义最长一行的宽度（不含格子内边距）。系统样式据此决定长释义要不要跨两列，避免换行抬高整行。
  var glossWidth: CGFloat = 0
  var glossLines = 0
  var drawsKeyShadow = false {
    didSet { updateShadow() }
  }

  /// 刚设置 configuration 后立即给 `titleLabel?.numberOfLines` 赋值不会生效：UIKit 在套用 configuration 时会重建标题标签，所以每次布局都重新设置这个上限（与 `KeyboardKeyButton.titleLineCount` 的做法相同）。
  var titleLineCount = 1 {
    didSet { setNeedsLayout() }
  }

  override init(frame: CGRect) {
    super.init(frame: frame)
    registerForTraitChanges([UITraitUserInterfaceStyle.self]) { (button: CandidateGridButton, _: UITraitCollection) in
      button.updateShadow()
    }
  }

  @available(*, unavailable)
  required init?(coder: NSCoder) { fatalError("init(coder:) is not used") }

  private func updateShadow() {
    let skin = KeyboardTheme.current
    layer.shadowOpacity = drawsKeyShadow ? 1 : 0
    layer.shadowColor = skin.keyShadowColor.resolvedColor(with: traitCollection).cgColor
    layer.shadowRadius = skin.shadowRadius
    layer.shadowOffset = CGSize(width: 0, height: skin.shadowOffset)
  }

  override func layoutSubviews() {
    super.layoutSubviews()
    titleLabel?.numberOfLines = titleLineCount
    if layer.shadowOpacity > 0 {
      layer.shadowPath = UIBezierPath(roundedRect: bounds, cornerRadius: KeyboardTheme.current.cornerRadius).cgPath
    }
  }
}
