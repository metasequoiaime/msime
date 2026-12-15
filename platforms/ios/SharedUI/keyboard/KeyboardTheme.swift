import UIKit

/// 触屏键盘如何绘制一个全局主题：使用 client-services 为它解析出的键盘配色；没有解析出配色时（`system`，或既无基础主题也无设计的自定义主题），使用应用主题所在季节的跟随系统配色（`SeasonKeyboardTokens`），应用主题也解析不了时退回 UIKit 自带 token 作为经典兜底；`native`（原生）不跟季节，画系统键盘的 token（`SystemKeyboardTokens`）；此外还有自定义主题自带的键盘设计。
///
/// A design is drawn in full (photo, gradient, pattern, key shape and material); every other theme draws flat keys in the design's native geometry (dc.html L1555-1558).
struct KeyboardTheme: Equatable {
  let id: String
  /// 解析出的 `keyboard` 配色；主题没有解析出配色时为季节配色（原生皮肤除外，它不跟季节）；为 nil 时绘制原生 token。有 `darkPalette` 时它只是浅色模式的配色。
  let palette: ThemeKeyboardPalette?
  /// 深色模式的键盘配色，只在浅色、深色两次解析的固定明暗不同时才有：自定义主题的浅色槽位、深色槽位各放一款不同明暗的皮肤，两种明暗各画各自的底。这时 `appearance` 为 nil，键盘跟随自己的明暗，颜色按 trait 在 `palette` 和它之间取。其余情况为 nil，`palette` 两种明暗通用。
  let darkPalette: ThemeKeyboardPalette?
  /// The fixed mode of the theme's surfaces, nil to follow the keyboard's mode.
  let appearance: UIUserInterfaceStyle?
  /// `custom_theme.keyboard`, only while the custom theme is the one drawn.
  let design: CustomKeyboardSkin?

  init(id: String, palette: ThemeKeyboardPalette?, appearance: UIUserInterfaceStyle?, design: CustomKeyboardSkin?) {
    self.init(id: id, palette: palette, darkPalette: nil, appearance: appearance, design: design)
  }

  private init(id: String, palette: ThemeKeyboardPalette?, darkPalette: ThemeKeyboardPalette?,
               appearance: UIUserInterfaceStyle?, design: CustomKeyboardSkin?) {
    self.id = id
    self.appearance = appearance
    self.design = id == GlobalThemeCatalog.customId ? design?.normalized : nil
    let fallback = Self.fallbackPalette(id: id, design: self.design)
    if let darkPalette {
      // 两种明暗各有配色时，没解析出配色的那一边也要有具体颜色才能按 trait 取：季节配色，应用主题也解析不了时为原生 token。
      self.palette = palette ?? fallback ?? Self.nativePalette
      self.darkPalette = darkPalette
    } else {
      self.palette = palette ?? fallback
      self.darkPalette = nil
    }
  }

  /// 主题没有解析出键盘配色时画的季节配色；原生皮肤、键盘设计或应用主题解析不了时为 nil，即原生 token。
  private static func fallbackPalette(id: String, design: CustomKeyboardSkin?) -> ThemeKeyboardPalette? {
    design == nil && id != GlobalThemeCatalog.nativeId && SeasonKeyboardTokens.isAvailable ? SeasonKeyboardTokens.palette : nil
  }

  /// 原生 token 拼成的配色，只用于两种明暗各有配色、其中一边什么都没解析出来的时候。
  private static let nativePalette = ThemeKeyboardPalette(
    background: NativeKeyboardTokens.background, key: NativeKeyboardTokens.key, functionKey: NativeKeyboardTokens.functionKey,
    text: NativeKeyboardTokens.text, secondary: NativeKeyboardTokens.secondary, accent: NativeKeyboardTokens.accent,
    onAccent: UIColor { $0.userInterfaceStyle == .dark ? .black : .white },
    candidateAccent: NativeKeyboardTokens.candidateAccent)

  /// 实际绘制的配色：没有 `darkPalette` 时就是 `palette`；有时每个颜色按 trait 的明暗在两者之间取。
  private var drawnPalette: ThemeKeyboardPalette? {
    guard let palette, let darkPalette else { return palette }
    func byMode(_ light: UIColor, _ dark: UIColor) -> UIColor {
      UIColor { traits in (traits.userInterfaceStyle == .dark ? dark : light).resolvedColor(with: traits) }
    }
    return ThemeKeyboardPalette(
      background: byMode(palette.background, darkPalette.background), key: byMode(palette.key, darkPalette.key),
      functionKey: byMode(palette.functionKey, darkPalette.functionKey), text: byMode(palette.text, darkPalette.text),
      secondary: byMode(palette.secondary, darkPalette.secondary), accent: byMode(palette.accent, darkPalette.accent),
      onAccent: byMode(palette.onAccent, darkPalette.onAccent),
      candidateAccent: byMode(palette.candidateAccent ?? palette.accent, darkPalette.candidateAccent ?? darkPalette.accent))
  }

  /// The custom theme drawn from `design` alone, for previews of a design that is not applied yet.
  static func designed(_ design: CustomKeyboardSkin) -> KeyboardTheme {
    KeyboardTheme(id: GlobalThemeCatalog.customId, palette: nil, appearance: nil, design: design)
  }

  static let system = KeyboardTheme(id: GlobalThemeCatalog.systemId, palette: nil, appearance: nil, design: nil)

  /// 按 `document` 的设置解析主题 `id`。浅色、深色各解析一次：两次的固定明暗相同时（内置主题、跟随系统、没设皮肤的自定义主题）键盘配色与明暗无关，用浅色那次；自定义主题的两个槽位放了不同明暗的皮肤时两次不同，这时不固定明暗，键盘按自己的明暗在两套配色之间取，深色槽位的皮肤才画得出来。没有文档时用 App Group 里的设计代替 `custom_theme`，即键盘在会话加载前看到的样子。
  static func resolve(_ id: String, document: [String: Any]?,
                      skinsRoot: URL? = ExternalCandidateSkin.defaultRoot) -> KeyboardTheme {
    var custom = GlobalThemePreference.customTheme(in: document)
    let design: CustomKeyboardSkin?
    if document == nil {
      design = CustomKeyboardSkinStore.stored
      if let design, let value = CustomKeyboardSkin.documentValue(design) { custom["keyboard"] = value }
    } else {
      design = GlobalThemePreference.design(in: document)
    }
    guard let light = ResolvedTheme.resolve(globalTheme: id, customTheme: custom, dark: false, skinsRoot: skinsRoot) else {
      return KeyboardTheme(id: id, palette: nil, appearance: nil, design: design)
    }
    guard let dark = ResolvedTheme.resolve(globalTheme: id, customTheme: custom, dark: true, skinsRoot: skinsRoot),
          dark.appearance != light.appearance else {
      return KeyboardTheme(id: light.id, palette: light.keyboard, appearance: light.appearance, design: design)
    }
    let normalized = light.id == GlobalThemeCatalog.customId ? design?.normalized : nil
    let darkPalette = dark.keyboard ?? fallbackPalette(id: light.id, design: normalized) ?? nativePalette
    return KeyboardTheme(id: light.id, palette: light.keyboard, darkPalette: darkPalette, appearance: nil, design: design)
  }

  /// `document` 里所选的主题，没有文档时取 App Group 里的。给了 `dark` 时按那种明暗取实际生效的主题（`GlobalThemeCatalog.effectiveId`）：所选主题属于另一种明暗时是跟随系统。
  static func resolve(document: [String: Any]?, dark: Bool? = nil) -> KeyboardTheme {
    let selected = document == nil ? GlobalThemePreference.selected : GlobalThemePreference.theme(in: document)
    return resolve(dark.map { GlobalThemeCatalog.effectiveId(selected, dark: $0) } ?? selected, document: document)
  }

  private static let lock = NSLock()
  private static var stored: KeyboardTheme?
  /// 键盘画在哪种明暗下，由键盘在明暗变化时经 `reload(_:dark:)` 设置；之后的每次 `reload` 都按它取实际生效的主题。App 里不设置，`current` 就是所选的主题。
  private static var storedMode: Bool?
  static var mode: Bool? {
    lock.lock()
    defer { lock.unlock() }
    return storedMode
  }

  /// The theme the keyboard draws now. The keyboard sets it from its session's document whenever the document or the selection changes (`reload`); until then, and in the app, it is resolved from the shared document once.
  static var current: KeyboardTheme {
    lock.lock()
    let theme = stored
    lock.unlock()
    return theme ?? reload(MetasequoiaInputSessionBridge.loadSharedPreferences())
  }

  /// 重新解析 `document` 所选的主题并设为 `current`；键盘设置过明暗时取那种明暗下实际生效的主题。
  @discardableResult
  static func reload(_ document: [String: Any]?) -> KeyboardTheme {
    let theme = resolve(document: document, dark: mode)
    lock.lock()
    stored = theme
    lock.unlock()
    return theme
  }

  /// 记下键盘画在哪种明暗下，再按它 `reload`；nil 不再按明暗换主题。
  @discardableResult
  static func reload(_ document: [String: Any]?, dark: Bool?) -> KeyboardTheme {
    lock.lock()
    storedMode = dark
    lock.unlock()
    return reload(document)
  }

  var title: String { GlobalThemeCatalog.title(id) }
  var isCustom: Bool { id == GlobalThemeCatalog.customId }
  /// 「原生」皮肤：画系统键盘的 token，背景交给系统键盘底板。
  var isNative: Bool { id == GlobalThemeCatalog.nativeId }
  /// 原生皮肤在 iOS 26 起画的扁平按键：字母键和功能键同色、没有底边阴影、圆角更大。
  private var drawsLiquidGlassKeys: Bool { isNative && SystemKeyboardTokens.drawsLiquidGlassKeyboard }
  /// 原生皮肤、经典兜底和选了原生底板的自定义设计都让系统绘制背景。各触摸视图以 `nativeBackgroundFill` 保留命中，透出扩展窗口外的同一块底板。
  var drawsNativeBackground: Bool { design?.iosNativeBackground == true || (palette == nil && design == nil) }

  /// `nativeBackgroundFill` 的透明度。系统按什么判定「这里有扩展的内容」没有定论：#7682 的真机观察更像是按带内容的图层边界（整格图像透明的边缘也能点），而不是按像素透明度；1% 是在两种判定下都保险的取值，按像素判定时 8 位合成后约 2.55/255，量化后仍不为 0。真机验收之前不要往下调。
  static let nativeBackgroundFillAlpha: CGFloat = 0.01

  /// 把背景交给系统底板时，键盘根视图、底板和每一块要收触摸的透明界面（功能面板、分页网格、功能格子、候选栏、符号面板）各自铺的一层：键盘自己的底色，透明度只有 `nativeBackgroundFillAlpha`，叠在系统底板（iOS 26 起是 Liquid Glass）上看不出来。这是对 #10173 的推断性修复：键盘扩展的触摸先经系统跨进程命中，#7682 在真机上看到只挂 `CAShapeLayer` 的按钮收不到触摸、给按钮本身补上整格内容后才收得到，而当时它背后的根视图和底板都是不透明的，所以不能只在最底下铺一层，要让收触摸的视图自己带内容。原生皮肤下这些视图原本都是 `.clear`，从格子、格子之间、候选之间起手的点按和滑动就可能被丢掉。尚未在真机上验证。只在 `drawsNativeBackground` 时使用，其他皮肤本来就画不透明的背景。
  var nativeBackgroundFill: UIColor { background.withAlphaComponent(Self.nativeBackgroundFillAlpha) }

  /// 键盘进程可能存活好几天，足够水杉四季换到下一个季节，或者应用换选另一个应用主题。键盘在 `viewWillAppear` 里读取 `current` 之前调用它；季节不在别处缓存，跟随系统配色每次解析时都会读它，品牌键再从当前皮肤配色取色。返回季节或所选应用主题是否变了：变了时跟随系统配色换了一组新实例（见 `SeasonKeyboardTokens`），调用方要重新解析 `current`，按键才会重新解析颜色。
  @discardableResult
  static func refreshSeason() -> Bool {
    let version = AppThemePalette.version
    AppThemePalette.refresh()
    return AppThemePalette.version != version
  }

  var background: UIColor {
    if design?.iosNativeBackground == true { return SystemKeyboardTokens.background }
    if let design { return CustomKeyboardSkin.color(design.background) }
    return drawnPalette?.background ?? (isNative ? SystemKeyboardTokens.background : NativeKeyboardTokens.background)
  }
  /// Letter keys and the space bar (`kb.key`).
  var keyBackground: UIColor {
    if let design { return CustomKeyboardSkin.color(design.keyBackground).withAlphaComponent(CGFloat(design.keyOpacity ?? 1)) }
    return drawnPalette?.key ?? (isNative ? SystemKeyboardTokens.key : NativeKeyboardTokens.key)
  }
  /// Shift, delete, 123, the symbol and language keys (`kb.spec`).
  var functionKeyBackground: UIColor {
    if design != nil { return keyBackground }
    return drawnPalette?.functionKey ?? (isNative ? SystemKeyboardTokens.functionKey : NativeKeyboardTokens.functionKey)
  }
  var keyForeground: UIColor {
    if let design { return CustomKeyboardSkin.color(design.keyForeground) }
    return drawnPalette?.text ?? NativeKeyboardTokens.text
  }
  /// Key hints, the space bar label, candidate numbers (`kb.sub`).
  var secondary: UIColor {
    drawnPalette?.secondary ?? (design.map { CustomKeyboardSkin.color($0.keyForeground).withAlphaComponent(0.6) } ?? NativeKeyboardTokens.secondary)
  }
  /// 原生底板随系统明暗变化，底板上对比度不足时使用系统文字色。
  var panelForeground: UIColor {
    guard let design, design.iosNativeBackground == true else { return keyForeground }
    return Self.systemBackdropColor(design.keyForeground, fallback: NativeKeyboardTokens.text)
  }

  var panelSecondary: UIColor {
    design?.iosNativeBackground == true ? .secondaryLabel : secondary
  }

  var panelAccent: UIColor {
    guard let design, design.iosNativeBackground == true else { return accent }
    return Self.systemBackdropColor(design.accent, fallback: SystemKeyboardTokens.accent)
  }

  private static func systemBackdropColor(_ rgb: UInt32, fallback: UIColor) -> UIColor {
    UIColor { traits in
      let systemColor = SystemKeyboardTokens.background.resolvedColor(with: traits)
      return CustomKeyboardSkin.contrast(rgb, CustomKeyboardSkin.rgb(systemColor)) >= 4.5
        ? CustomKeyboardSkin.color(rgb)
        : fallback.resolvedColor(with: traits)
    }
  }

  /// 主题强调色：提示和开启态标记；候选条首选的字色另见 `candidateAccent`。
  var accent: UIColor {
    if let design { return CustomKeyboardSkin.color(design.accent) }
    return drawnPalette?.accent ?? (isNative ? SystemKeyboardTokens.accent : NativeKeyboardTokens.accent)
  }
  /// 候选条首选（空格会上屏的那个）的字色：配色给了 `candidateAccent` 时用它（跟随系统的季节配色和经典兜底，浅色加深到 WCAG AA），否则就是 `accent`；没有配色的经典兜底用 `NativeKeyboardTokens.candidateAccent`。
  var candidateAccent: UIColor {
    if design != nil { return accent }
    if let palette = drawnPalette { return palette.candidateAccent ?? palette.accent }
    return isNative ? SystemKeyboardTokens.accent : NativeKeyboardTokens.candidateAccent
  }
  /// 回车键使用主题强调色；原生皮肤使用柔和水杉绿，键盘设计使用自己的操作色。
  var actionBackground: UIColor {
    if let design { return CustomKeyboardSkin.color(design.actionBackground) }
    return drawnPalette?.accent ?? (isNative ? SystemKeyboardTokens.accent : NativeKeyboardTokens.accent)
  }
  /// `actionBackground` 上的文字：配色自己的 `on_accent`，跟随系统配色在浅色下为白色、深色下为 Rust 算出的 mix(accent 25%, #000)。经典兜底在深色主色 `#5FBF84` 上用黑字，因为设计稿的白字在那里对比度只有 2.3:1。
  var actionForeground: UIColor {
    if let design { return CustomKeyboardSkin.color(CustomKeyboardSkin.readableText(on: design.actionBackground)) }
    if let palette = drawnPalette { return palette.onAccent }
    if isNative { return SystemKeyboardTokens.onAccent }
    return UIColor { $0.userInterfaceStyle == .dark ? .black : .white }
  }
  /// 画在 `accent` 填充上的图形，例如语音面板的麦克风：配色自己的 `on_accent`；键盘设计时为其主色上可读的文字色；经典主色上与 `actionForeground` 一样用白或黑。
  var onAccent: UIColor {
    if let design { return CustomKeyboardSkin.color(CustomKeyboardSkin.readableText(on: design.accent)) }
    if let palette = drawnPalette { return palette.onAccent }
    if isNative { return SystemKeyboardTokens.onAccent }
    return UIColor { $0.userInterfaceStyle == .dark ? .black : .white }
  }
  /// 作为浅色调的主题主色：凡是有配色的主题，浅色下透明度 `22`、深色下 `40`（即设计稿的 `accentSoft`，与 Android 的 `KeyboardSkin` 一致）；什么都没解析出来时为经典的 `.14` / `.26` 绿色；键盘设计时为其主色的 20%。它是候选栏 `selected` 槽位的兜底。
  var accentSoft: UIColor {
    if design != nil { return accent.withAlphaComponent(0.2) }
    guard let palette = drawnPalette else { return isNative ? SystemKeyboardTokens.accentSoft : NativeKeyboardTokens.accentSoft }
    // 尽量用共享或静态颜色：候选栏配色会做相等比较，而新建的动态颜色永远不等于另一个颜色。
    if palette == SeasonKeyboardTokens.palette { return SeasonKeyboardTokens.accentSoft }
    let soft = { (dark: Bool) in palette.accent.withAlphaComponent(dark ? 0x40 / 255 : 0x22 / 255) }
    if let appearance { return soft(appearance == .dark) }
    return UIColor { soft($0.userInterfaceStyle == .dark).resolvedColor(with: $0) }
  }
  /// 开启状态磁贴的文字、图标与角标：当前主题的主色。
  var toggleForeground: UIColor { accent }
  /// 激活的工具栏按钮（其面板已打开）背后的底板：当前主题的 `accentSoft`。
  var toolbarActiveBackground: UIColor { accentSoft }

  /// 不论哪种模式表面都是深色的主题 id，它们的分隔线使用白色细线。
  private static let darkSurfaceIds: Set<String> = ["shuishan", "night", "ink"]

  /// 分隔线、虚线辅助线、未激活的页码圆点和未选中的圆环（设计稿的 `kbHair`）：深色键盘上为白色 .14，浅色键盘上为黑色 .12。主题在深色模式下、固定深色外观下，或属于 `darkSurfaceIds` 时算深色；键盘设计在背景相对亮度低于 0.5 时算深色。
  var hairline: UIColor {
    let light = UIColor(white: 0, alpha: 0.12), dark = UIColor(white: 1, alpha: 0.14)
    if let design, design.iosNativeBackground != true {
      return CustomKeyboardSkin.luminance(design.background) < 0.5 ? dark : light
    }
    let alwaysDark = Self.darkSurfaceIds.contains(id), appearance = self.appearance
    return UIColor { traits in alwaysDark || Self.isDark(traits, appearance) ? dark : light }
  }

  /// 工具栏 logo 的圆底：当前皮肤的强调色混入键盘底色；原生皮肤保留系统 token。
  var logoCircle: UIColor {
    if isNative { return SystemKeyboardTokens.logoCircle }
    return UIColor { traits in
      AppThemePalette.mix(accent.resolvedColor(with: traits), Self.isDark(traits, appearance) ? 22 : 14,
                          background.resolvedColor(with: traits))
    }
  }
  /// 圆底里的 logo 图形随皮肤强调色着色，白色笔画保持原样。
  var logoMark: UIColor {
    if isNative { return SystemKeyboardTokens.logoMark }
    return UIColor { traits in
      AppThemePalette.mix(accent.resolvedColor(with: traits), 82, .black)
    }
  }

  /// `traits` 是否绘制为深色，主题的固定外观优先于 trait 自身的样式。
  private static func isDark(_ traits: UITraitCollection, _ appearance: UIUserInterfaceStyle?) -> Bool {
    (appearance ?? traits.userInterfaceStyle) == .dark
  }

  /// 设计自带的圆角；原生皮肤在 iOS 26 起用系统键盘的圆角（`SystemKeyboardTokens.cornerRadius`）；其余为设计稿的原生按键圆角：手机 5、iPad 7。
  var cornerRadius: CGFloat {
    if let design { return CGFloat(design.cornerRadius) }
    if drawsLiquidGlassKeys { return SystemKeyboardTokens.cornerRadius }
    return UIDevice.current.userInterfaceIdiom == .pad ? 7 : 5
  }
  var borderWidth: CGFloat { design.map { CGFloat($0.borderWidth) } ?? 0 }
  var borderColor: UIColor {
    if let rgb = design?.customBorderColor { return CustomKeyboardSkin.color(rgb) }
    return accent.withAlphaComponent(0.28)
  }
  /// 按键投影，含透明度：优先用设计自带的，否则为按键边缘 `0 1px 0 rgba(38,62,44,.3)`（浅色）和 `rgba(0,0,0,.55)`（深色）（`NativeKeyboardTokens.keyShadowColor`）。绘制类按键单元格的面板会连同 `shadowOffset` 和 `shadowRadius` 一起复用它。
  var keyShadowColor: UIColor {
    if let design { return UIColor.black.withAlphaComponent(CGFloat(design.shadow)) }
    return isNative ? SystemKeyboardTokens.keyShadowColor : Self.nativeKeyShadowColor
  }
  /// 以按键绘制和皮肤预览读取的名字暴露的 `keyShadowColor`。
  var shadowColor: UIColor { keyShadowColor }

  private static let nativeKeyShadowColor = UIColor { traits in
    let dark = traits.userInterfaceStyle == .dark
    return NativeKeyboardTokens.keyShadowColor.resolvedColor(with: traits).withAlphaComponent(CGFloat(dark
      ? NativeKeyboardTokens.keyShadowOpacity.dark : NativeKeyboardTokens.keyShadowOpacity.light))
  }
  /// 设计按自己的阴影；原生皮肤在 iOS 26 起与系统键盘一样没有底边阴影；其余主题都有。
  var hasShadow: Bool { design.map { $0.shadow > 0 } ?? !drawsLiquidGlassKeys }
  var shadowRadius: CGFloat { design == nil ? NativeKeyboardTokens.keyShadowRadius : 3 }
  var shadowOffset: CGFloat { design == nil ? NativeKeyboardTokens.keyShadowOffset : 2 }
  var usesMonospacedFont: Bool { design?.monospaced ?? false }
  var pattern: Int { design?.pattern ?? 0 }
}
