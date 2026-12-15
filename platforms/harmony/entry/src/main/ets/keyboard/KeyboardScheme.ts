/**
 * Keyboard schemes the host exposes, ported from
 * platforms/android/java/app/msime/android/KeyboardScheme.java.
 *
 * Java spells this as an enum carrying fields. ArkTS enums hold only a value, so each scheme is a
 * frozen record and SCHEMES preserves the declaration order the Apple hosts also rely on.
 */
import { AppEdition } from "./AppEdition";
import { SchemeTraits } from "./SchemeTraits";

export interface SchemeDefinition {
  readonly id: string;
  readonly preferenceId: string;
  readonly engineScheme: string;
  readonly shuangpinProfile: string | null;
  readonly touchKeyboardLayout: string;
  readonly title: string;
  readonly glyph: string;
  readonly badge: string;
}

/** Complete preference values needed for one compare-and-swap update. */
export interface PreferenceMapping {
  readonly scheme: string;
  readonly lastChineseScheme: string;
  readonly shuangpinProfile: string;
  readonly touchKeyboardLayout: string;
}

/** 保存触屏方案选择的一份共享偏好。 */
export interface TouchKeyboardSchemes {
  enabled: string[];
  selected: string;
}

const QUANPIN: SchemeDefinition = {
  id: "QUANPIN",
  preferenceId: "quanpin",
  engineScheme: "quanpin",
  shuangpinProfile: null,
  touchKeyboardLayout: "twenty_six_key",
  title: "全拼 26 键",
  glyph: "拼",
  badge: "26",
};
const QUANPIN_NINE_KEY: SchemeDefinition = {
  id: "QUANPIN_NINE_KEY",
  preferenceId: "nine_key",
  engineScheme: "quanpin",
  shuangpinProfile: null,
  touchKeyboardLayout: "nine_key",
  title: "全拼 9 键",
  glyph: "拼",
  badge: "9",
};
const NINE_KEY_SHUANGPIN: SchemeDefinition = {
  id: "NINE_KEY_SHUANGPIN",
  preferenceId: "nine_key_shuangpin",
  engineScheme: "quanpin",
  shuangpinProfile: null,
  touchKeyboardLayout: "nine_key_shuangpin",
  title: "九键双拼",
  glyph: "双",
  badge: "9",
};
const XIAOHE: SchemeDefinition = {
  id: "XIAOHE",
  preferenceId: "xiaohe",
  engineScheme: "shuangpin",
  shuangpinProfile: "xiaohe",
  touchKeyboardLayout: "twenty_six_key",
  title: "小鹤双拼",
  glyph: "鹤",
  badge: "双",
};
const ZIRANMA: SchemeDefinition = {
  id: "ZIRANMA",
  preferenceId: "ziranma",
  engineScheme: "shuangpin",
  shuangpinProfile: "ziranma",
  touchKeyboardLayout: "twenty_six_key",
  title: "自然码双拼",
  glyph: "自",
  badge: "双",
};
const MICROSOFT: SchemeDefinition = {
  id: "MICROSOFT",
  preferenceId: "microsoft",
  engineScheme: "shuangpin",
  shuangpinProfile: "microsoft",
  touchKeyboardLayout: "twenty_six_key",
  title: "微软双拼",
  glyph: "微",
  badge: "双",
};
const SHOUDAO: SchemeDefinition = {
  id: "SHOUDAO",
  preferenceId: "shoudao",
  engineScheme: "shuangpin",
  shuangpinProfile: "shoudao",
  touchKeyboardLayout: "twenty_six_key",
  title: "首道双拼",
  glyph: "S",
  badge: "双",
};
const SMART_ABC: SchemeDefinition = {
  id: "SMART_ABC",
  preferenceId: "smart_abc",
  engineScheme: "shuangpin",
  shuangpinProfile: "smart_abc",
  touchKeyboardLayout: "twenty_six_key",
  title: "智能 ABC 双拼",
  glyph: "智",
  badge: "双",
};
const SOGOU: SchemeDefinition = {
  id: "SOGOU",
  preferenceId: "sogou",
  engineScheme: "shuangpin",
  shuangpinProfile: "sogou",
  touchKeyboardLayout: "twenty_six_key",
  title: "搜狗双拼",
  glyph: "搜",
  badge: "双",
};
const JIAJIA: SchemeDefinition = {
  id: "JIAJIA",
  preferenceId: "jiajia",
  engineScheme: "shuangpin",
  shuangpinProfile: "jiajia",
  touchKeyboardLayout: "twenty_six_key",
  title: "加加双拼",
  glyph: "加",
  badge: "双",
};
const ZIGUANG: SchemeDefinition = {
  id: "ZIGUANG",
  preferenceId: "ziguang",
  engineScheme: "shuangpin",
  shuangpinProfile: "ziguang",
  touchKeyboardLayout: "twenty_six_key",
  title: "紫光双拼",
  glyph: "紫",
  badge: "双",
};
const GUOBIAO: SchemeDefinition = {
  id: "GUOBIAO",
  preferenceId: "guobiao",
  engineScheme: "shuangpin",
  shuangpinProfile: "guobiao",
  touchKeyboardLayout: "twenty_six_key",
  title: "国标双拼",
  glyph: "国",
  badge: "双",
};
const WUBI: SchemeDefinition = {
  id: "WUBI",
  preferenceId: "wubi",
  engineScheme: "wubi",
  shuangpinProfile: null,
  touchKeyboardLayout: "twenty_six_key",
  title: "86 五笔",
  glyph: "五",
  badge: "86",
};
const JAPANESE_NINE_KEY: SchemeDefinition = {
  id: "JAPANESE_NINE_KEY",
  preferenceId: "japanese_nine_key",
  engineScheme: "japanese",
  shuangpinProfile: null,
  touchKeyboardLayout: "nine_key",
  title: "日语 9 键",
  glyph: "あ",
  badge: "9",
};
const JAPANESE: SchemeDefinition = {
  id: "JAPANESE",
  preferenceId: "japanese",
  engineScheme: "japanese",
  shuangpinProfile: null,
  touchKeyboardLayout: "twenty_six_key",
  title: "日语 26 键",
  glyph: "あ",
  badge: "26",
};
const KOREAN: SchemeDefinition = {
  id: "KOREAN",
  preferenceId: "korean",
  engineScheme: "korean",
  shuangpinProfile: null,
  touchKeyboardLayout: "twenty_six_key",
  title: "韩语 26 键",
  glyph: "한",
  badge: "26",
};
const CANTONESE: SchemeDefinition = {
  id: "CANTONESE",
  preferenceId: "cantonese",
  engineScheme: "cantonese",
  shuangpinProfile: null,
  touchKeyboardLayout: "twenty_six_key",
  title: "粤拼 26 键",
  glyph: "粤",
  badge: "26",
};
const ZHUYIN: SchemeDefinition = {
  id: "ZHUYIN",
  preferenceId: "zhuyin",
  engineScheme: "zhuyin",
  shuangpinProfile: null,
  touchKeyboardLayout: "twenty_six_key",
  title: "大千注音",
  glyph: "注",
  badge: "大千",
};
const VIETNAMESE: SchemeDefinition = {
  id: "VIETNAMESE",
  preferenceId: "vietnamese",
  engineScheme: "vietnamese",
  shuangpinProfile: null,
  touchKeyboardLayout: "twenty_six_key",
  title: "越南语 26 键",
  glyph: "越",
  badge: "26",
};
const TIBETAN: SchemeDefinition = {
  id: "TIBETAN",
  preferenceId: "tibetan",
  engineScheme: "tibetan",
  shuangpinProfile: null,
  touchKeyboardLayout: "twenty_six_key",
  title: "藏文 26 键",
  glyph: "藏",
  badge: "26",
};
// 笔画：五个笔画键加通配键，键盘由 KeyboardView 按方案画成九键外框里的笔画面板，所以布局仍记作 twenty_six_key（与大千注音同理），不会触发九键拼音的数字串解码。
const STROKE: SchemeDefinition = {
  id: "STROKE",
  preferenceId: "stroke",
  engineScheme: "stroke",
  shuangpinProfile: null,
  touchKeyboardLayout: "twenty_six_key",
  title: "笔画",
  glyph: "笔",
  badge: "5",
};
// 全拼 14 键：QWERTY 上相邻两个字母一个键，点一下输入一组，由引擎按网格消歧（`msime_client_set_key_grid` 的 2）。只给全拼，按 append-only 排在最后，默认不启用。
const QUANPIN_FOURTEEN_KEY: SchemeDefinition = {
  id: "QUANPIN_FOURTEEN_KEY",
  preferenceId: "fourteen_key",
  engineScheme: "quanpin",
  shuangpinProfile: null,
  touchKeyboardLayout: "fourteen_key",
  title: "全拼 14 键",
  glyph: "拼",
  badge: "14",
};
// 全拼 18 键：Q WE RT Y U IO P / A SD FG H JK L / Z XC V BN M。
const QUANPIN_EIGHTEEN_KEY: SchemeDefinition = {
  id: "QUANPIN_EIGHTEEN_KEY",
  preferenceId: "eighteen_key",
  engineScheme: "quanpin",
  shuangpinProfile: null,
  touchKeyboardLayout: "eighteen_key",
  title: "全拼 18 键",
  glyph: "拼",
  badge: "18",
};
// 粤语双拼（#10523）：与粤拼共用 Engine 方案、26 键布局和词典，只靠 `touch_keyboard_schemes.selected` 让会话从第一键起按两键码解释；L 右边多一个 `;` 键打 ing 和 ik。按 append-only 排在最后，默认不启用。
const CANTONESE_SHUANGPIN: SchemeDefinition = {
  id: "CANTONESE_SHUANGPIN",
  preferenceId: "cantonese_shuangpin",
  engineScheme: "cantonese",
  shuangpinProfile: null,
  touchKeyboardLayout: "twenty_six_key",
  title: "粤语双拼",
  glyph: "粤",
  badge: "双",
};
const HANDWRITING: SchemeDefinition = {
  id: "HANDWRITING",
  preferenceId: "handwriting",
  engineScheme: "quanpin",
  shuangpinProfile: null,
  touchKeyboardLayout: "handwriting",
  title: "手写",
  glyph: "写",
  badge: "手",
};
// 写中文的方案（版本表里的方案名），与 client-core 的 `ChineseScheme::of` 相同；提供其中任何一个的版本才有手写。
const CHINESE_ENGINE_SCHEMES: string[] = [
  "quanpin",
  "shuangpin",
  "wubi",
  "cantonese",
  "zhuyin",
  "stroke",
];

/** 引擎的组码网格，取值与 C ABI `msime_client_set_key_grid` 相同：0 关，1 九键，2 14 键，3 九键双拼，4 全拼 18 键，5 双拼 18 键。 */
export class KeyGrid {
  static readonly NONE: number = 0;
  static readonly NINE_KEY: number = 1;
  static readonly FOURTEEN_KEY: number = 2;
  static readonly NINE_KEY_SHUANGPIN: number = 3;
  static readonly EIGHTEEN_KEY: number = 4;
  static readonly EIGHTEEN_KEY_SHUANGPIN: number = 5;
}

export class KeyboardScheme {
  static readonly QUANPIN: SchemeDefinition = QUANPIN;
  static readonly QUANPIN_NINE_KEY: SchemeDefinition = QUANPIN_NINE_KEY;
  static readonly NINE_KEY_SHUANGPIN: SchemeDefinition = NINE_KEY_SHUANGPIN;
  static readonly XIAOHE: SchemeDefinition = XIAOHE;
  static readonly ZIRANMA: SchemeDefinition = ZIRANMA;
  static readonly MICROSOFT: SchemeDefinition = MICROSOFT;
  static readonly SHOUDAO: SchemeDefinition = SHOUDAO;
  static readonly SMART_ABC: SchemeDefinition = SMART_ABC;
  static readonly SOGOU: SchemeDefinition = SOGOU;
  static readonly JIAJIA: SchemeDefinition = JIAJIA;
  static readonly ZIGUANG: SchemeDefinition = ZIGUANG;
  static readonly GUOBIAO: SchemeDefinition = GUOBIAO;
  static readonly WUBI: SchemeDefinition = WUBI;
  static readonly JAPANESE_NINE_KEY: SchemeDefinition = JAPANESE_NINE_KEY;
  static readonly JAPANESE: SchemeDefinition = JAPANESE;
  static readonly HANDWRITING: SchemeDefinition = HANDWRITING;
  static readonly KOREAN: SchemeDefinition = KOREAN;
  static readonly CANTONESE: SchemeDefinition = CANTONESE;
  static readonly ZHUYIN: SchemeDefinition = ZHUYIN;
  static readonly VIETNAMESE: SchemeDefinition = VIETNAMESE;
  static readonly TIBETAN: SchemeDefinition = TIBETAN;
  static readonly STROKE: SchemeDefinition = STROKE;
  static readonly QUANPIN_FOURTEEN_KEY: SchemeDefinition = QUANPIN_FOURTEEN_KEY;
  static readonly QUANPIN_EIGHTEEN_KEY: SchemeDefinition = QUANPIN_EIGHTEEN_KEY;
  static readonly CANTONESE_SHUANGPIN: SchemeDefinition = CANTONESE_SHUANGPIN;

  /** Declaration order is the fixed order the pickers render. */
  static readonly SCHEMES: SchemeDefinition[] = [
    QUANPIN,
    QUANPIN_NINE_KEY,
    NINE_KEY_SHUANGPIN,
    XIAOHE,
    ZIRANMA,
    MICROSOFT,
    SHOUDAO,
    WUBI,
    JAPANESE_NINE_KEY,
    JAPANESE,
    HANDWRITING,
    // Appended, as the shared `TouchKeyboardScheme::ALL` appends it, so the existing cards keep their places.
    KOREAN,
    CANTONESE,
    ZHUYIN,
    VIETNAMESE,
    TIBETAN,
    STROKE,
    QUANPIN_FOURTEEN_KEY,
    QUANPIN_EIGHTEEN_KEY,
    CANTONESE_SHUANGPIN,
    SMART_ABC,
    SOGOU,
    JIAJIA,
    ZIGUANG,
    GUOBIAO,
  ];

  /** 普通双拼入口按实际码表给出空格键短名。 */
  static shuangpinSpaceLabel(profile: string): string {
    if (profile === "custom") return "双拼 · 自定义";
    if (profile === "smart_abc") return "双拼 · 智能 ABC";
    return "双拼 · 小鹤";
  }

  /** 第二排 L 右边带 `;` 韵母键的方案：微软、搜狗和紫光双拼（ing）以及粤语双拼（ing、ik），与 Android 和 iOS 一致；自定义码表用到分号时由共享键位表提供。显示开关不影响它的可达性。 */
  static showsSemicolonFinal(scheme: SchemeDefinition, customSemicolon: boolean = false): boolean {
    return (
      (scheme.engineScheme === "shuangpin" && customSemicolon) ||
      scheme.preferenceId === MICROSOFT.preferenceId ||
      scheme.preferenceId === SOGOU.preferenceId ||
      scheme.preferenceId === ZIGUANG.preferenceId ||
      scheme.preferenceId === CANTONESE_SHUANGPIN.preferenceId
    );
  }

  /** 粤语双拼 `;` 韵母键的读屏标签，与 iOS 相同；其他方案为 null，`;` 照旧按字母键读。 */
  static semicolonFinalLabel(scheme: SchemeDefinition): string | null {
    if (scheme.preferenceId === CANTONESE_SHUANGPIN.preferenceId) return "分号，粤语双拼 ing 和 ik";
    if (scheme.preferenceId === SOGOU.preferenceId) return "分号，搜狗双拼 ing";
    if (scheme.preferenceId === ZIGUANG.preferenceId) return "分号，紫光双拼 ing";
    return scheme.preferenceId === MICROSOFT.preferenceId ? "分号，微软双拼 ing" : null;
  }

  /** 26 键符号层按键实际发出的字符：藏文方案下第三排的 `=` 换成威利叠写用的 `+`，让组字中的叠写（如 `pad+ma`）走标点路由交给引擎；符号面板直接写入编辑框，不能用来叠写。其他方案原样发出。 */
  static symbolRowKey(symbol: string, tibetan: boolean): string {
    return tibetan && symbol === "=" ? "+" : symbol;
  }

  /** 偏好 `wubi_profile` 的三个取值：方案仍是 `wubi`，版本是旁边的独立字段，就像 `shuangpin_profile` 之于 `shuangpin`。 */
  static readonly WUBI_86: string = "wubi86";
  static readonly WUBI_98: string = "wubi98";
  static readonly WUBI_XSJ: string = "wubixsj";

  /** 只认 `wubi98` 和 `wubixsj`，缺省、未知值和非字符串一律按 86 版，与共享 `Preferences` 的缺省一致。 */
  static normalizedWubiProfile(value: string | null | undefined): string {
    switch (value) {
      case KeyboardScheme.WUBI_98:
        return KeyboardScheme.WUBI_98;
      case KeyboardScheme.WUBI_XSJ:
        return KeyboardScheme.WUBI_XSJ;
      default:
        return KeyboardScheme.WUBI_86;
    }
  }

  /** 方案名：五笔只有一个方案入口，标题跟随 `wubi_profile` 显示「86 五笔」「98 五笔」或「新世纪五笔」；其它方案就是 `title`。 */
  static title(scheme: SchemeDefinition, wubiProfile: string | null | undefined): string {
    if (scheme !== WUBI) {
      return scheme.title;
    }
    switch (KeyboardScheme.normalizedWubiProfile(wubiProfile)) {
      case KeyboardScheme.WUBI_98:
        return "98 五笔";
      case KeyboardScheme.WUBI_XSJ:
        return "新世纪五笔";
      default:
        return scheme.title;
    }
  }

  /** 角标：五笔跟随 `wubi_profile` 显示「86」「98」或「新」；其它方案就是 `badge`。 */
  static badge(scheme: SchemeDefinition, wubiProfile: string | null | undefined): string {
    if (scheme !== WUBI) {
      return scheme.badge;
    }
    switch (KeyboardScheme.normalizedWubiProfile(wubiProfile)) {
      case KeyboardScheme.WUBI_98:
        return "98";
      case KeyboardScheme.WUBI_XSJ:
        return "新";
      default:
        return scheme.badge;
    }
  }

  /** 五笔方案在空格键上的名称，版本写在后面：「五笔 86」「五笔 98」「五笔 新世纪」，86、98 两种写法与 Android `SpaceKeyFace` 和 iOS `InputSchemeLabels` 相同；那两端目前不提供新世纪，只显示 86 或 98。 */
  static wubiSpaceLabel(wubiProfile: string | null | undefined): string {
    switch (KeyboardScheme.normalizedWubiProfile(wubiProfile)) {
      case KeyboardScheme.WUBI_98:
        return "五笔 98";
      case KeyboardScheme.WUBI_XSJ:
        return "五笔 新世纪";
      default:
        return "五笔 86";
    }
  }

  /** 本版本的键盘是否提供这个入口：入口背后的方案在本版本里时提供。手写面板写出的是汉字，所以只在提供中文方案的版本里有（full、拼音版、五笔版），日文、越南文和藏文版没有。与 client-core 的 `Edition::offers_touch_scheme` 和 Android 的 `KeyboardScheme.offeredBy` 一致。 */
  static offeredBy(scheme: SchemeDefinition, edition: AppEdition = AppEdition.current()): boolean {
    if (scheme !== HANDWRITING) {
      return edition.offers(scheme.engineScheme);
    }
    return CHINESE_ENGINE_SCHEMES.some((engineScheme: string): boolean =>
      edition.offers(engineScheme),
    );
  }

  /** 选中这个入口时写进偏好 `scheme`、交给 Engine 的方案。手写写的是本版本的默认方案（full 是全拼）：识别由平台识别器完成，手写面板背后的 Engine 只需要跑一个本版本提供的方案，否则 host-api 会把它当作本版本不含的方案回退。 */
  static engineSchemeOf(
    scheme: SchemeDefinition,
    edition: AppEdition = AppEdition.current(),
  ): string {
    return scheme === HANDWRITING ? edition.defaultScheme : scheme.engineScheme;
  }

  /** 偏好里的方案本版本没有、或一个入口都没剩下时退回的入口：本版本提供全拼时是全拼 26 键（与引入版本之前相同），否则是本版本默认方案的 26 键入口（五笔版是五笔）。 */
  static fallback(edition: AppEdition = AppEdition.current()): SchemeDefinition {
    if (KeyboardScheme.offeredBy(QUANPIN, edition)) {
      return QUANPIN;
    }
    const offered: SchemeDefinition[] = KeyboardScheme.SCHEMES.filter(
      (candidate: SchemeDefinition): boolean =>
        candidate !== HANDWRITING && KeyboardScheme.offeredBy(candidate, edition),
    );
    for (const candidate of offered) {
      if (
        candidate.engineScheme === edition.defaultScheme &&
        candidate.touchKeyboardLayout === "twenty_six_key"
      ) {
        return candidate;
      }
    }
    return offered.length > 0 ? offered[0] : HANDWRITING;
  }

  /**
   * 功能面板「手写」磁贴离开手写时回到的入口（#9703）：`before`（经磁贴进入手写前的入口）还在 `offered` 里就回到它；不知道它（键盘是从方案选择进的手写）或它已被移除时，取 `offered` 里第一个不是手写的入口，再没有就是 {@link KeyboardScheme.fallback}。与 Android `KeyboardScheme.handwritingReturn`、iOS `InputSchemePreference.handwritingReturn` 一致。
   */
  static handwritingReturn(
    before: SchemeDefinition | null,
    offered: SchemeDefinition[],
    edition: AppEdition = AppEdition.current(),
  ): SchemeDefinition {
    if (before !== null && before.preferenceId !== HANDWRITING.preferenceId) {
      for (const candidate of offered) {
        if (candidate.preferenceId === before.preferenceId) {
          return candidate;
        }
      }
    }
    for (const candidate of offered) {
      if (candidate.preferenceId !== HANDWRITING.preferenceId) {
        return candidate;
      }
    }
    return KeyboardScheme.fallback(edition);
  }

  /** 文档里没有启用列表时键盘显示的方案，与共享的 `TouchKeyboardScheme::LEGACY_DEFAULT_ENABLED` 一致：粤语、注音、越南语、藏文、笔画和全拼 14/18 键由用户自己打开，所以没有存过列表的设备仍是原来那套键盘。新装只启用中文方案（`TouchKeyboardScheme::DEFAULT_ENABLED`），由 client-core 显式写进文档，不经过这里。本版本不提供的入口不在里面。只有一个方案的版本例外：越南文版、藏文版的入口就是这个版本本身，与 client-core 的 `TouchKeyboardSchemePreferences::for_edition` 和 Android 的 `KeyboardScheme.enabledFromPreferenceIds` 一致。 */
  static defaultEnabled(edition: AppEdition): SchemeDefinition[] {
    const optInEnabled: boolean = !edition.offersSchemeChoice();
    return KeyboardScheme.SCHEMES.filter(
      (candidate: SchemeDefinition): boolean =>
        (optInEnabled ||
          (candidate !== CANTONESE &&
            candidate !== ZHUYIN &&
            candidate !== VIETNAMESE &&
            candidate !== TIBETAN &&
            candidate !== STROKE &&
            candidate !== QUANPIN_FOURTEEN_KEY &&
            candidate !== QUANPIN_EIGHTEEN_KEY &&
            candidate !== NINE_KEY_SHUANGPIN &&
            candidate !== CANTONESE_SHUANGPIN &&
            candidate !== SMART_ABC &&
            candidate !== SOGOU &&
            candidate !== JIAJIA &&
            candidate !== ZIGUANG &&
            candidate !== GUOBIAO)) &&
        KeyboardScheme.offeredBy(candidate, edition),
    );
  }

  static readonly DEFAULT_ENABLED: SchemeDefinition[] = KeyboardScheme.defaultEnabled(
    AppEdition.current(),
  );

  /** The dictionary file an Engine scheme (by wire name) cannot type without, or null when it needs none. Cantonese, Zhuyin and Stroke read their own lexicon from the language-dictionaries directory beside the Engine resources; the file names are the ones the Engine looks for. */
  static languageDictionary(engineScheme: string): string | null {
    if (engineScheme === "cantonese") {
      return "msime-cantonese.db";
    }
    if (engineScheme === "zhuyin") {
      return "msime-zhuyin.db";
    }
    if (engineScheme === "stroke") {
      return "msime-stroke.db";
    }
    return null;
  }

  /** 去掉 `installed` 说词典没装的方案；一个都不剩时退回本版本的默认入口（full 是全拼），而不是一个空键盘。 */
  static withInstalledDictionaries(
    enabled: SchemeDefinition[],
    installed: (file: string) => boolean,
    edition: AppEdition = AppEdition.current(),
  ): SchemeDefinition[] {
    const available: SchemeDefinition[] = enabled.filter((candidate: SchemeDefinition): boolean => {
      const file: string | null = KeyboardScheme.languageDictionary(candidate.engineScheme);
      return file === null || installed(file);
    });
    return available.length === 0 ? [KeyboardScheme.fallback(edition)] : available;
  }

  static fromPreferenceId(value: string | null): SchemeDefinition | null {
    if (value === null) {
      return null;
    }
    for (const candidate of KeyboardScheme.SCHEMES) {
      if (candidate.preferenceId === value) {
        return candidate;
      }
    }
    return null;
  }

  /** 按固定顺序解析偏好里的入口 id，忽略不认识的和重复的；本版本不提供的入口（比如 full 那边存下的拼音落到五笔版）也不算，一个都不剩时退回本版本的默认入口。 */
  static enabledFromPreferenceIds(
    ids: string[] | null,
    edition: AppEdition = AppEdition.current(),
  ): SchemeDefinition[] {
    if (ids === null) {
      return edition === AppEdition.current()
        ? KeyboardScheme.DEFAULT_ENABLED
        : KeyboardScheme.defaultEnabled(edition);
    }
    const enabled: SchemeDefinition[] = [];
    for (const candidate of KeyboardScheme.SCHEMES) {
      if (ids.includes(candidate.preferenceId) && KeyboardScheme.offeredBy(candidate, edition)) {
        enabled.push(candidate);
      }
    }
    return enabled.length === 0 ? [KeyboardScheme.fallback(edition)] : enabled;
  }

  /**
   * 键盘「输入方式」面板里列出的方案：`schemes` 里的双拼只留一种，其余方案原样、按原顺序保留。
   *
   * 留下的那一种依次取：`selected` 本身是双拼且在 `schemes` 里时就是它；否则是偏好 `shuangpin_profile`（`profile`，缺省或不认识时按小鹤，与 `mapping` 的规整相同）对应的那一种；它不在 `schemes` 里时取 `schemes` 里第一种双拼。大多数人只用一种双拼，四种都列出来会把手写挤到第二页（#6450）；换双拼方案在设置的「双拼」子菜单里。与 Android 的 `KeyboardScheme.pickerSchemes`、iOS 的 `InputSchemePreference.pickerSchemes` 一致。
   */
  static pickerSchemes(
    schemes: SchemeDefinition[],
    selected: SchemeDefinition | null,
    profile: string | null | undefined,
  ): SchemeDefinition[] {
    let kept: SchemeDefinition | null = null;
    if (selected !== null && selected.shuangpinProfile !== null && schemes.includes(selected)) {
      kept = selected;
    } else {
      const configured: string = KeyboardScheme.normalizedProfile(profile ?? null);
      for (const candidate of schemes) {
        if (candidate.shuangpinProfile === null) {
          continue;
        }
        if (kept === null) {
          kept = candidate;
        }
        if (candidate.shuangpinProfile === configured) {
          kept = candidate;
          break;
        }
      }
    }
    return schemes.filter(
      (candidate: SchemeDefinition): boolean =>
        candidate.shuangpinProfile === null || candidate === kept,
    );
  }

  /** 从落盘的启用列表保存选中项。词典尚未就绪的方案只在界面临时隐藏，仍保留在偏好里。 */
  static pickerSelection(
    enabled: string[] | undefined,
    selected: SchemeDefinition,
  ): TouchKeyboardSchemes {
    const ids = enabled ?? KeyboardScheme.DEFAULT_ENABLED.map((scheme) => scheme.preferenceId);
    return {
      enabled: ids.includes(selected.preferenceId) ? ids : ids.concat(selected.preferenceId),
      selected: selected.preferenceId,
    };
  }

  /** Shared selection is authoritative; otherwise preserve the applied scheme or use first enabled. */
  static resolveEnabledSelection(
    applied: SchemeDefinition | null,
    selectedPreferenceId: string | null,
    enabled: SchemeDefinition[] | null,
    edition: AppEdition = AppEdition.current(),
  ): SchemeDefinition {
    const available: SchemeDefinition[] =
      enabled === null || enabled.length === 0 ? [KeyboardScheme.fallback(edition)] : enabled;
    const selected: SchemeDefinition | null = KeyboardScheme.fromPreferenceId(selectedPreferenceId);
    if (selected !== null && available.includes(selected)) {
      return selected;
    }
    if (selectedPreferenceId === null && applied !== null && available.includes(applied)) {
      return applied;
    }
    return available[0];
  }

  /** The Engine preference mapping needed when the shared picker changed the fallback. */
  static mappingForRuntimeSelection(
    applied: SchemeDefinition | null,
    selected: SchemeDefinition | null,
    currentLastChineseScheme: string | null,
    currentProfile: string | null,
  ): PreferenceMapping | null {
    if (selected === null || selected === applied) {
      return null;
    }
    const mapping: PreferenceMapping = KeyboardScheme.mapping(
      selected,
      currentLastChineseScheme,
      currentProfile,
    );
    if (selected === XIAOHE && (currentProfile === "custom" || currentProfile === "smart_abc")) {
      return {
        scheme: mapping.scheme,
        lastChineseScheme: mapping.lastChineseScheme,
        shuangpinProfile: currentProfile,
        touchKeyboardLayout: mapping.touchKeyboardLayout,
      };
    }
    return mapping;
  }

  static fromPreferences(
    scheme: string,
    profile: string | null,
    touchLayout: string,
    edition: AppEdition = AppEdition.current(),
  ): SchemeDefinition {
    // 手写写进偏好的是本版本的默认方案，见 `engineSchemeOf`；full 是全拼。
    if (
      scheme === KeyboardScheme.engineSchemeOf(HANDWRITING, edition) &&
      touchLayout === "handwriting"
    ) {
      return HANDWRITING;
    }
    if (scheme === "quanpin" && touchLayout === "nine_key") {
      return QUANPIN_NINE_KEY;
    }
    if (scheme === "quanpin" && touchLayout === "nine_key_shuangpin") {
      return NINE_KEY_SHUANGPIN;
    }
    if (scheme === "quanpin" && touchLayout === "fourteen_key") {
      return QUANPIN_FOURTEEN_KEY;
    }
    if (scheme === "quanpin" && touchLayout === "eighteen_key") {
      return QUANPIN_EIGHTEEN_KEY;
    }
    if (scheme === "japanese" && touchLayout === "nine_key") {
      return JAPANESE_NINE_KEY;
    }
    if (scheme === "shuangpin") {
      for (const candidate of KeyboardScheme.SCHEMES) {
        if (profile !== null && profile === candidate.shuangpinProfile) {
          return candidate;
        }
      }
      return XIAOHE;
    }
    for (const candidate of KeyboardScheme.SCHEMES) {
      if (
        candidate.shuangpinProfile === null &&
        candidate.engineScheme === scheme &&
        candidate.touchKeyboardLayout !== "nine_key" &&
        candidate.touchKeyboardLayout !== "fourteen_key" &&
        candidate.touchKeyboardLayout !== "eighteen_key"
      ) {
        return candidate;
      }
    }
    return KeyboardScheme.fallback(edition);
  }

  static mapping(
    scheme: SchemeDefinition,
    currentLastChineseScheme: string | null,
    currentProfile: string | null,
    edition: AppEdition = AppEdition.current(),
  ): PreferenceMapping {
    const engineScheme: string = KeyboardScheme.engineSchemeOf(scheme, edition);
    let profile: string = KeyboardScheme.normalizedProfile(currentProfile);
    if (scheme.shuangpinProfile !== null) {
      profile = scheme.shuangpinProfile;
    }
    let lastChinese: string =
      KeyboardScheme.isChineseScheme(currentLastChineseScheme) && currentLastChineseScheme !== null
        ? currentLastChineseScheme
        : KeyboardScheme.isChineseScheme(edition.defaultScheme)
          ? edition.defaultScheme
          : "quanpin";
    // 日语、韩语、越南语和藏文替换中文方案但本身不是中文方案，所以「中文」回到被它们替换掉的那个方案。
    if (KeyboardScheme.isChineseScheme(engineScheme)) {
      lastChinese = engineScheme;
    }
    return {
      scheme: engineScheme,
      lastChineseScheme: lastChinese,
      shuangpinProfile: profile,
      touchKeyboardLayout: scheme.touchKeyboardLayout,
    };
  }

  /**
   * The Engine's runtime scheme id as the name the shared policies compare against.
   *
   * The view is handed a number by the Engine view and the policies are written in terms of the
   * scheme names the preference document uses; without this the two silently fail to match, and a
   * policy that refuses something for Japanese never refuses it at all.
   */
  static engineSchemeName(id: number): string {
    switch (id) {
      case 1:
        return "shuangpin";
      case 2:
        return "wubi";
      case 3:
        return "japanese";
      case 4:
        return "korean";
      case 5:
        return "cantonese";
      case 6:
        return "zhuyin";
      case 7:
        return "vietnamese";
      case 8:
        return "tibetan";
      case 9:
        return "stroke";
      default:
        return "quanpin";
    }
  }

  /** Handwriting is a Chinese typing face, not the English, symbol or local-utility keyboard. */
  static usesHandwritingFace(
    scheme: SchemeDefinition,
    english: boolean,
    symbols: boolean,
    localMode: string,
  ): boolean {
    return (
      scheme.touchKeyboardLayout === "handwriting" && !english && !symbols && localMode === "none"
    );
  }

  /** Local utilities take literal alphabetic keys even when the saved touch layout is nine-key. */
  static usesNineKeyFace(nineKey: boolean, localMode: string): boolean {
    return nineKey && localMode === "none";
  }

  /** `nine_key` 与九键双拼共用九宫格外框；后者只是引擎的组码方式不同。 */
  static isNineKeyLayout(layout: string): boolean {
    return layout === "nine_key" || layout === "nine_key_shuangpin";
  }

  /**
   * 这个方案在手机上按哪种字母键布局画：全拼看方案自己的布局，双拼看独立的 `touch_shuangpin_layout`，五笔看独立的 `touch_wubi_layout`（只有 26 键和 14 键）。手写方案不画字母键，照它自己的布局。2in1 的回落由调用方决定。
   */
  static letterLayout(
    scheme: SchemeDefinition,
    shuangpinLayout: string,
    wubiLayout: string,
  ): string {
    if (scheme.touchKeyboardLayout === "handwriting") return scheme.touchKeyboardLayout;
    if (scheme.engineScheme === "shuangpin") return shuangpinLayout;
    if (scheme.engineScheme === "wubi") {
      return wubiLayout === "fourteen_key" ? "fourteen_key" : "twenty_six_key";
    }
    return scheme.touchKeyboardLayout;
  }

  /** 14 键第三排左端键这一下是不是「分词」：拼音组字中是（送 `'`），空闲时是「符」。五笔不切音节，引擎在五笔里也不收 `'`，所以五笔 14 键这个键一直是「符」。 */
  static fourteenKeySeparates(engineScheme: string, composing: boolean): boolean {
    return composing && engineScheme !== "wubi";
  }

  /** 会话真正交给引擎的网格：全拼和双拼照键面要的网格；五笔只接受 14 键；其他方案（日文有自己的假名九宫格）引擎会拒绝，一律不开。 */
  static acceptedKeyGrid(engineScheme: string, grid: number): number {
    if (engineScheme === "quanpin" || engineScheme === "shuangpin") return grid;
    if (engineScheme === "wubi" && grid === KeyGrid.FOURTEEN_KEY) return grid;
    return KeyGrid.NONE;
  }

  /** 是否画 14 键键面：布局是 14 键（视图已按形态和编辑框排除了 2in1、密码框和网址框），且英文和本地模式都没有接管按键。英文画 26 键 QWERTY，切回中文恢复 14 键，布局偏好不变。 */
  static usesFourteenKeyFace(fourteenKey: boolean, english: boolean, localMode: string): boolean {
    return fourteenKey && !english && localMode === "none";
  }

  /** 中文全拼和双拼的触屏字母页用分词替代 Shift；英文、符号和本地模式保留大小写。`shiftKept` 只控制全拼是否保留 ⇧。 */
  static usesQuanpinSeparator(
    scheme: SchemeDefinition,
    touch: boolean,
    english: boolean,
    symbols: boolean,
    localMode: string,
    shiftKept: boolean = false,
  ): boolean {
    const pinyinScheme = scheme.preferenceId === "quanpin" || scheme.engineScheme === "shuangpin";
    return (
      pinyinScheme &&
      touch &&
      !english &&
      !symbols &&
      localMode === "none" &&
      (scheme.engineScheme === "shuangpin" || !shiftKept)
    );
  }

  /**
   * 英文 26 键字母层的底行在空格左边另放独立句点：123 | 符 | . | 空格 | , | 中 | 回车，与 iOS、Android 一致。26 键一族的标准底行（中文各方案、韩文、越南语、藏文、日语罗马字）现在在同一位置也有句号，`TouchLayoutStylePolicy.designRow` 不再靠这个判定区分排法；它只说明此刻画的是英文 26 键底行。
   *
   * @param english 当前是英文模式
   * @param commaSecondaryPeriod 底行是 26 键字母层那一行（`designRowUsesCommaSecondaryPeriod`）
   */
  static designRowHasEnglishPeriod(english: boolean, commaSecondaryPeriod: boolean): boolean {
    return english && commaSecondaryPeriod;
  }

  /**
   * 触屏 26 键字母层使用 123 | 符 | 空格 | ， | 中/英 | 回车这一族底行，长按逗号输入句号（标准底行在空格左边另有句号或句点：123 | 符 | 。 | 空格 | ， | 中/英 | 回车，中英文和各语言相同）；14 键和大千注音保留独立逗号句号。只用于设计底行，九键、笔画、手写和假名网格沿用各自底行。
   *
   * @param rulesScheme 按键实际交给的方案（`SchemeCompositionPolicy.selectedRulesScheme`），英文和本地模式下不是注音
   */
  static designRowUsesCommaSecondaryPeriod(
    rulesScheme: number,
    fourteenKeyFace: boolean,
    symbols: boolean,
  ): boolean {
    return !symbols && !fourteenKeyFace && rulesScheme !== SchemeTraits.ZHUYIN;
  }

  /**
   * 这个布局要引擎开哪种网格：全拼的九键、14 键和 18 键，双拼独立偏好的 14 键和 18 键，以及五笔独立偏好的 14 键各开各的，其余（含日语九键，它有自己的假名网格）不开。
   *
   * 2in1 有实体键盘，不提供 14 键和 18 键（`offeredSchemes` 把它们滤掉），同步过来的 `fourteen_key`、`eighteen_key` 在 2in1 上画 26 键，所以也不开对应网格；九键在 2in1 上的行为不在这里改变。
   */
  static keyGrid(
    layout: string,
    engineScheme: string,
    desktop: boolean,
    shuangpinLayout: string = "twenty_six_key",
    wubiLayout: string = "twenty_six_key",
  ): number {
    if (engineScheme === "shuangpin" && !desktop && layout !== "handwriting") {
      if (shuangpinLayout === "fourteen_key") return KeyGrid.FOURTEEN_KEY;
      if (shuangpinLayout === "eighteen_key") return KeyGrid.EIGHTEEN_KEY_SHUANGPIN;
      return KeyGrid.NONE;
    }
    // 五笔 14 键与全拼 14 键同一种网格（2），引擎按五笔方案把组码展开成码表；五笔没有 18 键。
    if (engineScheme === "wubi") {
      return wubiLayout === "fourteen_key" && !desktop && layout !== "handwriting"
        ? KeyGrid.FOURTEEN_KEY
        : KeyGrid.NONE;
    }
    if (engineScheme !== "quanpin") return KeyGrid.NONE;
    if (layout === "nine_key") {
      return KeyGrid.NINE_KEY;
    }
    if (layout === "nine_key_shuangpin") {
      return KeyGrid.NINE_KEY_SHUANGPIN;
    }
    if (layout === "fourteen_key" && !desktop) return KeyGrid.FOURTEEN_KEY;
    return layout === "eighteen_key" && !desktop ? KeyGrid.EIGHTEEN_KEY : KeyGrid.NONE;
  }

  private static isChineseScheme(value: string | null): boolean {
    return value !== null && SchemeTraits.isChinese(SchemeTraits.fromName(value));
  }

  private static normalizedProfile(value: string | null): string {
    if (
      value === "ziranma" ||
      value === "microsoft" ||
      value === "shoudao" ||
      value === "custom" ||
      value === "smart_abc" ||
      value === "sogou" ||
      value === "jiajia" ||
      value === "ziguang" ||
      value === "guobiao"
    ) {
      return value;
    }
    return "xiaohe";
  }
}
