import Foundation

enum ChineseInputScheme: String, CaseIterable {
  // 「高情商回复」已改为工具栏入口，不再是方案。旧版存下的 `thoughtfulReply`（App Group）或 `thoughtful_reply`（共享文档）在这里认不出来，与其他未知值一样走 `InputSchemePreference` 的回退：已选的落到全拼 26 键或第一个可用方案，启用列表里直接忽略。
  // 新方案按 client-core 的 `TouchKeyboardScheme::ALL` 只往后追加，九键双拼排在全拼 14 键后，启用列表也按这个顺序写回文档。
  case quanpin, nineKey, shuangpin, ziranma, microsoft, shoudao, wubi, japaneseNineKey, japanese, korean, handwriting, cantonese, zhuyin, vietnamese, tibetan, stroke, fourteenKey, nineKeyShuangpin, eighteenKey, cantoneseShuangpin, smartAbc, sogou, jiajia, ziguang, guobiao

  /// 全新安装默认不打开、要用户自己启用的方案。全拼 14 键、18 键和九键双拼也不默认打开，与 client-core 的 `DEFAULT_ENABLED` 一致。
  static let optInSchemes: [ChineseInputScheme] = [.cantonese, .zhuyin, .vietnamese, .tibetan, .stroke, .fourteenKey, .nineKeyShuangpin, .eighteenKey, .cantoneseShuangpin, .smartAbc, .sogou, .jiajia, .ziguang, .guobiao]

  /// 两种普通话九宫格共用候选列与布局，组码规则分别由引擎的网格决定。
  var isMandarinNineKey: Bool { self == .nineKey || self == .nineKeyShuangpin }

  var isJapanese: Bool { self == .japanese || self == .japaneseNineKey }

  /// Korean Hangul on the Dubeolsik layout: the Engine composes one syllable at a time and offers no candidates.
  var isKorean: Bool { self == .korean }

  /// Cantonese Jyutping on the 26 letter keys: Traditional candidates from the Cantonese dictionary, learned under the same learning switches as pinyin.
  var isCantonese: Bool { self == .cantonese || self == .cantoneseShuangpin }

  /// 26 键字母层第二排 L 右边是否有 `;` 键。微软、搜狗和紫光双拼把 ing 放在 `;` 上，粤语双拼把 ing 和 ik 放在 `;` 上（引擎 `cantonese::shuangpin`），少了这个键这些音节就打不出来，所以选了方案就一直显示，不设开关（#10099）。其他方案不加这个键：全拼、小鹤等方案的 `;` 不是编码键；普通粤拼在一个声母后按 `;` 引擎也会当双拼韵母（`CantoneseScheme::accepts_semicolon`），但普通粤拼用户把 ing、ik 完整拼出来，用不上这个键。
  var showsSemicolonFinalKey: Bool { self == .microsoft || self == .sogou || self == .ziguang || self == .cantoneseShuangpin }

  /// `;` 键的读屏标签：先说它是分号，再说它在当前方案里是哪个韵母。不显示这个键的方案只说「分号」。
  var semicolonFinalKeyAccessibilityLabel: String {
    switch self {
    case .microsoft: "分号，微软双拼 ing"
    case .sogou: "分号，搜狗双拼 ing"
    case .ziguang: "分号，紫光双拼 ing"
    case .cantoneseShuangpin: "分号，粤语双拼 ing 和 ik"
    default: "分号"
    }
  }

  /// Zhuyin on the Dachen layout: the keys send the ASCII under each bopomofo, and the Engine converts the syllables in place into Traditional Chinese.
  var isZhuyin: Bool { self == .zhuyin }

  /// Vietnamese Telex or VNI on the 26 letter keys: the Engine composes the word in place and offers no candidates.
  var isVietnamese: Bool { self == .vietnamese }

  /// 26 个字母键上的藏文 EWTS（扩展威利转写）：组字是当前音节的威利原文，Engine 就地显示转出的藏文，不给候选。威利转写区分大小写，大写字母是拼写的一部分。
  var isTibetan: Bool { self == .tibetan }

  /// 笔画输入：五个笔画键 h s p n z 加通配 x，从笔画词库按笔顺查单字，候选只读、不学习。键面和预编辑都画笔画字形 一丨丿丶乛＊，ASCII 字母只是发给 Engine 的键。
  var isStroke: Bool { self == .stroke }

  /// 预编辑是否是按键的字形而不是按键的拼写：笔画的 一丨丿丶乛＊ 代表字母 h s p n z x。`editing_text` 里的字母只是按键发出的内容，所以无论行内还是候选栏，都不显示这些字母（msime_client.h）。
  var drawsKeysAsGlyphs: Bool { isStroke }

  /// 方案是否使用普通话那一套功能：繁体输出转换、候选释义、本地输入模式和候选菜单。日语、韩语、越南语和藏文写的是各自的文字，粤拼和注音直接从各自的词库写出繁体中文，笔画从自己的词库按笔顺查单字，这些功能都不用。
  var writesChinese: Bool { !isJapanese && !isKorean && !isCantonese && !isZhuyin && !isVietnamese && !isTibetan && !isStroke }

  /// 方案是否写半角 ASCII 标点，韩语、越南语和藏文是这样；其他方案给出中文或日文标点。
  var writesAsciiPunctuation: Bool { isKorean || isVietnamese || isTibetan }

  /// Whether the composition is a letter spelling with a caret the user can move: the Mandarin schemes and Cantonese. A Japanese reading converts as a whole, the in-place schemes have no caret inside what they compose, and a stroke sequence is drawn as glyphs whose letters the user never sees.
  var hasSpellingCaret: Bool { writesChinese || isCantonese }

  /// Engine 组出来的是否已经就是正文：韩语音节、注音转换结果、越南语单词或藏文音节。无论预编辑设置如何都写在输入框里，离开方案或结束组字时上屏而不是丢掉。
  var composesInPlace: Bool { isKorean || isZhuyin || isVietnamese || isTibetan }

  /// 字母键是否按 Shift 和大写锁定给出的大小写直接交给 Engine，而不是把 Shift 当成切到英文：越南语的大写就是大写字母，藏文威利转写的大写字母（T D N Sh A I U M H 等）是不同的拼写。
  var typesCasedLetters: Bool { isVietnamese || isTibetan }

  /// Whether the scheme reads a dictionary that ships apart from the resource set, and so is offered only where it is installed.
  var needsLanguageDictionary: Bool { isCantonese || isZhuyin || isStroke }

  /// 长按退格和空格键快速轻扫是否按音节编辑拼写。只有用字母写的拼音才有音节可跳：九键的一串数字仍有歧义，五笔码不由音节组成，所以它们长按时整段清除组字。全拼 14 键的组字是组码，同样有歧义，与九键一样整段清除。
  var editsBySyllable: Bool { self == .quanpin || shuangpinProfile != nil }

  /// 这个入口背后的输入方案，即版本表和共享偏好 `scheme` 里的方案名。手写的识别由平台识别器完成，不属于任何一个方案，这里的 `quanpin` 只用来归类；它写进偏好的方案见 `MetasequoiaInputSessionBridge.schemeMapping`。
  var engineScheme: String {
    switch self {
    case .quanpin, .nineKey, .fourteenKey, .eighteenKey, .nineKeyShuangpin, .handwriting: "quanpin"
    case .shuangpin, .ziranma, .microsoft, .shoudao, .smartAbc, .sogou, .jiajia, .ziguang, .guobiao: "shuangpin"
    case .wubi: "wubi"
    case .japanese, .japaneseNineKey: "japanese"
    case .korean: "korean"
    case .cantonese, .cantoneseShuangpin: "cantonese"
    case .zhuyin: "zhuyin"
    case .vietnamese: "vietnamese"
    case .tibetan: "tibetan"
    case .stroke: "stroke"
    }
  }

  /// 本版本是否提供这个入口：入口背后的方案在本版本里时提供。手写面板写出的是汉字，所以只在提供中文方案的版本里有（full、拼音版、五笔版），日文、越南文和藏文版没有。与 client-core 的 `Edition::offers_touch_scheme` 一致。
  var isOfferedByEdition: Bool {
    guard self == .handwriting else { return MSIMEAppEdition.offers(engineScheme) }
    return Self.chineseEngineSchemes.contains(where: MSIMEAppEdition.offers)
  }

  /// 写中文的方案（版本表里的方案名），与 client-core 的 `ChineseScheme::of` 相同；提供其中任何一个的版本才有手写。
  static let chineseEngineSchemes = ["quanpin", "shuangpin", "wubi", "cantonese", "zhuyin", "stroke"]

  /// 偏好里的方案本版本没有、或一个入口都没剩下时退回的入口：本版本默认方案的 26 键入口。full 是全拼 26 键，与引入版本之前相同。
  static var editionFallback: ChineseInputScheme { ChineseInputScheme(rawValue: MSIMEAppEdition.defaultScheme) ?? .quanpin }

  var shuangpinProfile: String? {
    switch self {
    case .shuangpin: "xiaohe"
    case .ziranma, .microsoft, .shoudao: rawValue
    case .smartAbc: "smart_abc"
    case .sogou: "sogou"
    case .jiajia: "jiajia"
    case .ziguang: "ziguang"
    case .guobiao: "guobiao"
    default: nil
    }
  }
  /// Identifier this scheme carries in the shared PreferencesStore. The raw values stay camel case
  /// for Swift and for the App Group mirror, but the shared schema is snake cased and rejects a
  /// document that uses the wrong spelling, which fails the whole preferences update.
  var sharedIdentifier: String {
    switch self {
    case .quanpin: "quanpin"
    case .nineKey: "nine_key"
    case .shuangpin: "xiaohe"
    case .ziranma: "ziranma"
    case .microsoft: "microsoft"
    case .shoudao: "shoudao"
    case .smartAbc: "smart_abc"
    case .sogou: "sogou"
    case .jiajia: "jiajia"
    case .ziguang: "ziguang"
    case .guobiao: "guobiao"
    case .wubi: "wubi"
    case .japaneseNineKey: "japanese_nine_key"
    case .japanese: "japanese"
    case .korean: "korean"
    case .handwriting: "handwriting"
    case .cantonese: "cantonese"
    case .cantoneseShuangpin: "cantonese_shuangpin"
    case .zhuyin: "zhuyin"
    case .vietnamese: "vietnamese"
    case .tibetan: "tibetan"
    case .stroke: "stroke"
    case .fourteenKey: "fourteen_key"
    case .nineKeyShuangpin: "nine_key_shuangpin"
    case .eighteenKey: "eighteen_key"
    }
  }
  /// 这个方案在云端设置文档里的 `input.schema`，云端带不了的方案为 nil。云端只认 quanpin、shuangpin、wubi、japanese 和 korean，任何设备收到其他值都会拒绝整份文档（Rust 的 `account::ios_settings`），所以粤拼、注音、越南语、藏文和笔画不写这个字段，保留账号里的方案，与 Tauri 的 `local_account_preferences` 一致。
  var cloudSchema: String? {
    switch self {
    // 全拼的 26 键、9 键、14 键、18 键、九键双拼和手写使用全拼引擎，用哪种键盘由 `cloudKeyboardLayout` 说明。
    case .quanpin, .nineKey, .fourteenKey, .eighteenKey, .nineKeyShuangpin, .handwriting: "quanpin"
    case .shuangpin, .ziranma, .microsoft, .shoudao, .smartAbc, .sogou, .jiajia, .ziguang, .guobiao: "shuangpin"
    case .wubi: "wubi"
    case .japanese, .japaneseNineKey: "japanese"
    case .korean: "korean"
    case .cantonese, .cantoneseShuangpin, .zhuyin, .vietnamese, .tibetan, .stroke: nil
    }
  }
  /// 这个方案在云端的 `platform.ios.keyboard_layout`，与 Android 的 `platform.android.keyboard_layout` 同一套词。只随 `input.schema` 一起上传；旧版本不认识它，所以同时照旧上传 `platform.ios.nine_key`，那台设备上 14 键、18 键和手写落成全拼 26 键。
  var cloudKeyboardLayout: String {
    switch self {
    case .nineKey, .japaneseNineKey: "nine_key"
    case .fourteenKey: "fourteen_key"
    case .eighteenKey: "eighteen_key"
    case .nineKeyShuangpin: "nine_key_shuangpin"
    case .handwriting: "handwriting"
    default: "twenty_six_key"
    }
  }
  static func scheme(sharedIdentifier value: String) -> ChineseInputScheme? {
    allCases.first { $0.sharedIdentifier == value }
  }
  var title: String {
    switch self {
    case .quanpin: "全拼 26 键"
    case .nineKey: "全拼 9 键"
    case .shuangpin: "小鹤双拼"
    case .ziranma: "自然码双拼"
    case .microsoft: "微软双拼"
    case .shoudao: "首道双拼"
    case .smartAbc: "智能 ABC 双拼"
    case .sogou: "搜狗双拼"
    case .jiajia: "加加双拼"
    case .ziguang: "紫光双拼"
    case .guobiao: "国标双拼"
    case .wubi: WubiProfilePreference.title(WubiProfilePreference.profile)
    case .japanese: "日语 26 键"
    case .japaneseNineKey: "日语 9 键"
    case .korean: "韩语 26 键"
    case .handwriting: "手写"
    case .cantonese: "粤拼 26 键"
    case .cantoneseShuangpin: "粤语双拼"
    case .zhuyin: "大千注音"
    case .vietnamese: "越南语 26 键"
    case .tibetan: "藏文 26 键"
    case .stroke: "笔画"
    case .fourteenKey: "全拼 14 键"
    case .nineKeyShuangpin: "九键双拼"
    case .eighteenKey: "全拼 18 键"
    }
  }
}

extension ChineseInputScheme {
  /// 设置「输入」页一个语言行代表的方案：键盘当前方案在 `offered`（本版本提供的该语言方案）里且已启用时就是它，否则是 `offered` 里第一个已启用的方案；一个都没启用时为 nil。行上显示的方案名和该语言选项面板里打勾的选项都按它定。以前面板只在键盘当前方案属于该语言时才打勾：键盘在全拼时，双拼行写着「小鹤」，打开面板却一个勾都没有，五笔也一样。
  static func represented(among offered: [ChineseInputScheme], enabled: [ChineseInputScheme],
                          current: ChineseInputScheme) -> ChineseInputScheme? {
    if offered.contains(current) && enabled.contains(current) { return current }
    return offered.first(where: enabled.contains)
  }
}

/// 中文触屏的字母组网格：全拼 14 键、18 键入口，双拼的 14 键、18 键布局，或五笔的 14 键布局。几种网格共用组码入口和读音行；拼音的网格还共用拼音选择条和三栏候选面板，五笔 14 键没有拼音可选，候选照五笔展开。键面和统计 id 各自独立。
enum LetterKeyGrid: Equatable {
  case fourteenKey, eighteenKey

  /// `scheme` 在双拼布局 `shuangpinLayout`、五笔布局 `wubiLayout` 下画哪种网格；26 键字母、九键和其他方案为 nil。
  static func of(_ scheme: ChineseInputScheme, shuangpinLayout: TouchShuangpinLayoutPreference.Layout,
                 wubiLayout: TouchWubiLayoutPreference.Layout) -> LetterKeyGrid? {
    switch scheme {
    case .fourteenKey: return .fourteenKey
    case .eighteenKey: return .eighteenKey
    case .wubi: return wubiLayout == .fourteenKey ? .fourteenKey : nil
    default:
      guard scheme.shuangpinProfile != nil else { return nil }
      switch shuangpinLayout {
      case .twentySixKey: return nil
      case .fourteenKey: return .fourteenKey
      case .eighteenKey: return .eighteenKey
      }
    }
  }

  /// 键盘上的短名：借用数字页的返回键、方案卡片，与 Android、鸿蒙的 `LAYER_TITLE` 相同。
  var shortTitle: String { self == .eighteenKey ? "18键" : "14键" }

  /// 设置页和预览里的布局名。
  var title: String { self == .eighteenKey ? "18 键" : "14 键" }
}

/// iOS 双拼字母键布局。它与当前选中的双拼方案分开保存，因此切换小鹤、自然码或微软双拼时不会丢掉 14 键或 18 键选择。选项按 Android 的设置排列：26、14、18 键。
enum TouchShuangpinLayoutPreference {
  enum Layout: String, CaseIterable, Hashable {
    case twentySixKey = "twenty_six_key"
    case fourteenKey = "fourteen_key"
    case eighteenKey = "eighteen_key"

    var title: String {
      switch self {
      case .twentySixKey: "26 键"
      case .fourteenKey: "14 键"
      case .eighteenKey: "18 键"
      }
    }
  }

  static let documentKey = "touch_shuangpin_layout"
  private static let appGroupKey = "shuangpinKeyboardLayout"

  static var layout: Layout {
    get {
      Layout(rawValue: InputSchemePreference.appGroupDefaults.string(forKey: appGroupKey) ?? "")
        ?? .twentySixKey
    }
    set { InputSchemePreference.appGroupDefaults.set(newValue.rawValue, forKey: appGroupKey) }
  }

  static func layout(in document: [String: Any]?) -> Layout {
    Layout(rawValue: document?[documentKey] as? String ?? "") ?? .twentySixKey
  }

  /// 文档是权威来源；键盘和设置页读到文档后才更新 App Group 镜像。
  static func mirror(_ document: [String: Any]?) {
    guard document != nil else { return }
    layout = layout(in: document)
  }

  /// 与方案选择使用同一个 PreferencesStore 写入路径，避免只写 App Group 后被下一次会话重置。
  @discardableResult
  static func save(_ value: Layout, stateRoot: URL? = nil) -> Bool {
    guard MetasequoiaInputSessionBridge.updateSharedPreferences(stateRoot: stateRoot, {
      $0[documentKey] = value.rawValue
    }) else { return false }
    layout = value
    return true
  }
}

/// iOS 五笔字母键布局：26 键或 14 键（键面与全拼 14 键相同）。它与 86/98 码表（`wubi_profile`）和双拼布局分开保存，切换码表、换到别的方案再回到五笔都不会丢掉 14 键选择。默认 26 键，共享文档里不写默认值。
enum TouchWubiLayoutPreference {
  enum Layout: String, CaseIterable, Hashable {
    case twentySixKey = "twenty_six_key"
    case fourteenKey = "fourteen_key"

    var title: String { self == .fourteenKey ? "14 键" : "26 键" }
  }

  static let documentKey = "touch_wubi_layout"
  private static let appGroupKey = "wubiKeyboardLayout"

  static var layout: Layout {
    get {
      Layout(rawValue: InputSchemePreference.appGroupDefaults.string(forKey: appGroupKey) ?? "")
        ?? .twentySixKey
    }
    set { InputSchemePreference.appGroupDefaults.set(newValue.rawValue, forKey: appGroupKey) }
  }

  static func layout(in document: [String: Any]?) -> Layout {
    Layout(rawValue: document?[documentKey] as? String ?? "") ?? .twentySixKey
  }

  /// 文档是权威来源；键盘和设置页读到文档后才更新 App Group 镜像。
  static func mirror(_ document: [String: Any]?) {
    guard document != nil else { return }
    layout = layout(in: document)
  }

  /// 与方案选择使用同一个 PreferencesStore 写入路径，避免只写 App Group 后被下一次会话重置。
  @discardableResult
  static func save(_ value: Layout, stateRoot: URL? = nil) -> Bool {
    guard MetasequoiaInputSessionBridge.updateSharedPreferences(stateRoot: stateRoot, {
      $0[documentKey] = value.rawValue
    }) else { return false }
    layout = value
    return true
  }
}

/// 五笔用哪一版码表：86、98 或新世纪（`wubixsj`）。方案仍只有一个 `wubi`，版本是共享偏好文档里与它并列的 `wubi_profile`，就像双拼方案旁边的 `shuangpin_profile`；Engine 按它读写 `wubi86`、`wubi98` 或 `wubixsj` 词库。
///
/// 文档是唯一的权威来源。App Group 里的这份只是镜像，给方案名、键盘方案卡片这类不读文档的同步取值用，由读到文档的一方（设置页、键盘重载文档时）写入。
enum WubiProfilePreference {
  /// 码表版本，按 Engine 的编码顺序（0 是 86，1 是 98，2 是新世纪）。界面上的名字都从这里的 `switch` 取：再加一个版本时漏写的地方编译不过，而不是悄悄显示成 86。
  enum Version: String, CaseIterable {
    case wubi86, wubi98, wubixsj

    /// 文档或镜像里的值；没有记过或不认识时按 86，与 client-core 的宽松读取一致。
    init(known value: String?) { self = value.flatMap(Self.init(rawValue:)) ?? .wubi86 }

    /// 方案名，也是查码页的列名：86 五笔、98 五笔、新世纪五笔。
    var title: String {
      switch self {
      case .wubi86: "86 五笔"
      case .wubi98: "98 五笔"
      case .wubixsj: "新世纪五笔"
      }
    }

    /// 版本写在后面的简称，用在空格键、输入页的方案行和语言面板的选项上：五笔 86、五笔 98、五笔 新世纪。
    var shortTitle: String {
      switch self {
      case .wubi86: "五笔 86"
      case .wubi98: "五笔 98"
      case .wubixsj: "五笔 新世纪"
      }
    }

    /// 键盘方案卡片的角标：86、98 或「新」。
    var badge: String {
      switch self {
      case .wubi86: "86"
      case .wubi98: "98"
      case .wubixsj: "新"
      }
    }

    /// 引导页五笔卡片的副标题，写明正在用哪一版码表，与共享引导页相同。Android 引导页目前只分 98 和 86 两档，存着新世纪时会显示成 86，不要以它为准。
    var onboardingDetail: String {
      switch self {
      case .wubi86: "形码 · 默认 86 版"
      case .wubi98: "形码 · 当前 98 版"
      case .wubixsj: "形码 · 当前新世纪版"
      }
    }
  }

  static let profiles = Version.allCases.map(\.rawValue)
  static let documentKey = "wubi_profile"
  static let profileKey = "wubi.profile"
  private static var defaults: UserDefaults { InputSchemePreference.appGroupDefaults }

  static var profile: String {
    get { known(defaults.string(forKey: profileKey)) }
    set { defaults.set(profiles.contains(newValue) ? newValue : "wubi86", forKey: profileKey) }
  }

  /// 文档里记的版本；没有记过或值不认识时按 86 处理，与 client-core 的缺省一致。
  static func profile(in document: [String: Any]?) -> String {
    known(document?[documentKey] as? String)
  }

  private static func known(_ value: String?) -> String { Version(known: value).rawValue }

  /// 方案名：86 五笔、98 五笔或新世纪五笔；不认识的值按 86。
  static func title(_ profile: String) -> String { Version(known: profile).title }

  /// 版本在后的简称：五笔 86、五笔 98 或五笔 新世纪；不认识的值按 86。
  static func shortTitle(_ profile: String) -> String { Version(known: profile).shortTitle }

  /// 键盘方案卡片的角标：86、98 或「新」；不认识的值按 86。
  static func badge(_ profile: String) -> String { Version(known: profile).badge }

  /// 把文档里的版本抄进 App Group 镜像。
  static func mirror(_ document: [String: Any]) {
    if profile(in: document) != profile { profile = profile(in: document) }
  }

  /// 先写共享文档，写成功了再更新镜像；文档没写进去时返回 false，镜像保持原值。
  @discardableResult
  static func save(_ value: String, stateRoot: URL? = nil) -> Bool {
    guard profiles.contains(value),
          MetasequoiaInputSessionBridge.updateSharedPreferences(stateRoot: stateRoot, { $0[documentKey] = value }) else { return false }
    profile = value
    return true
  }
}

enum InputSchemePreference {
  static let enabledSchemesKey = "enabledInputSchemes"
  private static var defaults: UserDefaults { UserDefaults(suiteName: appGroupIdentifier) ?? .standard }

  static var enabledSchemes: [ChineseInputScheme] {
    get {
      // 本版本不提供的入口（比如 full 那边存下的拼音落到五笔版）不算启用，一个都不剩时退回本版本的默认入口。没存过列表时，要用户自己打开的那几个不启用；只有一个方案的版本例外，越南文版、藏文版的入口就是这个版本本身，与 client-core 的 `TouchKeyboardSchemePreferences::for_edition` 一致。
      guard let stored = defaults.stringArray(forKey: enabledSchemesKey) else {
        let optInEnabled = (MSIMEAppEdition.inputSchemes?.count ?? .max) <= 1
        let initial = ChineseInputScheme.allCases.filter {
          (optInEnabled || !ChineseInputScheme.optInSchemes.contains($0)) && $0.isOfferedByEdition
        }
        return initial.isEmpty ? [.editionFallback] : initial
      }
      let enabled = ChineseInputScheme.allCases.filter { stored.contains($0.rawValue) && $0.isOfferedByEdition }
      return enabled.isEmpty ? [.editionFallback] : enabled
    }
    set {
      let ordered = ChineseInputScheme.allCases.filter { newValue.contains($0) && $0.isOfferedByEdition }
      let enabled = ordered.isEmpty ? [.editionFallback] : ordered
      defaults.set(enabled.map(\.rawValue), forKey: enabledSchemesKey)
      scheme = scheme
    }
  }

  /// 键盘扩展只列出当前能运行的方案：缺粤拼、注音、笔画词库或五笔码表时先隐藏，启用列表保留，资源包装好后再出现。没有 Engine 的主 App 无法判断随包资源，仍保留全部启用方案，设置页不会因暂时缺资源改写用户选择。
  static var offeredSchemes: [ChineseInputScheme] {
    offeredSchemes(enabled: enabledSchemes, installed: installedLanguageSchemes,
                   japaneseAvailable: !hasBundledEngine || bundledJapanese || downloadedPackIDs.contains("japanese"),
                   wubiAvailable: !hasBundledEngine || IOSResourcePacks.bundled("wubi") || downloadedPackIDs.contains("wubi"))
  }

  /// 缺失词库的已启用方案暂不显示，启用列表保留；主应用没有 Engine 时 installed 为 nil。
  static func offeredSchemes(enabled: [ChineseInputScheme], installed: Set<ChineseInputScheme>?, japaneseAvailable: Bool = true, wubiAvailable: Bool = true) -> [ChineseInputScheme] {
    guard let installed else { return enabled }
    let offered = enabled.filter { (!$0.needsLanguageDictionary || installed.contains($0)) && (!$0.isJapanese || japaneseAvailable) && ($0 != .wubi || wubiAvailable) }
    return offered.isEmpty ? [.editionFallback] : offered
  }

  /// 功能菜单「手写」离开手写时回到的方案（#9703）：`before`（经这个图块进入手写前的方案）还在 `offered` 里就回到它；不知道它（键盘是从方案选择进的手写）或它已被关掉时，取 `offered` 里第一个不是手写的方案，再没有就是本版本的默认方案。与 Android、鸿蒙的 `KeyboardScheme.handwritingReturn` 一致。
  static func handwritingReturn(before: ChineseInputScheme?, offered: [ChineseInputScheme]) -> ChineseInputScheme {
    if let before, before != .handwriting, offered.contains(before) { return before }
    return offered.first { $0 != .handwriting } ?? .editionFallback
  }

  /// 键盘「输入方式」面板里列出的方案：`schemes` 里的双拼只留一种，其余方案原样、按原顺序保留。
  ///
  /// 留下的那一种依次取：`selected` 本身是双拼且在 `schemes` 里时就是它；否则是共享文档 `shuangpin_profile`（`profile`，缺省或不认识时按小鹤，与 client-core 的缺省相同）对应的那一种；它不在 `schemes` 里时取 `schemes` 里第一种双拼。大多数人只用一种双拼，四种都列出来会把手写挤到第二页（#6450）；换双拼方案在 App 的「双拼」子菜单里。与 Android、鸿蒙的 `KeyboardScheme.pickerSchemes` 一致。
  static func pickerSchemes(_ schemes: [ChineseInputScheme], selected: ChineseInputScheme?, shuangpinProfile profile: String?) -> [ChineseInputScheme] {
    let shuangpin = schemes.filter { $0.shuangpinProfile != nil }
    let configured = ["ziranma", "microsoft", "shoudao", "smart_abc", "sogou", "jiajia", "ziguang", "guobiao"].contains(profile ?? "") ? profile : "xiaohe"
    let kept = selected.flatMap { $0.shuangpinProfile != nil && schemes.contains($0) ? $0 : nil }
      ?? shuangpin.first { $0.shuangpinProfile == configured } ?? shuangpin.first
    return schemes.filter { $0.shuangpinProfile == nil || $0 == kept }
  }

  /// The language dictionary directory host-api reads: `language-dictionaries/` beside the bundle's EngineResources, or nil for a bundle without EngineResources. Only the keyboard extension and its test host carry them; the App bundle runs no Engine.
  static func languageDictionaryDirectory(in bundle: Bundle) -> URL? {
    guard let resources = bundle.resourceURL,
          FileManager.default.fileExists(atPath: resources.appendingPathComponent("EngineResources", isDirectory: true).path)
    else { return nil }
    return resources.appendingPathComponent("language-dictionaries", isDirectory: true)
  }

  /// The schemes whose dictionary `directory` holds, by the file names host-api looks for; nil when there is no directory to look in, which `offeredSchemes` reads as unknown.
  static func installedLanguageSchemes(in directory: URL?) -> Set<ChineseInputScheme>? {
    guard let directory else { return nil }
    let files: [(ChineseInputScheme, String)] = [(.cantonese, "msime-cantonese.db"), (.cantoneseShuangpin, "msime-cantonese.db"), (.zhuyin, "msime-zhuyin.db"), (.stroke, "msime-stroke.db")]
    return Set(files.filter { FileManager.default.fileExists(atPath: directory.appendingPathComponent($0.1).path) }.map(\.0))
  }

  private static let hasBundledEngine = languageDictionaryDirectory(in: .main) != nil
  private static let bundledJapanese = IOSResourcePacks.bundled("japanese")
  private static let bundledLanguageSchemes = installedLanguageSchemes(in: languageDictionaryDirectory(in: .main))
  private static var downloadedPackIDs = Set((try? IOSResourcePacks.list())?.filter(\.installed).map(\.id) ?? [])

  /// 取得键盘焦点或宿主下载完成后刷新，按键处理只读缓存。
  static func refreshResourceAvailability() {
    downloadedPackIDs = Set((try? IOSResourcePacks.list())?.filter(\.installed).map(\.id) ?? [])
  }

  static var installedLanguageSchemes: Set<ChineseInputScheme>? {
    guard var installed = bundledLanguageSchemes else { return nil }
    if downloadedPackIDs.contains("language-dictionaries") { installed.formUnion([.cantonese, .cantoneseShuangpin, .zhuyin, .stroke]) }
    return installed
  }

  private static let schemeKey = "chineseInputScheme"
  static var scheme: ChineseInputScheme {
    get {
      let defaults = UserDefaults(suiteName: appGroupIdentifier) ?? .standard
      let offered = offeredSchemes
      let stored = defaults.string(forKey: schemeKey).flatMap(ChineseInputScheme.init(rawValue:)) ?? .editionFallback
      return offered.contains(stored) ? stored : offered[0]
    }
    set {
      let defaults = UserDefaults(suiteName: appGroupIdentifier) ?? .standard
      let selected = enabledSchemes.contains(newValue) ? newValue : enabledSchemes[0]
      defaults.set(selected.rawValue, forKey: schemeKey)
    }
  }

  private static let previousSchemeKey = "chineseInputSchemePrevious"

  /// 最近一次从这个方案切走时停留的方案，给上下滑动作「上一个输入方式」用。
  ///
  /// 键盘每次切换成功都把它写成被换掉的那个方案，所以连续用两次就是在两个方案之间来回切。
  /// 存在 App Group 里，键盘扩展进程重启后仍然有效；方案被用户关掉后读出来，由动作那边检查是否仍在启用列表里。
  static var previousScheme: ChineseInputScheme? {
    get {
      let defaults = UserDefaults(suiteName: appGroupIdentifier) ?? .standard
      return defaults.string(forKey: previousSchemeKey).flatMap(ChineseInputScheme.init(rawValue:))
    }
    set {
      let defaults = UserDefaults(suiteName: appGroupIdentifier) ?? .standard
      if let newValue {
        defaults.set(newValue.rawValue, forKey: previousSchemeKey)
      } else {
        defaults.removeObject(forKey: previousSchemeKey)
      }
    }
  }

  /// 一次方案选择：选中的入口和启用的入口。
  struct Selection: Equatable {
    var scheme: ChineseInputScheme
    var enabled: [ChineseInputScheme]
  }

  /// 文档里记的选中入口（`touch_keyboard_schemes.selected`）；没有记过或值不认识时为 nil。
  static func selectedScheme(in document: [String: Any]?) -> ChineseInputScheme? {
    ((document?["touch_keyboard_schemes"] as? [String: Any])?["selected"] as? String)
      .flatMap(ChineseInputScheme.scheme(sharedIdentifier:))
  }

  /// 文档里记的启用列表（`touch_keyboard_schemes.enabled`）；没有记过或一个都认不出时为 nil。
  static func enabledSchemes(in document: [String: Any]?) -> [ChineseInputScheme]? {
    let enabled = ((document?["touch_keyboard_schemes"] as? [String: Any])?["enabled"] as? [String] ?? [])
      .compactMap(ChineseInputScheme.scheme(sharedIdentifier:))
    return enabled.isEmpty ? nil : enabled
  }

  /// 键盘按这份文档会用的方案选择：文档记了的以文档为准，没记的那一项用 App Group 镜像补上，因为键盘这时也按镜像行事。
  ///
  /// 方案的权威来源是共享文档：设置页、云端同步和键盘都写它，App Group 里的 `scheme` 与 `enabledSchemes` 只是镜像。镜像可能落后于文档（比如键盘的写入在文档那边没成功，或者文档被别的写入方改过），所以任何要把方案写回文档的地方都从这里取起点，而不是直接拿镜像——否则一次与方案无关的改动（开关手写、上传设置）会把镜像里的旧方案写回文档，用户选的方案就此丢失（#4288）。
  static func current(in document: [String: Any]?) -> Selection {
    Selection(scheme: selectedScheme(in: document) ?? scheme, enabled: enabledSchemes(in: document) ?? enabledSchemes)
  }

  /// 把文档里记的方案选择抄进 App Group 镜像；文档没记的那一项保持镜像原值。
  static func mirror(_ document: [String: Any]?) {
    if let enabled = enabledSchemes(in: document) { enabledSchemes = enabled }
    if let selected = selectedScheme(in: document) { scheme = selected }
  }

  /// 「重置所有设置」恢复出默认文档后抄进镜像。默认文档通常不记选中的入口（client-core 的 `TouchKeyboardSchemePreferences::for_edition` 只在第一个启用的入口是手写时才写 `selected`），这时 Rust 用按 `ALL` 顺序第一个启用的入口；而 `mirror` 会原样保留镜像里旧的选择（比如仍在默认启用列表里的五笔），App 和键盘就继续用它，所以这里把镜像改成默认的那一个。`enabledSchemes` 刚从文档抄过来，按 `allCases` 排序，与 `ALL` 相同。
  static func mirrorRestoredDefaults(_ document: [String: Any]) {
    mirror(document)
    if selectedScheme(in: document) == nil { scheme = enabledSchemes[0] }
  }

  static func mirror(_ selection: Selection) {
    enabledSchemes = selection.enabled
    scheme = selection.scheme
  }

  /// 在文档上改一次方案选择：`change` 拿到的是文档当前的选择（见 `current(in:)`），改完按 `schemeMapping` 写回文档。返回实际写进去的选择（本版本不提供的入口已去掉，选中的入口不在启用列表里时换成第一个）；一个入口都没启用时什么也不写，返回 nil。
  ///
  /// 要在 `updateSharedPreferences` 的闭包里调用：那里拿到的是这次比较并交换读出的文档，起点不会是过时的。
  static func write(_ change: (inout Selection) -> Void, into document: inout [String: Any]) -> Selection? {
    var selection = current(in: document)
    change(&selection)
    let enabled = ChineseInputScheme.allCases.filter { selection.enabled.contains($0) && $0.isOfferedByEdition }
    guard let mapping = MetasequoiaInputSessionBridge.schemeMapping(selection.scheme, enabledSchemes: enabled) else { return nil }
    mapping(&document)
    return Selection(scheme: enabled.contains(selection.scheme) ? selection.scheme : enabled[0], enabled: enabled)
  }

  /// 按文档当前的选择改一次方案并写回文档，写成功后再更新镜像。文档没写进去或一个入口都没启用时返回 nil，镜像保持原值。
  @discardableResult
  static func update(stateRoot: URL? = nil, _ change: (inout Selection) -> Void) -> Selection? {
    var written: Selection?
    guard MetasequoiaInputSessionBridge.updateSharedPreferences(stateRoot: stateRoot, { written = write(change, into: &$0) }),
          let written else { return nil }
    mirror(written)
    return written
  }

  /// 选中一个入口，它还没启用时一并启用；文档里的其他启用项保持原样。
  @discardableResult
  static func select(_ scheme: ChineseInputScheme, stateRoot: URL? = nil) -> Bool {
    let written = update(stateRoot: stateRoot) { selection in
      if !selection.enabled.contains(scheme) { selection.enabled.append(scheme) }
      selection.scheme = scheme
    }
    return written != nil
  }

  /// 启用或停用一个入口，选中的入口保持文档里的那个（它被停用时换成第一个启用的入口）。
  @discardableResult
  static func setEnabled(_ scheme: ChineseInputScheme, _ isEnabled: Bool, stateRoot: URL? = nil) -> Bool {
    let written = update(stateRoot: stateRoot) { selection in
      selection.enabled.removeAll { $0 == scheme }
      if isEnabled { selection.enabled.append(scheme) }
    }
    return written != nil
  }

  /// Save a selection and the enabled list where the keyboard reads them.
  ///
  /// Once the keyboard has recorded a scheme in the shared document it copies that selection over the App Group every time it appears, so a choice written only to the App Group was undone the next time the keyboard opened. The App Group is written after the document, and only when the document took the change.
  @discardableResult
  static func save(scheme: ChineseInputScheme, enabled: [ChineseInputScheme], stateRoot: URL? = nil) -> Bool {
    guard let mapping = MetasequoiaInputSessionBridge.schemeMapping(scheme, enabledSchemes: enabled),
          MetasequoiaInputSessionBridge.updateSharedPreferences(stateRoot: stateRoot, mapping) else { return false }
    enabledSchemes = enabled
    self.scheme = scheme
    return true
  }

  static let appGroupIdentifier = MSIMEAppEdition.appGroupIdentifier

  /// The shared App Group defaults used by preferences mirrored between the app and keyboard.
  ///
  /// Built once: every preference getter reads through this, and the keyboard reads dozens of them per keystroke (several per candidate chip). CFPreferences caches values per process and per suite, not per instance, so one shared instance sees the same values and the same writes from the app as a fresh instance would.
  static let appGroupDefaults: UserDefaults = UserDefaults(suiteName: appGroupIdentifier) ?? .standard
}
