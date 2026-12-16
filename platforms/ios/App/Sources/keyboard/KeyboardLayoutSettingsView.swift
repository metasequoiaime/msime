import AudioToolbox
import SwiftUI
import UIKit

/// 键盘页，对应 Android 的 `KeyboardOptionsPage`：带高度拖柄的实时预览，然后是布局（中文键盘 26 / 18 / 14 / 9 键、双拼和五笔的字母键布局、双拼键位提示、高度和间距）、按键反馈、手势、iPad 选项、恢复默认和更多（候选栏、键盘工具栏、AI 润色与回复）。
///
/// 按键反馈里的「音效」选按键音包：列表是 `msime_client_plugins` 的 `catalog` 里的按键音包（`KeySoundPackPolicy.packs`），选中时写共享偏好 `plugins.key_sound.pack` 并试听这个包的普通键声音。按键音关着时这一行置灰。
///
/// 设计稿里的按键弹出预览没有做：键盘本身不支持。手势里的滑动输入符号、显示字母键角标、显示下滑动作提示和长按空格语音输入与 Android 一样是本机开关（`KeyboardLayoutPreference.swipeSymbols`、`letterCornerHints`、`letterSwipeHint`、`spaceVoice`），默认开；九键 flick 阈值写共享偏好 `touch_nine_key_flick_threshold`，三端使用同一范围和默认值。长按空格语音另在语音输入页有同一个开关；iOS 工具栏不放语音按钮，不读写 `touch_voice_shortcut`。这里每次只保存用户刚动的那一项几何尺寸，见 `save(_:)`。
struct KeyboardLayoutSettingsView: View {
  @State private var keySpacing = KeyboardLayoutPreference.keySpacing
  @State private var rowSpacing = KeyboardLayoutPreference.rowSpacing
  @State private var height = KeyboardLayoutPreference.heightAdjustment
  @State private var skin = KeyboardTheme.current
  @State private var scheme = InputSchemePreference.scheme
  @State private var shuangpinLayout = TouchShuangpinLayoutPreference.layout
  @State private var wubiLayout = TouchWubiLayoutPreference.layout
  /// 预览底行的 0 是否单画：九键双拼只在 0 上还带声母/零声母的自定义表里画（`KeyboardPreviewFace.drawsNineKeyZero`），
  /// 其余方案键盘已把 0 并进空格，预览跟着不画。
  @State private var previewNineKeyZero = false
  @State private var hideLanguageKey = KeyboardLayoutPreference.hideLanguageKey
  @State private var tabletFullKeys = KeyboardLayoutPreference.tabletFullKeys
  @State private var tabletSplit = KeyboardLayoutPreference.tabletSplit
  /// iPhone 的「分离式键盘」（#10224），App Group `keyboard.phone.landscapeSplit`。
  @State private var phoneSplit = KeyboardLayoutPreference.phoneLandscapeSplit
  @State private var splitLetterDuplicates = KeyboardLayoutPreference.splitLetterDuplicates
  /// 「大屏单手时侧边显示数字键盘」（共享偏好 `touch_one_handed_side_panel`），取自共享文档。
  @State private var oneHandSidePad = TouchOneHandedSidePanelPreference.load() == .numberPad
  @State private var glideTyping = KeyboardLayoutPreference.glideTyping
  @State private var bilingualGlide = KeyboardLayoutPreference.bilingualGlide
  @State private var cursorSwipe = KeyboardLayoutPreference.cursorSwipe
  /// 「滑动删除速度」的档位（1 到 10），滑条用 Double。
  @State private var backspaceSwipeSpeed = Double(KeyboardLayoutPreference.backspaceSwipeSpeed)
  @State private var swipeSymbols = KeyboardLayoutPreference.swipeSymbols
  @State private var swipeSymbolsDirection = KeyboardLayoutPreference.swipeSymbolsDirection
  @State private var letterCornerHints = KeyboardLayoutPreference.letterCornerHints
  /// 「显示下滑动作提示」：字母键底部用短名标出这个键下滑做什么，与「显示字母键角标」一样只存本机。
  @State private var letterSwipeHint = KeyboardLayoutPreference.letterSwipeHint
  /// 「长按弹出选项」：26 键字母键按住半秒列出这个键能输入的字符；关掉后长按直接输入角标。
  @State private var letterHold = LetterHoldPreference.enabled
  /// 九键 flick 的共享判定阈值，三端使用同一范围和默认值。
  @State private var nineKeyFlickThreshold = KeyboardLayoutPreference.nineKeyFlickThreshold
  @State private var spaceVoice = KeyboardLayoutPreference.spaceVoice
  /// 「空格弧滑扇形菜单」：关掉后空格上滑回到「底行按键滑动」里的配置。本机开关，存 App Group。
  @State private var spaceArcFanEnabled = SpaceArcFanPreference.isEnabled
  @State private var quickSymbols = KeyboardLayoutPreference.quickPunctuationSymbols.joined()
  /// 「返回主键盘符号」：在符号页写出这些符号后回到字母键盘；空列表就是关闭。
  @State private var returnSymbols = KeyboardLayoutPreference.returnToLettersSymbols.joined()
  @State private var tabOpensCandidates = true
  @State private var shuangpinKeyHints = KeyboardLayoutPreference.shuangpinKeyHints
  @State private var quanpinShift = KeyboardLayoutPreference.quanpinShift
  @State private var preciseNineKey = false
  @State private var doubleSpacePeriod = false
  /// 「按键布局」里的顶部数字行决定手机键盘有几排，高度百分比按它算（`heightPercent`）。
  @State private var keyLayoutStyle = TouchKeyLayoutStyle.mirrored
  @State private var dragBase: (height: Double, keySpacing: Double, rowSpacing: Double)?
  @State private var dragAxis: Axis?
  @State private var saveFailed = false
  /// 点预览图字母键后要编辑上下滑动作的字母；非 nil 时弹出设置 Sheet。
  @State private var editingLetter: LetterSwipeSheetTarget? = nil
  /// 正在编辑上下滑的底行按键；关闭时刷新那一组的摘要。
  @State private var editingBottomKey: BottomKeySwipeKey? = nil
  /// 底行按键配置改过就加一，摘要跟着重算（值读自 UserDefaults，SwiftUI 不会自己发现变化）。
  @State private var bottomSwipeRevision = 0
  @AppStorage(KeyboardFeedbackPreference.soundKey, store: KeyboardFeedbackPreference.defaults)
  private var soundEnabled = true
  @AppStorage(KeyboardFeedbackPreference.hapticsKey, store: KeyboardFeedbackPreference.defaults)
  private var hapticsEnabled = false
  @AppStorage(KeyboardFeedbackPreference.strengthKey, store: KeyboardFeedbackPreference.defaults)
  private var hapticStrength = KeyboardHapticStrength.medium.rawValue
  @State private var previewFeedback: UIImpactFeedbackGenerator?
  /// 选中的按键音包，取自共享文档。
  @State private var keySoundPack = KeySoundPackPolicy.defaultPack
  /// 本机能播的按键音包；目录还没读出来时为 nil。
  @State private var keySoundPacks: [KeySoundPackPolicy.Pack]?
  @State private var keySoundSaveFailed = false

  private enum Axis { case vertical, horizontal }
  /// 一次保存只写用户刚动的那一项，见 `save(_:)`。
  private enum Field { case height, keySpacing, rowSpacing }
  private static let spacingDragScale: Double = 18
  private static let preciseNineKeyKey = "touch_nine_key_precise"

  var body: some View {
    VStack(spacing: 0) {
      preview
      ScrollView {
        VStack(spacing: 28) {
          layoutGroup
          quickSymbolsGroup
          symbolReturnGroup
          feedbackGroup
          gestureGroup
          bottomSwipeGroup
          if UIDevice.current.userInterfaceIdiom == .pad { tabletGroup }
          resetGroup
          moreGroup
        }
        .padding(.horizontal, 16)
        .padding(.top, 8)
        .padding(.bottom, 32)
      }
    }
    .designCanvasBackground()
    .tint(MetasequoiaTheme.accent)
    .navigationTitle("键盘").navigationBarTitleDisplayMode(.inline)
    // 这一页停在后台时，用户可能在键盘里改了高度或间距；回到前台重新读一遍文档，页面上才不会留着旧值。
    .reloadOnAppearAndActive(readPreferences)
    // 目录要读每个包的清单，放到主线程之外；页面消失时任务随之取消。
    .task { keySoundPacks = await Task.detached(priority: .userInitiated) { Self.installedKeySoundPacks() }.value }
    // 点预览图字母键 → 底部弹出该键的上滑/下滑设置；关闭时重算徽标，预览图立即反映刚才改的动作。
    .sheet(item: $editingLetter, onDismiss: refreshLetterSwipeBadges) { target in
      LetterSwipeKeyEditorSheet(letter: target.letter)
    }
    .sheet(item: $editingBottomKey, onDismiss: { bottomSwipeRevision &+= 1 }) { key in
      BottomKeySwipeEditorSheet(key: key)
    }
  }

  // MARK: - 预览

  private var nineKey: Bool { scheme.isMandarinNineKey }
  private var letterGrid: LetterKeyGrid? {
    LetterKeyGrid.of(scheme, shuangpinLayout: shuangpinLayout, wubiLayout: wubiLayout)
  }
  /// 键盘上有没有 iPad 的数字行：九键、14 键和 18 键都不画它。
  private var drawsNumberRow: Bool { !nineKey && letterGrid == nil }
  /// 手机键盘上有没有「按键布局」的顶部数字行：26 键、14 键和 18 键画，九键、笔画、手写、假名和大千不画。
  private var drawsPhoneNumberRow: Bool {
    keyLayoutStyle.numberRow && !nineKey && scheme != .japaneseNineKey && scheme != .handwriting
      && !scheme.isStroke && !scheme.isZhuyin
  }
  /// 预览画的键面：用户当前的中文键盘属于哪一类（`KeyboardPreviewFace`），九键一族连同笔画都画九宫格外框，与键盘和 Android、鸿蒙的「键盘」页一致。
  private var previewFace: KeyboardPreviewFace {
    KeyboardPreviewFace(scheme, shuangpinLayout: shuangpinLayout, wubiLayout: wubiLayout,
                        nineKeyZero: previewNineKeyZero)
  }
  /// 预览按的「按键布局」：当前方案读样式时（`KeyboardPreviewFace.styled`）用用户在这一类里选的样式，笔画因此和拼音九键一样画九键样式（含右侧大回车）；日文罗马字、韩文等不读这几项样式的方案画标准底行，「符」与「123」互换照旧，与键盘一致；顶部数字行只在键盘上真会画时画（`drawsPhoneNumberRow`）。
  private var previewKeyLayout: TouchKeyLayoutStyle {
    var style = previewFace.styled ? keyLayoutStyle : TouchKeyLayoutStyle(symbolFirst: keyLayoutStyle.symbolFirst)
    style.numberRow = drawsPhoneNumberRow
    return style
  }

  private var preview: some View {
    let face = previewFace
    return VStack(spacing: 6) {
      grip
      KeyboardSkinPreview(
        skin: skin, nineKey: face.nineKey, letterGrid: face.letterGrid,
        layout: KeyboardGeometry(keySpacing: keySpacing, rowSpacing: rowSpacing, showsBottomLanguage: !hideLanguageKey,
                                 hidesPunctuation: KeyboardLayoutPreference.hidePunctuationKey,
                                 hidesSymbol: KeyboardLayoutPreference.hideSymbolKey),
        heightAdjustment: height, keyLayout: previewKeyLayout, nineKeyZero: face.nineKeyZero,
        letterBadges: letterSwipeBadges, onLetterTap: letterSwipeEditable ? { editingLetter = LetterSwipeSheetTarget(letter: $0) } : nil,
        onBottomKeyTap: { slot in
          // 点预览图里的空格、中/英、符、表情、回车、逗号、句号，直接打开这个键的上滑/下滑设置；
          // 123、地球和 0 不是可配的底行键（切层、切输入法、数字），点了什么也不做。
          if let key = bottomSwipeKey(for: slot) { editingBottomKey = key }
        }
      )
      .gesture(spacingDrag)
      .accessibilityIdentifier("keyboardLayoutPreview")
      Text(dragHint).font(.caption2).foregroundStyle(MetasequoiaTheme.sub)
    }
    .padding(.horizontal, 16).padding(.top, 6).padding(.bottom, 8)
  }

  /// 预览图底行槽位 → 可配的底行按键。123、地球和 0 没有上下滑设置，返回 nil。
  private func bottomSwipeKey(for slot: TouchBottomRowLayout.Slot) -> BottomKeySwipeKey? {
    switch slot {
    case .space: return .space
    case .language: return .language
    case .symbols: return .symbols
    case .emoji: return .emoji
    case .returnKey: return .enter
    case .comma: return .punctuation
    case .period: return .period
    case .layer, .globe, .zero: return nil
    }
  }

  /// 能点预览图的字母键进编辑页：停在 26 键，且滑动或长按选项至少一个开着——
  /// 滑动总开关关掉但长按选项开着时也要能点，否则逐键长按清单就没有入口。
  private var letterSwipeEditable: Bool { (swipeSymbols || letterHold) && letterGrid == nil && !nineKey }

  /// 每个被单独改过上下滑动作的字母键 → 徽标文本；没改过的键不标，预览图保持干净。
  /// 徽标只写动作短名（如「粘贴」），不带「下滑·」前缀；角标动作用真实符号代替。
  /// 存成 `@State` 而不是计算属性：值读自 UserDefaults，SwiftUI 不会因它变化重渲染，得在改完动作后（Sheet 关闭）手动重算一次。
  @State private var letterSwipeBadges: [String: String] = [:]

  /// 重读所有字母键的上下滑动作，重算预览图徽标。
  private func refreshLetterSwipeBadges() {
    var badges: [String: String] = [:]
    for letter in LetterSwipePreference.letters {
      let up = LetterSwipePreference.stored(letter: letter, direction: .up)
      let down = LetterSwipePreference.stored(letter: letter, direction: .down)
      // 上下滑都可能配；有多个时用空格隔开，先上后下。
      var parts: [String] = []
      if let up { parts.append(badgeAction(up, letter: letter)) }
      if let down { parts.append(badgeAction(down, letter: letter)) }
      if !parts.isEmpty { badges[letter] = parts.joined(separator: " ") }
    }
    letterSwipeBadges = badges
  }

  /// 徽标里的动作短名：角标动作直接写符号，其余写动作短名（如「复制」）；自定义文本直接写文本内容本身（用户常用它上屏符号），不写「文本」。
  private func badgeAction(_ binding: LetterSwipeBinding, letter: String) -> String {
    if binding.action == .text, !binding.trimmedText.isEmpty {
      return binding.trimmedText
    }
    return binding.action.shortTitle(symbol: LetterHintSymbols.hint(for: letter))
  }

  private var grip: some View {
    Capsule()
      .fill(MetasequoiaTheme.accent.opacity(0.35))
      .frame(width: 44, height: 5)
      .frame(maxWidth: .infinity)
      .frame(height: 26)
      .contentShape(Rectangle())
      .gesture(heightDrag)
      .accessibilityIdentifier("keyboardHeightGrip")
      .accessibilityLabel("键盘高度")
      .accessibilityValue(heightPercent(height))
      .accessibilityAdjustableAction { direction in
        height = SharedNumber.clamped(height + (direction == .increment ? 2 : -2), to: KeyboardLayoutPreference.heightAdjustmentRange)
        save(.height)
      }
  }

  private var dragHint: String {
    switch dragAxis {
    case .vertical: return "行间距 \(String(format: "%.1f", rowSpacing))"
    case .horizontal: return "按键间距 \(String(format: "%.1f", keySpacing))"
    case nil: return "拖上面的把手改高度，在键盘上左右拖改键距、上下拖改行间距"
    }
  }

  private var heightDrag: some Gesture {
    DragGesture(minimumDistance: 1)
      .onChanged { value in
        let base = dragBase ?? snapshot()
        if dragBase == nil { dragBase = base }
        height = SharedNumber.clamped(base.height - Double(value.translation.height), to: KeyboardLayoutPreference.heightAdjustmentRange)
      }
      .onEnded { _ in
        dragBase = nil
        save(.height)
      }
  }

  private var spacingDrag: some Gesture {
    DragGesture(minimumDistance: 4)
      .onChanged { value in
        let base = dragBase ?? snapshot()
        if dragBase == nil { dragBase = base }
        let axis = dragAxis
          ?? (abs(value.translation.height) >= abs(value.translation.width) ? .vertical : .horizontal)
        dragAxis = axis
        switch axis {
        case .vertical:
          rowSpacing = KeyboardGeometry.clamped(base.rowSpacing + Double(value.translation.height) / Self.spacingDragScale, 4, 10)
        case .horizontal:
          keySpacing = KeyboardGeometry.clamped(base.keySpacing + Double(value.translation.width) / Self.spacingDragScale, 3, 6)
        }
      }
      .onEnded { _ in
        let axis = dragAxis
        dragBase = nil
        dragAxis = nil
        switch axis {
        case .vertical: save(.rowSpacing)
        case .horizontal: save(.keySpacing)
        case nil: break
        }
      }
  }

  private func snapshot() -> (height: Double, keySpacing: Double, rowSpacing: Double) {
    (height, keySpacing, rowSpacing)
  }

  // MARK: - 分组

  private var layoutGroup: some View {
    DesignGroup(title: "布局", footer: saveFailed ? SettingsSaveFailure.message : nil) {
      chineseKeyboardRow
      if scheme.shuangpinProfile != nil {
        DesignDivider()
        DesignSelectRow(
          title: "双拼键盘",
          info: "当前双拼方案使用的字母键布局",
          options: TouchShuangpinLayoutPreference.Layout.allCases.map {
            DesignOption(title: $0.title, value: $0, identifier: "shuangpinKeyboard\($0.rawValue)")
          },
          selection: Binding(get: { shuangpinLayout }, set: { _ in }),
          sheetTitle: "双拼键盘", identifier: "shuangpinKeyboardPicker",
          onSelect: selectShuangpinLayout)
      }
      if scheme == .wubi {
        DesignDivider()
        DesignSelectRow(
          title: "五笔键盘",
          info: "五笔使用的字母键布局，86、98 和新世纪五笔共用",
          options: TouchWubiLayoutPreference.Layout.allCases.map {
            DesignOption(title: $0.title, value: $0, identifier: "wubiKeyboard\($0.rawValue)")
          },
          selection: Binding(get: { wubiLayout }, set: { _ in }),
          sheetTitle: "五笔键盘", identifier: "wubiKeyboardPicker",
          onSelect: selectWubiLayout)
      }
      // 本版本一组都不提供时（`TouchKeyLayoutOffering.offersAnyGroup`）不列这一行，免得点进去是空页。
      if TouchKeyLayoutOffering.edition.offersAnyGroup {
        DesignDivider()
        NavigationLink(destination: KeyboardKeyLayoutSettingsView()) {
          DesignNavRowLabel(title: "按键布局", info: TouchKeyLayoutOffering.entrySubtitle)
        }
        .buttonStyle(PressFillButtonStyle())
        .accessibilityIdentifier("keyLayoutSettingsLink")
      }
      if Self.offersNineKeyFlick {
        DesignDivider()
        DesignToggleRow(title: "九键精确拼写",
                        info: "全拼九键左列只显示已输入的拼写和首键字母；点字母锁定一键，精确读法排在尾段补全之前。",
                        isOn: Binding(get: { preciseNineKey }, set: { savePreciseNineKey($0) }))
          .accessibilityIdentifier("appPreciseNineKeyToggle")
      }
      DesignDivider()
      // 只有双拼方案和粤语双拼的 26 键画键位提示；本版本两者都没有时不列这一行。
      if ChineseInputScheme.shuangpin.isOfferedByEdition || ChineseInputScheme.cantoneseShuangpin.isOfferedByEdition {
        DesignToggleRow(
          title: "双拼键位提示", info: "双拼方案和粤语双拼的 26 键键盘在字母键底部显示这个键代表的声母和韵母；关闭后键面只留字母",
          isOn: Binding(get: { shuangpinKeyHints }, set: { saveShuangpinKeyHints($0) }))
        .accessibilityIdentifier("appShuangpinKeyHintsToggle")
        DesignDivider()
      }
      DesignToggleRow(title: "组字时保留 Shift", info: "全拼 26 键组字时左下角保留 ⇧，点一下再输字母即辅助码；默认开启，关闭后这一键改为「分词」，用来断开音节",
                      isOn: Binding(get: { quanpinShift }, set: { saveQuanpinShift($0) }))
        .accessibilityIdentifier("appQuanpinShiftToggle")
      // iPhone 横屏的分离式键盘只在 iPhone 上列出；iPad 的开关在「iPad」一组。
      if UIDevice.current.userInterfaceIdiom == .phone {
        DesignToggleRow(title: Self.splitKeyboardTitle, info: Self.phoneSplitKeyboardSubtitle,
                        isOn: Binding(get: { phoneSplit }, set: { enabled in
                          phoneSplit = enabled
                          KeyboardLayoutPreference.phoneLandscapeSplit = enabled
                        }))
          .accessibilityIdentifier("appPhoneSplitSwitch")
        DesignDivider()
        splitLettersRow(enabled: phoneSplit)
      }
      DesignDivider()
      sliderRow("键盘高度", value: $height, range: KeyboardLayoutPreference.heightAdjustmentRange, identifier: "appKeyboardHeightSlider",
                field: .height, format: heightPercent)
      DesignDivider()
      sliderRow("按键间距", value: $keySpacing, range: 3...6, identifier: "appKeySpacingSlider", field: .keySpacing)
      DesignDivider()
      sliderRow("行间距", value: $rowSpacing, range: 4...10, identifier: "appRowSpacingSlider", field: .rowSpacing)
    }
  }

  /// 在当前方案所属的一组触屏方案之间切换：全拼在 26 键、18 键、14 键、9 键中选一种，日语是 26 键和 9 键。双拼和五笔的布局独立保存，手写等只有一种排列，因此这些方案没有这一组；在那里提供全拼会悄悄把小鹤用户切到全拼，所以这一行只显示方案名。
  @ViewBuilder
  private var chineseKeyboardRow: some View {
    if let layouts = Self.layoutChoices(scheme), layouts.count > 1 {
      DesignSelectRow(
        title: "中文键盘",
        options: layouts.map { DesignOption(title: $0.title, value: $0.scheme, identifier: $0.identifier) },
        selection: Binding(get: { scheme }, set: { _ in }),
        sheetTitle: "中文键盘", identifier: "chineseKeyboardPicker",
        onSelect: selectScheme)
    } else {
      HStack(spacing: 12) {
        VStack(alignment: .leading, spacing: 2) {
          Text("中文键盘").font(.system(size: 17)).foregroundStyle(.primary)
          Text(scheme.shuangpinProfile != nil ? "下方可选择双拼的 26 键、14 键或 18 键布局"
            : scheme == .wubi ? "下方可选择五笔的 26 键或 14 键布局"
            : Self.layoutChoices(scheme) == nil ? "当前方案只有一种键盘，在「输入」里换方案" : "本版本只有一种键盘")
            .designSubtext()
            .fixedSize(horizontal: false, vertical: true)
        }
        Spacer(minLength: 8)
        Text(scheme.title).font(.system(size: 16)).foregroundStyle(MetasequoiaTheme.sub).lineLimit(1)
      }
      .padding(.vertical, 8)
      .padding(.horizontal, 20)
      .frame(maxWidth: .infinity, minHeight: 52, alignment: .leading)
      .accessibilityElement(children: .combine)
      .accessibilityIdentifier("chineseKeyboardPicker")
    }
  }

  private var feedbackInfo: String {
    let sound = "按键音需要在系统设置里为水杉输入法打开“允许完全访问”。所选音效由水杉输入法自己播放，跟随静音模式和媒体音量，与正在播放的音乐混音，不受“声音与触感 › 键盘反馈 › 声音”影响；音效还没准备好时用系统按键声。"
    return KeyboardFeedbackPreference.hapticsAvailable ? sound + "振动效果取决于设备与系统支持。" : sound
  }

  private var feedbackGroup: some View {
    DesignGroup(title: "按键反馈", info: feedbackInfo,
                footer: keySoundSaveFailed ? SettingsSaveFailure.message : nil) {
      DesignToggleRow(title: "按键音", isOn: $soundEnabled.markingSettingsChange())
        .accessibilityIdentifier("keyboardSoundToggle")
      DesignDivider()
      DesignSelectRow(
        title: "音效",
        options: keySoundPackOptions,
        selection: Binding(get: { keySoundPack }, set: { _ in }),
        sheetTitle: "按键音效", sheetMessage: "选中后试听一下", identifier: "keyboardSoundPackPicker",
        onSelect: selectKeySoundPack)
      .disabled(!soundEnabled)
      .opacity(soundEnabled ? 1 : 0.45)
      if KeyboardFeedbackPreference.hapticsAvailable {
        DesignDivider()
        DesignToggleRow(title: "按键振动", isOn: $hapticsEnabled.markingSettingsChange())
          .accessibilityIdentifier("keyboardHapticsToggle")
          .onChange(of: hapticsEnabled) { _, enabled in if enabled { previewHaptics() } }
        if hapticsEnabled {
          DesignDivider()
          DesignSelectRow(
            title: "振动强度",
            options: KeyboardHapticStrength.allCases.map { DesignOption(title: $0.title, value: $0.rawValue) },
            selection: $hapticStrength.markingSettingsChange(), sheetTitle: "振动强度", identifier: "keyboardHapticStrengthPicker",
            onSelect: { _ in previewHaptics() })
          DesignDivider()
          DesignInlineButtonRow(title: "振动预览", buttonTitle: "试一下振动", identifier: "previewKeyboardHaptics",
                                action: previewHaptics)
        }
      }
    }
  }

  private var quickSymbolsGroup: some View {
    DesignGroup(title: "快捷符号", info: "修改列表后，手机 26 键轻点输入第一项、长按选择；九键快捷栏按顺序显示。最多 12 个字符，留空恢复默认逗号与句号。") {
      VStack(alignment: .leading, spacing: 8) {
        TextField("，。？！、；：", text: $quickSymbols)
          .textFieldStyle(.roundedBorder)
          .textInputAutocapitalization(.never)
          .autocorrectionDisabled()
          .accessibilityLabel("快捷符号")
          .accessibilityIdentifier("appQuickPunctuationSymbolsField")
        HStack {
          Spacer()
          Button("保存") { saveQuickSymbols() }
            .font(.system(size: 15, weight: .medium))
            .foregroundStyle(MetasequoiaTheme.accent)
            .accessibilityIdentifier("appSaveQuickPunctuationSymbols")
        }
      }
      .padding(.vertical, 8)
      .padding(.horizontal, 20)
    }
  }

  /// 「返回主键盘符号」：在「符」「#+=」等符号页上写出清单里的符号后回到字母键盘。清空保存就是关闭，不会回落成某份默认表。
  private var symbolReturnGroup: some View {
    DesignGroup(title: "返回主键盘符号", info: "在「符」「#+=」等符号键盘上输入下列符号后，自动回到中文字母键盘。最多 12 个字符，留空关闭。") {
      VStack(alignment: .leading, spacing: 8) {
        TextField("，。？！、；：", text: $returnSymbols)
          .textFieldStyle(.roundedBorder)
          .textInputAutocapitalization(.never)
          .autocorrectionDisabled()
          .accessibilityLabel("返回主键盘符号")
          .accessibilityIdentifier("appReturnToLettersSymbolsField")
        HStack {
          Spacer()
          Button("保存") { saveReturnSymbols() }
            .font(.system(size: 15, weight: .medium))
            .foregroundStyle(MetasequoiaTheme.accent)
            .accessibilityIdentifier("appSaveReturnToLettersSymbols")
        }
      }
      .padding(.vertical, 8)
      .padding(.horizontal, 20)
    }
  }

  private var gestureGroup: some View {
    DesignGroup(title: "手势", info: "滑行输入在全拼、普通话双拼和粤语双拼的 26 键字母层生效，轻点照常输入单个字母。") {
      DesignToggleRow(title: "滑动输入符号", info: "总开关：开启后字母键按「滑动方向」和下面的每键设置执行上滑、下滑动作（默认出角标）；关闭后字母键不响应上下滑，长按仍输入角标",
                      isOn: Binding(get: { swipeSymbols }, set: { enabled in
                        swipeSymbols = enabled
                        KeyboardLayoutPreference.swipeSymbols = enabled
                      }))
      .accessibilityIdentifier("appSwipeSymbolsSwitch")
      DesignDivider()
      DesignSelectRow(title: "滑动方向",
                      info: "没单独设置动作的键，沿这里的方向出角标。点上方预览图里的字母键，可以给那个键的上滑、下滑各设一个动作；没单独设的方向按这里出角标",
                      enabled: swipeSymbols,
                      options: [DesignOption(title: "上滑", value: KeyboardLayoutPreference.SwipeDirection.up, identifier: "appSwipeSymbolsUp"),
                                DesignOption(title: "下滑", value: KeyboardLayoutPreference.SwipeDirection.down, identifier: "appSwipeSymbolsDown"),
                                DesignOption(title: "上滑+下滑", value: KeyboardLayoutPreference.SwipeDirection.both, identifier: "appSwipeSymbolsBoth")],
                      selection: Binding(get: { swipeSymbolsDirection }, set: { direction in
                        swipeSymbolsDirection = direction
                        KeyboardLayoutPreference.swipeSymbolsDirection = direction
                      }),
                      sheetTitle: "滑动方向", identifier: "appSwipeSymbolsDirection")
      DesignDivider()
      // 只管画不画，不跟着「滑动输入符号」置灰：关掉滑动后长按仍输入角标，键面上的角标仍有用（#10587）。
      DesignToggleRow(title: "显示字母键角标", info: "26 键字母键右上角显示长按或滑动输入的符号；关闭后只是不显示，长按和滑动照样输入",
                      isOn: Binding(get: { letterCornerHints }, set: { enabled in
                        letterCornerHints = enabled
                        KeyboardLayoutPreference.letterCornerHints = enabled
                      }))
      .accessibilityIdentifier("appLetterCornerHintsSwitch")
      DesignDivider()
      // 长按选项与滑动是两个手势，互不依赖：关掉「滑动输入符号」后长按照样能用。
      DesignToggleRow(title: "长按弹出选项",
                      info: "按住 26 键字母键半秒，弹出这个键能输入的字符：角标、大小写、音调和上下标，点一项上屏。点上方预览图里的字母键可以逐键设置；关掉后长按直接输入角标。组字中长按仍输入字母",
                      isOn: Binding(get: { letterHold }, set: { enabled in
                        letterHold = enabled
                        LetterHoldPreference.enabled = enabled
                      }))
      .accessibilityIdentifier("appLetterHoldOptionsSwitch")
      DesignDivider()
      // 与「显示字母键角标」一样只管画：下滑仍按每键配置执行，关掉只是不提示；下滑不生效时（总开关关着）这一行也没有意义。
      DesignToggleRow(title: "显示下滑动作提示",
                      info: "26 键字母键底部用短名标出这个键下滑会做什么，例如复制、123、左移；下滑是角标或不接时不显示。双拼键位提示占同一行，开着它时以双拼提示为准",
                      enabled: swipeSymbols,
                      isOn: Binding(get: { letterSwipeHint }, set: { enabled in
                        letterSwipeHint = enabled
                        KeyboardLayoutPreference.letterSwipeHint = enabled
                      }))
      .accessibilityIdentifier("appLetterSwipeHintSwitch")
      DesignDivider()
      // 九键 flick 只在拼音九键版本显示；数字改由长按输入，阈值随共享偏好同步到三端。
      if Self.offersNineKeyFlick {
        InlineSliderRow(title: "九键 flick 阈值", value: $nineKeyFlickThreshold,
                        range: KeyboardLayoutPreference.nineKeyFlickThresholdRange,
                        identifier: "appNineKeyFlickThreshold",
                        format: { "\(Int($0)) pt" },
                        step: KeyboardLayoutPreference.nineKeyFlickThresholdStep,
                        commit: { saveNineKeyFlickThreshold() })
          .accessibilityHint("手指移动超过这个距离才输入上、左或右方向对应的字母；数字请长按输入")
        DesignDivider()
      }
      DesignToggleRow(title: "滑行输入", info: "在字母键上连续滑动输入拼音。键面有分号韵母键时，也可以滑到该键。",
                      isOn: Binding(get: { glideTyping }, set: { enabled in
                        glideTyping = enabled
                        KeyboardLayoutPreference.glideTyping = enabled
                      }))
      .accessibilityIdentifier("appGlideTypingSwitch")
      DesignDivider()
      DesignToggleRow(title: "中英混合滑行", info: "在全拼 26 键上滑行，同时提供中文和英文候选，无需切换中英文。中英文均可连续多笔组字，点击候选、空格或回车选择当前候选；下一笔和语言边界不会自动确认。",
                      enabled: glideTyping,
                      isOn: Binding(get: { bilingualGlide }, set: { enabled in
                        bilingualGlide = enabled
                        KeyboardLayoutPreference.bilingualGlide = enabled
                      }))
        .accessibilityIdentifier("appBilingualGlideSwitch")
      DesignDivider()
      DesignToggleRow(title: "横滑键盘移动光标", info: "无组字时从字符键左右滑动；滑行输入可用时，字母键优先组字",
                      isOn: Binding(get: { cursorSwipe }, set: { enabled in
                        cursorSwipe = enabled
                        KeyboardLayoutPreference.cursorSwipe = enabled
                      }))
      .accessibilityIdentifier("appCursorSwipeSwitch")
      DesignDivider()
      // 按住 ⌫ 往左滑删除、往右滑恢复；档位越高，滑同样距离删得越多。
      InlineSliderRow(title: "滑动删除速度", value: $backspaceSwipeSpeed,
                      range: Double(KeyboardLayoutPreference.backspaceSwipeSpeedRange.lowerBound)...Double(KeyboardLayoutPreference.backspaceSwipeSpeedRange.upperBound),
                      identifier: "appBackspaceSwipeSpeed",
                      format: { "\(Int($0)) 档" },
                      step: 1,
                      commit: { KeyboardLayoutPreference.backspaceSwipeSpeed = Int(backspaceSwipeSpeed.rounded()) })
        .accessibilityHint("按住删除键往左滑删除，不松手往右滑恢复；档位越高，滑同样的距离删得越多")
      DesignDivider()
      DesignToggleRow(title: "长按空格语音输入",
                      info: "开启时长按打开语音；关闭后长按并左右移动可定位光标",
                      isOn: Binding(get: { spaceVoice }, set: { enabled in
                        spaceVoice = enabled
                        KeyboardLayoutPreference.spaceVoice = enabled
                      }))
      .accessibilityIdentifier("appSpaceVoiceSwitch")
      DesignDivider()
      DesignToggleRow(title: "双击空格输入句号",
                      info: "连续轻点两次空格插入中文句号或英文句号加空格。上屏后联想出现时，空格先收起联想并输入空格。",
                      isOn: Binding(get: { doubleSpacePeriod }, set: { enabled in
                        saveFailed = !MetasequoiaInputSessionBridge.updateSharedPreferences {
                          $0["touch_space_double_tap_period"] = enabled
                        }
                        if !saveFailed { doubleSpacePeriod = enabled }
                      }))
      .accessibilityIdentifier("appDoubleSpacePeriodSwitch")
      DesignDivider()
      // 扇形菜单是空格上滑的行为，给它一个本机开关：关掉后上滑回到「底行按键滑动」里的配置。
      DesignToggleRow(title: "空格弧滑扇形菜单",
                      info: "按住空格向上弧滑，弹出两层五格菜单，松手落在哪一格就执行哪一格；关掉后空格上滑回到「底行按键滑动」里的设置",
                      isOn: Binding(get: { spaceArcFanEnabled }, set: { enabled in
                        spaceArcFanEnabled = enabled
                        SpaceArcFanPreference.isEnabled = enabled
                      }))
      .accessibilityIdentifier("appSpaceArcFanSwitch")
      DesignDivider()
      NavigationLink(destination: SpaceArcFanSettingsView()) {
        DesignNavRowLabel(title: "扇形菜单", info: "空格弧滑菜单的动作和背景透明度",
                          value: spaceArcFanEnabled ? nil : "已关闭")
      }
      .buttonStyle(PressFillButtonStyle())
      .accessibilityIdentifier("spaceArcFanSettingsLink")
    }
  }

  /// 底行按键的上下滑：与字母键同一套判定，但默认几乎都是「无」；空格上滑上屏译文、回车上滑换行、删除键下滑撤销。
  /// 123 / ABC、地球键不在这组；⌫ 的上滑清空、横滑删除仍走它自己的手势，这里只设下滑（见 `BottomKeySwipeKey` 的说明）。
  private var bottomSwipeGroup: some View {
    DesignGroup(title: "底行按键滑动",
                info: "空格、中/英、符、表情、回车、底行标点键和删除键可以各设上滑、下滑一个动作；删除键下滑默认是撤销，它的上滑清空、横滑删除仍在键上。123 上滑打开 #+=，不在这里设置。") {
      ForEach(Array(BottomKeySwipeKey.allCases.enumerated()), id: \.element) { pair in
        if pair.offset > 0 { DesignDivider() }
        Button { editingBottomKey = pair.element } label: {
          DesignNavRowLabel(title: pair.element.title, value: bottomSwipeSummary(pair.element))
        }
        .buttonStyle(PressFillButtonStyle())
        .accessibilityIdentifier("bottomSwipeKey_\(pair.element.rawValue)")
      }
    }
  }

  /// 一行里的摘要：先上滑后下滑，动作写短名（「译文」「粘贴」「123」），自定义文本直接写文本。
  /// 删除键的上滑是键上自带的清空，不在表里配置，摘要照实写。
  private func bottomSwipeSummary(_ key: BottomKeySwipeKey) -> String {
    _ = bottomSwipeRevision
    func face(_ direction: KeyboardLayoutPreference.SwipeDirection) -> String {
      let binding = BottomKeySwipePreference.binding(key: key, direction: direction)
      guard binding.isActive else { return "无" }
      if binding.action == .text { return binding.trimmedText }
      return binding.action.shortTitle()
    }
    if key == .backspace { return "上滑 清空 · 下滑 \(face(.down))" }
    return "上滑 \(face(.up)) · 下滑 \(face(.down))"
  }

  private var tabletGroup: some View {
    DesignGroup(title: "iPad", info: "全尺寸键盘在字母上方多一排数字、Q 左边多一个 Tab 键。组字时数字键选候选，Tab 打开全部候选（桌面端的 Tab 翻页）；没有组字时照常输入。浮动键盘和分屏的窄窗口用 iPhone 布局，不显示这两样。\n\n分离式键盘只在横屏时生效：字母、数字行和 123 符号页从中间分成左右两半，中间留空，方便双手握持时用拇指打字；九键、14 键、笔画、手写和注音不分。竖屏、浮动键盘和窄窗口照常显示整块键盘。\n\n功能面板的单手模式在 iPad 全宽键盘上把按键缩到手机大小、贴到一侧；分离式键盘画着时单手模式让位。\n\n外接实体键盘（妙控键盘、蓝牙键盘）时，iOS 不会把实体按键交给任何第三方键盘，实体键盘打出的是系统输入法的结果。要用水杉的拼音、候选和皮肤，请在屏幕键盘上输入。") {
      DesignToggleRow(title: "数字行与 Tab 键", isOn: Binding(get: { tabletFullKeys }, set: { enabled in
        tabletFullKeys = enabled
        KeyboardLayoutPreference.tabletFullKeys = enabled
      }))
      .accessibilityIdentifier("appTabletFullKeysSwitch")
      if tabletFullKeys {
        DesignDivider()
        DesignToggleRow(title: "组字时 Tab 打开全部候选", isOn: Binding(get: { tabOpensCandidates }, set: { saveTab($0) }))
          .accessibilityIdentifier("appTabletTabCandidatesSwitch")
      }
      DesignDivider()
      DesignToggleRow(title: Self.splitKeyboardTitle, isOn: Binding(get: { tabletSplit }, set: { enabled in
        tabletSplit = enabled
        KeyboardLayoutPreference.tabletSplit = enabled
      }))
      .accessibilityIdentifier("appTabletSplitSwitch")
      DesignDivider()
      splitLettersRow(enabled: tabletSplit)
      DesignDivider()
      DesignToggleRow(title: TouchOneHandedSidePanelPreference.title, info: TouchOneHandedSidePanelPreference.subtitle,
                      isOn: Binding(get: { oneHandSidePad }, set: { saveOneHandSidePad($0) }))
        .accessibilityIdentifier("appOneHandSidePadSwitch")
    }
  }

  private func splitLettersRow(enabled: Bool) -> some View {
    DesignToggleRow(title: "右侧重复 G 和 V",
                    info: "横屏分离时可以用右手按 G 和 V",
                    enabled: enabled, isOn: Binding(get: { splitLetterDuplicates }, set: { value in
                      saveFailed = !KeyboardLayoutPreference.saveSplitLetterDuplicates(value)
                      splitLetterDuplicates = KeyboardLayoutPreference.splitLetterDuplicates
                    }))
      .accessibilityIdentifier("appSplitLetterDuplicatesSwitch")
  }

  /// 「分离式键盘」的标题，与 Android 和鸿蒙的设置页相同（`touch-split-keyboard-rows.tsx`）。
  static let splitKeyboardTitle = "分离式键盘"
  /// iPhone 那一行的说明：后一句与 Android、鸿蒙的说明相同，前面写 iPhone 自己的生效条件。
  static let phoneSplitKeyboardSubtitle = "仅在 iPhone 横屏时生效：26 键和韩文键盘分成左右两半，方便双手握持时用拇指输入"

  /// 打开写 `number_pad`，关掉写 `off`（client-core 存成缺键）；文档没接受时页面回到文档里的值，并在「布局」一组下面提示没保存上。「恢复默认」不动它：它不是这一页的间距或高度。
  private func saveOneHandSidePad(_ enabled: Bool) {
    saveFailed = !TouchOneHandedSidePanelPreference.save(enabled ? .numberPad : .off)
    oneHandSidePad = saveFailed ? TouchOneHandedSidePanelPreference.load() == .numberPad : enabled
  }

  private var resetGroup: some View {
    DesignGroup(footer: "把这一页的间距、高度、中/英键、快捷符号、返回主键盘符号和分离式键盘恢复成默认值。") {
      Button {
        saveFailed = !KeyboardLayoutPreference.resetGeometry()
        readPreferences()
      } label: {
        Text("恢复默认").font(.system(size: 17)).foregroundStyle(MetasequoiaTheme.danger)
          .padding(.vertical, 8)
          .padding(.horizontal, 20)
          .frame(maxWidth: .infinity, minHeight: 52, alignment: .leading)
          .contentShape(Rectangle())
      }
      .buttonStyle(PressFillButtonStyle())
      .accessibilityIdentifier("appResetKeyboardSettings")
    }
  }

  private var moreGroup: some View {
    DesignGroup(title: "更多") {
      NavigationLink(destination: CandidateOptionsSettingsView()) {
        DesignNavRowLabel(title: "候选栏", info: "字号、字体、预编辑和候选内容")
      }
      .buttonStyle(PressFillButtonStyle())
      .accessibilityIdentifier("candidateOptionsSettingsLink")
      DesignDivider()
      NavigationLink(destination: KeyboardToolbarSettingsView()) {
        DesignNavRowLabel(title: "键盘工具栏", info: "键盘顶部显示哪些按钮")
      }
      .buttonStyle(PressFillButtonStyle())
      .accessibilityIdentifier("keyboardToolbarSettingsLink")
      DesignDivider()
      NavigationLink(destination: ServiceSettingsView(kind: .ai)) {
        DesignNavRowLabel(title: "AI 润色与回复", info: "端点、模型、凭据和提示词")
      }
      .buttonStyle(PressFillButtonStyle())
      .accessibilityIdentifier("aiSettingsLink")
    }
  }

  // MARK: - 行

  /// 设计稿的行内滑块行（110pt 轨道，regular 宽度下 160pt，外加 46pt 数值列）。松开滑块后才写入：滑块每帧都会回报，而每次写入都要拿共享文档的锁。
  private func sliderRow(
    _ title: String,
    value: Binding<Double>,
    range: ClosedRange<Double>,
    identifier: String,
    field: Field,
    format: @escaping (Double) -> String = { String(format: "%.1f", $0) }
  ) -> some View {
    InlineSliderRow(title: title, value: value, range: range, identifier: identifier, format: format) { save(field) }
  }

  // MARK: - 存储

  /// 当前方案所属的一组键盘，只留本版本提供的：全拼按 Android 的顺序有 26 键、18 键、14 键和 9 键，日语有 26 键和 9 键。双拼的 14 键、18 键布局单独由上面的行保存，避免切换方案时丢掉双拼 profile。
  static func layoutChoices(_ scheme: ChineseInputScheme) -> [(title: String, scheme: ChineseInputScheme, identifier: String)]? {
    let choices: [(title: String, scheme: ChineseInputScheme, identifier: String)]
    switch scheme {
    case .quanpin, .eighteenKey, .fourteenKey, .nineKey:
      choices = [("26 键", .quanpin, "chineseKeyboard26Key"), ("18 键", .eighteenKey, "chineseKeyboard18Key"),
                 ("14 键", .fourteenKey, "chineseKeyboard14Key"),
                 ("9 键", .nineKey, "chineseKeyboard9Key")]
    case .japanese, .japaneseNineKey:
      choices = [("26 键", .japanese, "chineseKeyboard26Key"), ("9 键", .japaneseNineKey, "chineseKeyboard9Key")]
    default:
      return nil
    }
    return choices.filter { $0.scheme.isOfferedByEdition }
  }

  /// 把存储的点数调整量换算成键盘自己的键盘高度条在竖屏下显示的百分比：同一个 `KeyboardHeightPercent` 公式，作用于本设备在当前行距下的按键区；数字行与 Tab 键打开且布局带数字行时，按带数字行的全宽 iPad 键盘计算。
  private func heightPercent(_ adjustment: Double) -> String {
    let tablet = UIDevice.current.userInterfaceIdiom == .pad
    let keyBlock = KeyboardHeightPercent.portraitKeyBlockHeight(
      tablet: tablet, numberRow: tablet && tabletFullKeys && drawsNumberRow, rowSpacing: CGFloat(rowSpacing),
      phoneNumberRow: !tablet && drawsPhoneNumberRow)
    return "\(KeyboardHeightPercent.percent(adjustment: CGFloat(adjustment), keyBlock: keyBlock))%"
  }

  /// 选中正在使用的排列不写入任何东西；写入被拒绝时这一行停留在已存储的方案上。
  private func selectScheme(_ next: ChineseInputScheme) {
    guard next != scheme else { return }
    saveFailed = !InputSchemePreference.select(next)
    readPreferences()
  }

  private func selectShuangpinLayout(_ next: TouchShuangpinLayoutPreference.Layout) {
    guard next != shuangpinLayout else { return }
    saveFailed = !TouchShuangpinLayoutPreference.save(next)
    if saveFailed {
      shuangpinLayout = TouchShuangpinLayoutPreference.layout(in: MetasequoiaInputSessionBridge.loadSharedPreferences())
    } else {
      shuangpinLayout = next
    }
  }

  private func selectWubiLayout(_ next: TouchWubiLayoutPreference.Layout) {
    guard next != wubiLayout else { return }
    saveFailed = !TouchWubiLayoutPreference.save(next)
    if saveFailed {
      wubiLayout = TouchWubiLayoutPreference.layout(in: MetasequoiaInputSessionBridge.loadSharedPreferences())
    } else {
      wubiLayout = next
    }
  }

  private func previewHaptics() {
    guard hapticsEnabled else { return }
    let strength = KeyboardHapticStrength(rawValue: hapticStrength) ?? .medium
    let generator = UIImpactFeedbackGenerator(style: strength.style)
    previewFeedback = generator
    strength.impact(generator)
    generator.prepare()
  }

  private var keySoundPackOptions: [DesignOption<String>] {
    guard let keySoundPacks else { return [] }
    return KeySoundPackPolicy.options(keySoundPacks, selected: keySoundPack).map {
      DesignOption(title: $0.name, value: $0.id, identifier: "keyboardSoundPack.\($0.id)")
    }
  }

  /// 写进共享文档的 `plugins.key_sound.pack`，键盘下次出现时换上；写不进去时这一行回到已存的选择。选中的（包括再点一次当前的）都试听一下。
  private func selectKeySoundPack(_ id: String) {
    let saved = MetasequoiaInputSessionBridge.updateSharedPreferences { KeySoundPackPolicy.choose(id, document: &$0) }
    keySoundSaveFailed = !saved
    keySoundPack = saved ? id : KeySoundPackPolicy.selectedPack(in: MetasequoiaInputSessionBridge.loadSharedPreferences())
    if saved { KeySoundPackPreview.play(id) }
  }

  /// 本机的按键音包：随包内置的和装在共享状态目录里的。读每个包的清单，在主线程之外调用。
  nonisolated static func installedKeySoundPacks() -> [KeySoundPackPolicy.Pack] {
    guard case .success(let value) = MetasequoiaInputSessionBridge.plugins(["operation": "catalog"]) else { return [] }
    return KeySoundPackPolicy.packs(inCatalog: value)
  }

  /// The drags and sliders only move the preview while they run; the settled value is saved here, into the shared document the keyboard reloads. A save the document refuses puts the page back to what is stored.
  ///
  /// 只写动过的那一项：页面上其余的值可能已经过时（键盘里刚调过高度，这一页还停在后台），一起写回去就会把键盘里的调整盖掉。
  private func save(_ field: Field) {
    let saved = switch field {
    case .height: KeyboardLayoutPreference.saveGeometry(heightAdjustment: height)
    case .keySpacing: KeyboardLayoutPreference.saveGeometry(keySpacing: keySpacing)
    case .rowSpacing: KeyboardLayoutPreference.saveGeometry(rowSpacing: rowSpacing)
    }
    saveFailed = !saved
    if saveFailed { readPreferences() }
  }

  private func saveShuangpinKeyHints(_ enabled: Bool) {
    saveFailed = !KeyboardLayoutPreference.saveShuangpinKeyHints(enabled)
    shuangpinKeyHints = saveFailed
      ? KeyboardLayoutPreference.sharedShuangpinKeyHints(in: MetasequoiaInputSessionBridge.loadSharedPreferences())
      : enabled
  }

  private func saveQuanpinShift(_ enabled: Bool) {
    saveFailed = !KeyboardLayoutPreference.saveQuanpinShift(enabled)
    quanpinShift = saveFailed
      ? KeyboardLayoutPreference.sharedQuanpinShift(in: MetasequoiaInputSessionBridge.loadSharedPreferences())
      : enabled
  }

  /// 九键 flick 只在本版本提供拼音九键（触屏方案 `nine_key`）时列出。
  static var offersNineKeyFlick: Bool { ChineseInputScheme.nineKey.isOfferedByEdition }

  private func saveNineKeyFlickThreshold() {
    saveFailed = !KeyboardLayoutPreference.saveNineKeyFlickThreshold(nineKeyFlickThreshold)
    if saveFailed { nineKeyFlickThreshold = KeyboardLayoutPreference.nineKeyFlickThreshold }
  }

  private func savePreciseNineKey(_ enabled: Bool) {
    saveFailed = !MetasequoiaInputSessionBridge.updateSharedPreferences {
      $0[Self.preciseNineKeyKey] = enabled
    }
    if !saveFailed { preciseNineKey = enabled }
  }

  private func saveTab(_ enabled: Bool) {
    saveFailed = !KeyboardLayoutPreference.saveTabShowsMoreCandidates(enabled)
    tabOpensCandidates = saveFailed
      ? KeyboardLayoutPreference.tabShowsMoreCandidates(MetasequoiaInputSessionBridge.loadSharedPreferences()) : enabled
  }

  private func saveQuickSymbols() {
    let symbols = KeyboardLayoutPreference.quickPunctuationSymbols(from: quickSymbols)
    guard KeyboardLayoutPreference.saveQuickPunctuationSymbols(symbols) else { saveFailed = true; return }
    quickSymbols = KeyboardLayoutPreference.quickPunctuationSymbols.joined()
  }

  private func saveReturnSymbols() {
    let symbols = KeyboardLayoutPreference.returnToLettersSymbols(from: returnSymbols)
    guard KeyboardLayoutPreference.saveReturnToLettersSymbols(symbols) else { saveFailed = true; return }
    returnSymbols = KeyboardLayoutPreference.returnToLettersSymbols.joined()
  }

  private func readPreferences() {
    let preferences = MetasequoiaInputSessionBridge.loadSharedPreferences()
    // 文档里的选择（取不到时退回 App Group 镜像）就是键盘下次打开时用的方案。
    scheme = InputSchemePreference.current(in: preferences).scheme
    previewNineKeyZero = KeyboardPreviewFace.drawsNineKeyZero(scheme, in: preferences)
    shuangpinLayout = TouchShuangpinLayoutPreference.layout(in: preferences)
    wubiLayout = TouchWubiLayoutPreference.layout(in: preferences)
    keySpacing = KeyboardLayoutPreference.keySpacing
    rowSpacing = KeyboardLayoutPreference.rowSpacing
    height = KeyboardLayoutPreference.heightAdjustment
    skin = KeyboardTheme.reload(preferences)
    hideLanguageKey = KeyboardLayoutPreference.hideLanguageKey
    tabletFullKeys = KeyboardLayoutPreference.tabletFullKeys
    tabletSplit = KeyboardLayoutPreference.tabletSplit
    phoneSplit = KeyboardLayoutPreference.phoneLandscapeSplit
    splitLetterDuplicates = KeyboardLayoutPreference.splitLetterDuplicates
    glideTyping = KeyboardLayoutPreference.glideTyping
    bilingualGlide = KeyboardLayoutPreference.bilingualGlide
    cursorSwipe = KeyboardLayoutPreference.cursorSwipe
    backspaceSwipeSpeed = Double(KeyboardLayoutPreference.backspaceSwipeSpeed)
    swipeSymbols = KeyboardLayoutPreference.swipeSymbols
    swipeSymbolsDirection = KeyboardLayoutPreference.swipeSymbolsDirection
    letterCornerHints = KeyboardLayoutPreference.letterCornerHints
    letterSwipeHint = KeyboardLayoutPreference.letterSwipeHint
    spaceVoice = KeyboardLayoutPreference.spaceVoice
    spaceArcFanEnabled = SpaceArcFanPreference.isEnabled
    quickSymbols = KeyboardLayoutPreference.quickPunctuationSymbols.joined()
    returnSymbols = KeyboardLayoutPreference.returnToLettersSymbols.joined()
    keySoundPack = KeySoundPackPolicy.selectedPack(in: preferences)
    // The document is what the keyboard will use, including a value synced from another device that no keyboard has mirrored into the App Group yet.
    guard let preferences else { return }
    preciseNineKey = preferences[Self.preciseNineKeyKey] as? Bool ?? false
    doubleSpacePeriod = preferences["touch_space_double_tap_period"] as? Bool ?? false
    tabOpensCandidates = KeyboardLayoutPreference.tabShowsMoreCandidates(preferences)
    oneHandSidePad = TouchOneHandedSidePanel(in: preferences) == .numberPad
    // 文档是权威：先抄进 App Group，再从 App Group 读回页面，两边才是同一个值。
    KeyboardLayoutPreference.mirrorGeometry(preferences)
    splitLetterDuplicates = KeyboardLayoutPreference.splitLetterDuplicates
    quickSymbols = KeyboardLayoutPreference.quickPunctuationSymbols.joined()
    returnSymbols = KeyboardLayoutPreference.returnToLettersSymbols.joined()
    keySpacing = KeyboardLayoutPreference.keySpacing
    rowSpacing = KeyboardLayoutPreference.rowSpacing
    height = KeyboardLayoutPreference.heightAdjustment
    shuangpinKeyHints = KeyboardLayoutPreference.sharedShuangpinKeyHints(in: preferences)
    KeyboardLayoutPreference.shuangpinKeyHints = shuangpinKeyHints
    quanpinShift = KeyboardLayoutPreference.sharedQuanpinShift(in: preferences)
    KeyboardLayoutPreference.quanpinShift = quanpinShift
    nineKeyFlickThreshold = KeyboardLayoutPreference.nineKeyFlickThreshold
    TouchKeyLayoutStyle.mirror(preferences)
    keyLayoutStyle = TouchKeyLayoutStyle.mirrored
    refreshLetterSwipeBadges()
  }
}

/// 键盘页的一行行内滑块：标题、短轨道和格式化后的数值，布局同 DesignSliderRow，但会回报拖动结束，让页面每次手势只保存一次。
private struct InlineSliderRow: View {
  let title: String
  @Binding var value: Double
  let range: ClosedRange<Double>
  let identifier: String
  let format: (Double) -> String
  let step: Double
  let commit: () -> Void
  @Environment(\.horizontalSizeClass) private var widthClass

  init(title: String, value: Binding<Double>, range: ClosedRange<Double>, identifier: String,
       format: @escaping (Double) -> String, step: Double = 1, commit: @escaping () -> Void) {
    self.title = title
    _value = value
    self.range = range
    self.identifier = identifier
    self.format = format
    self.step = step
    self.commit = commit
  }

  var body: some View {
    HStack(spacing: 12) {
      Text(title).font(.system(size: 17)).foregroundStyle(.primary)
      Spacer(minLength: 8)
      HStack(spacing: 8) {
        Slider(value: $value, in: range, step: step) { Text(title) } onEditingChanged: { editing in
          if !editing { commit() }
        }
        .tint(MetasequoiaTheme.accent)
        .frame(width: widthClass == .regular ? 160 : 110)
        .accessibilityValue(format(value))
        .accessibilityIdentifier(identifier)
        Text(format(value)).designSubtext()
          .monospacedDigit().lineLimit(1).minimumScaleFactor(0.8)
          .frame(width: 46, alignment: .trailing)
          .accessibilityHidden(true)
      }
    }
    .padding(.vertical, 8)
    .padding(.horizontal, 20)
    .frame(maxWidth: .infinity, minHeight: 52, alignment: .leading)
  }
}

/// 设置 App 里试听一个按键音包：播放它的普通键样本。用系统声音（`AudioServicesPlaySystemSound`）而不是 `AVAudioPlayer`：App 的音频会话属于语音输入的录音服务（`VoiceSessionService`），试听不能去改它的类别；系统声音不碰会话，跟随静音模式，与正在播放的音乐混音。所以试听的音量是系统提示音的音量，不按 `plugins.key_sound.volume` 缩放。
private enum KeySoundPackPreview {
  static func play(_ pack: String) {
    Task.detached(priority: .userInitiated) {
      guard case .success(let value) = MetasequoiaInputSessionBridge.keySoundPack(pack),
            let samples = KeySoundPackPolicy.Samples(pack: pack, value: value) else { return }
      var sound: SystemSoundID = 0
      guard AudioServicesCreateSystemSoundID(samples.standard as CFURL, &sound) == kAudioServicesNoError else { return }
      AudioServicesPlaySystemSoundWithCompletion(sound) { AudioServicesDisposeSystemSoundID(sound) }
    }
  }
}

/// 点预览图字母键后弹出的底部 Sheet 的标识：一个小写字母，满足 `.sheet(item:)` 的 `Identifiable`。
private struct LetterSwipeSheetTarget: Identifiable {
  let letter: String
  var id: String { letter }
}

/// 一个字母键的编辑页：上滑、下滑各一个动作选择（选「自定义文本」时就地填），加上长按弹出的字符清单。
/// 滑动每次选择立刻写进 App Group；长按清单按「保存」写入，留空表示这个键不弹。
/// 作为底部 Sheet 弹出（点预览图字母键进入），不再是独立的导航页。
private struct LetterSwipeKeyEditorSheet: View {
  let letter: String
  /// 默认长按清单按中文键盘给（本页是中文键盘的设置）；英文另有更全的一份。
  let chinese: Bool
  @State private var up: LetterSwipeBinding
  @State private var down: LetterSwipeBinding
  /// 长按清单按字素连着写，保存时拆开；留空保存就是这个键不弹，长按回到输入角标。
  @State private var holdText: String
  @Environment(\.dismiss) private var dismiss
  /// 面板停在半屏，单手就能点到两个动作；想填自定义文本时再升到全屏。
  @State private var detent: PresentationDetent = .medium
  /// 有输入框在编辑：键盘已经占掉下半屏，面板跟着升到全屏，输入框不会被压在下面。
  @FocusState private var typing: Bool

  init(letter: String, chinese: Bool = true) {
    self.letter = letter
    self.chinese = chinese
    _up = State(initialValue: LetterSwipePreference.binding(letter: letter, direction: .up))
    _down = State(initialValue: LetterSwipePreference.binding(letter: letter, direction: .down))
    // 没配过的键把默认清单填进去，用户能直接看出长按会弹什么；改完保存就成了这个键的固定清单。
    _holdText = State(initialValue: (LetterHoldPreference.stored(letter: letter)
      ?? LetterHoldPreference.defaults(letter: letter, chinese: chinese, shifted: false)).joined())
  }

  /// 默认清单只用来回填输入框和「恢复默认」；中文键盘页给 a/e/i/o/u 的声调，英文那份另含 ê 与 v/n/m。
  private var defaultHoldText: String {
    LetterHoldPreference.defaults(letter: letter, chinese: chinese, shifted: false).joined()
  }

  private var symbol: String? { LetterHintSymbols.hint(for: letter) }
  private var options: [DesignOption<LetterSwipeAction>] {
    LetterSwipeAction.allCases.map {
      DesignOption(title: $0.title(symbol: symbol), value: $0, identifier: "letterSwipeAction_\($0.rawValue)")
    }
  }

  /// 按字素拆开交给共享层规范化（单字素、去重、最多 10 项），回显结果；空文本存空数组，表示这个键不弹。
  private func saveHoldOptions() {
    let options = holdText.map(String.init)
    LetterHoldPreference.set(options, letter: letter)
    holdText = LetterHoldPreference.normalize(options).joined()
  }

  var body: some View {
    NavigationStack {
      ScrollView {
        VStack(spacing: 24) {
          DesignGroup(title: "\(letter.uppercased()) 键",
                      info: "两个方向各一个动作，选「无」表示这个方向不接；「滑动输入符号」关着时滑动不生效。长按弹出哪些字符在下面单独设置。") {
            DesignSelectRow(title: "上滑", options: options, selection: $up.action,
                            sheetTitle: "上滑动作", identifier: "letterSwipeUpPicker",
                            onSelect: { action in
                              up.action = action
                              LetterSwipePreference.set(up, letter: letter, direction: .up)
                            })
            if up.action == .text {
              DesignDivider()
              textField($up, direction: .up)
            }
            DesignDivider()
            DesignSelectRow(title: "下滑", options: options, selection: $down.action,
                            sheetTitle: "下滑动作", identifier: "letterSwipeDownPicker",
                            onSelect: { action in
                              down.action = action
                              LetterSwipePreference.set(down, letter: letter, direction: .down)
                            })
            if down.action == .text {
              DesignDivider()
              textField($down, direction: .down)
            }
          }
          DesignGroup(title: "长按弹出",
                      info: "按住 \(letter.uppercased()) 键半秒弹出这些字符，点一项上屏。留空保存表示这个键不弹，长按仍输入角标；默认只列拼音声调（中文 a/e/i/o/u，英文另有 ê 与 v/n/m），没有声调的键默认不弹。最多 10 个单字符。") {
            VStack(alignment: .leading, spacing: 8) {
              TextField("留空则不弹", text: $holdText)
                .textFieldStyle(.roundedBorder)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .accessibilityLabel("\(letter.uppercased()) 键长按选项")
                .accessibilityIdentifier("letterHoldOptionsField")
              HStack {
                Button("恢复默认") {
                  LetterHoldPreference.clear(letter: letter)
                  holdText = defaultHoldText
                }
                .font(.system(size: 15))
                .foregroundStyle(MetasequoiaTheme.sub)
                .accessibilityIdentifier("letterHoldOptionsReset")
                Spacer()
                Button("保存") { saveHoldOptions() }
                  .font(.system(size: 15, weight: .medium))
                  .foregroundStyle(MetasequoiaTheme.accent)
                  .accessibilityIdentifier("letterHoldSaveOptions")
              }
            }
            .padding(.vertical, 8)
            .padding(.horizontal, 20)
          }
          DesignGroup {
            Button {
              LetterSwipePreference.clear(letter: letter)
              up = LetterSwipePreference.binding(letter: letter, direction: .up)
              down = LetterSwipePreference.binding(letter: letter, direction: .down)
            } label: {
              Text("恢复滑动默认")
                .font(.system(size: 17))
                .foregroundStyle(MetasequoiaTheme.accent)
                .frame(maxWidth: .infinity, minHeight: 52)
            }
            .buttonStyle(PressFillButtonStyle())
            .accessibilityIdentifier("letterSwipeKeyReset")
          }
        }
        .padding(.horizontal, 16)
        .padding(.top, 8)
        .padding(.bottom, 32)
      }
      .designCanvasBackground()
      .navigationTitle("\(letter.uppercased()) 键")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar { ToolbarItem(placement: .cancellationAction) { Button("完成") { dismiss() } } }
    }
    // 半屏打开，拖动指示条把它拉到全屏也行；点开自定义文本时自动升上去，收起键盘再回到半屏。
    .presentationDetents([.medium, .large], selection: $detent)
    .presentationDragIndicator(.visible)
    .onChange(of: typing) { _, focused in detent = focused ? .large : .medium }
  }

  private func textField(_ binding: Binding<LetterSwipeBinding>,
                         direction: KeyboardLayoutPreference.SwipeDirection) -> some View {
    TextField("要上屏的文字", text: Binding(
      get: { binding.wrappedValue.text ?? "" },
      set: { text in
        binding.wrappedValue.text = text
        LetterSwipePreference.set(binding.wrappedValue, letter: letter, direction: direction)
      }))
      .textFieldStyle(.roundedBorder)
      .autocorrectionDisabled()
      .focused($typing)
      .padding(.horizontal, 20)
      .padding(.vertical, 8)
      .accessibilityLabel("\(direction == .up ? "上滑" : "下滑")自定义文本")
      .accessibilityIdentifier(direction == .up ? "letterSwipeUpText" : "letterSwipeDownText")
  }
}

/// 一个底行按键的上下滑编辑页：与字母键的编辑页同一套交互，只是没有角标符号，
/// 选项里也不给「角标符号」（底行键没有角标）。每次选择、每次输入立刻写进 App Group。
private struct BottomKeySwipeEditorSheet: View {
  let key: BottomKeySwipeKey
  @State private var up: LetterSwipeBinding
  @State private var down: LetterSwipeBinding
  @Environment(\.dismiss) private var dismiss
  @State private var detent: PresentationDetent = .medium
  @FocusState private var typing: Bool

  init(key: BottomKeySwipeKey) {
    self.key = key
    _up = State(initialValue: BottomKeySwipePreference.binding(key: key, direction: .up))
    _down = State(initialValue: BottomKeySwipePreference.binding(key: key, direction: .down))
  }

  /// 底行键没有角标，「角标符号」不出现在选项里。
  private var options: [DesignOption<LetterSwipeAction>] {
    LetterSwipeAction.allCases.filter { $0 != .symbol }.map {
      DesignOption(title: $0.title(), value: $0, identifier: "bottomSwipeAction_\($0.rawValue)")
    }
  }

  var body: some View {
    NavigationStack {
      ScrollView {
        VStack(spacing: 24) {
          DesignGroup(title: key.title,
                      info: key == .backspace
                        ? "删除键下滑默认是撤销，选「无」就不接。上滑清空、横滑删除仍走键上原有的手势。纵向滑动要明显强于横向才算。"
                        : "两个方向各一个动作，选「无」表示这个方向不接。纵向滑动要明显强于横向才算，左右移动光标照常。") {
            if key != .backspace {
              DesignSelectRow(title: "上滑", options: options, selection: $up.action,
                              sheetTitle: "上滑动作", identifier: "bottomSwipeUpPicker",
                              onSelect: { action in
                                up.action = action
                                BottomKeySwipePreference.set(up, key: key, direction: .up)
                              })
              if up.action == .text {
                DesignDivider()
                textField($up, direction: .up)
              }
              DesignDivider()
            }
            DesignSelectRow(title: "下滑", options: options, selection: $down.action,
                            sheetTitle: "下滑动作", identifier: "bottomSwipeDownPicker",
                            onSelect: { action in
                              down.action = action
                              BottomKeySwipePreference.set(down, key: key, direction: .down)
                            })
            if down.action == .text {
              DesignDivider()
              textField($down, direction: .down)
            }
          }
          DesignGroup {
            Button {
              BottomKeySwipePreference.clear(key: key)
              up = BottomKeySwipePreference.binding(key: key, direction: .up)
              down = BottomKeySwipePreference.binding(key: key, direction: .down)
            } label: {
              Text("这个键恢复默认")
                .font(.system(size: 17))
                .foregroundStyle(MetasequoiaTheme.accent)
                .frame(maxWidth: .infinity, minHeight: 52)
            }
            .buttonStyle(PressFillButtonStyle())
            .accessibilityIdentifier("bottomSwipeKeyReset")
          }
        }
        .padding(.horizontal, 16)
        .padding(.top, 8)
        .padding(.bottom, 32)
      }
      .designCanvasBackground()
      .navigationTitle(key.title)
      .navigationBarTitleDisplayMode(.inline)
      .toolbar { ToolbarItem(placement: .cancellationAction) { Button("完成") { dismiss() } } }
    }
    .presentationDetents([.medium, .large], selection: $detent)
    .presentationDragIndicator(.visible)
    .onChange(of: typing) { _, focused in detent = focused ? .large : .medium }
  }

  private func textField(_ binding: Binding<LetterSwipeBinding>,
                         direction: KeyboardLayoutPreference.SwipeDirection) -> some View {
    TextField("要上屏的文字", text: Binding(
      get: { binding.wrappedValue.text ?? "" },
      set: { text in
        binding.wrappedValue.text = text
        BottomKeySwipePreference.set(binding.wrappedValue, key: key, direction: direction)
      }))
      .textFieldStyle(.roundedBorder)
      .autocorrectionDisabled()
      .focused($typing)
      .padding(.horizontal, 20)
      .padding(.vertical, 8)
      .accessibilityLabel("\(direction == .up ? "上滑" : "下滑")自定义文本")
      .accessibilityIdentifier(direction == .up ? "bottomSwipeUpText" : "bottomSwipeDownText")
  }
}
