import type {
  PunctuationMode,
  PunctuationPreferences,
  QuoteStyle,
  BracketStyle,
} from "./punctuation-preferences";

export type PunctuationSwitch =
  | "smart_punctuation"
  | "smart_punctuation_repeat"
  | "smart_punctuation_space_convert"
  | "smart_punctuation_direct_digit"
  | "smart_punctuation_direct_letter"
  | "paired_punctuation"
  | "caps_lock_ascii_punctuation"
  | "enumeration_comma_backslash"
  | "enumeration_comma_slash";

type PunctuationText = readonly [chinese: string, english: string];

export type PunctuationSwitchCopy = readonly [PunctuationSwitch, PunctuationText, PunctuationText];

export const smartPunctuation: PunctuationSwitchCopy = [
  "smart_punctuation",
  ["智能标点", "Smart punctuation"],
  [
    "中文标点模式下，字母或数字后的 , . : 自动使用英文标点",
    "In Chinese punctuation mode, commas, periods and colons after a letter or number use the English form.",
  ],
];

/** 「智能标点」的细分选项，紧接在它之后列出。 */
export const smartPunctuationRefinements: readonly PunctuationSwitchCopy[] = [
  [
    "smart_punctuation_repeat",
    ["重复标点转中文", "Repeat to use Chinese punctuation"],
    [
      "智能标点输出英文标点后，2 秒内再次输入同一标点时替换为中文标点",
      "Within two seconds of typing English punctuation with smart punctuation, type it again to use the Chinese form.",
    ],
  ],
  [
    "smart_punctuation_space_convert",
    ["中文标点后按空格转换", "Space converts Chinese punctuation"],
    [
      "刚输入中文标点后按空格，转换为对应英文标点",
      "After typing Chinese punctuation, press Space to change it to English punctuation.",
    ],
  ],
  [
    "smart_punctuation_direct_digit",
    ["数字后直出", "English punctuation after numbers"],
    [
      "数字后输入逗号、句点或冒号时保留 ASCII 标点",
      "Use English commas, periods and colons after numbers.",
    ],
  ],
  [
    "smart_punctuation_direct_letter",
    ["字母后直出", "English punctuation after letters"],
    [
      "字母后输入逗号、句点或冒号时保留 ASCII 标点",
      "Use English commas, periods and colons after letters.",
    ],
  ],
];

export const pairedPunctuation: PunctuationSwitchCopy = [
  "paired_punctuation",
  ["成对标点自动补全", "Complete paired punctuation"],
  [
    "输入左侧符号时自动补全右侧符号，并将光标置于中间",
    "Typing an opening mark inserts the closing mark and places the cursor between them.",
  ],
];

/** 只在报告大写锁定状态的宿主上显示（`HostCapabilities.caps_lock_punctuation`）。 */
export const capsLockPunctuation: PunctuationSwitchCopy = [
  "caps_lock_ascii_punctuation",
  ["大写锁定时使用英文标点", "Use English punctuation with Caps Lock"],
  [
    "大写锁定打开时，中文输入下的标点使用英文标点；正在组字或固定中文标点时不变",
    "When Caps Lock is on, use English punctuation in Chinese mode, except during composition or when Chinese punctuation is locked.",
  ],
];

/** 「顿号自定义」两个开关，至少留一个（是唯一开着的那个时开关变灰，见 `PunctuationSection`）。 */
export const enumerationCommaSwitches: readonly PunctuationSwitchCopy[] = [
  [
    "enumeration_comma_backslash",
    ["顿号自定义 \\", "Enumeration comma on backslash"],
    [
      "中文标点下 \\ 键输出顿号「、」；至少保留一个顿号键",
      "In Chinese punctuation mode, backslash types the enumeration comma 、. Keep at least one enumeration comma key enabled.",
    ],
  ],
  [
    "enumeration_comma_slash",
    ["顿号自定义 /", "Enumeration comma on slash"],
    [
      "中文标点下 / 键输出顿号「、」；没有组字时 / 仍打开命令模式，其余位置出顿号",
      "In Chinese punctuation mode, slash types the enumeration comma 、. Outside composition, slash still opens command mode.",
    ],
  ],
];

/** 桌面「标点」选择的选项，把「中文标点」开关和「固定标点」合成一行；取值的含义见 `PunctuationMode`。 */
export const punctuationModeOptions: readonly { value: PunctuationMode; label: PunctuationText }[] =
  [
    { value: "chinese", label: ["中文标点", "Chinese punctuation"] },
    { value: "english", label: ["英文标点", "English punctuation"] },
    {
      value: "always_chinese",
      label: ["始终中文标点（英文模式也用）", "Always Chinese, including in English mode"],
    },
    { value: "always_english", label: ["始终英文标点", "Always English"] },
  ];

export const punctuationLockOptions: readonly {
  value: NonNullable<PunctuationPreferences["punctuation_lock"]>;
  label: PunctuationText;
}[] = [
  { value: "follow", label: ["跟随中英文状态", "Follow input mode"] },
  { value: "chinese", label: ["始终使用中文标点", "Always use Chinese punctuation"] },
  { value: "english", label: ["始终使用英文标点", "Always use English punctuation"] },
];

export const quoteStyleOptions: readonly { value: QuoteStyle; label: PunctuationText }[] = [
  { value: "curly", label: ["弯引号 “ ” ‘ ’", "Curly quotes “ ” ‘ ’"] },
  { value: "corner", label: ["直角引号 「 」『 』", "Corner quotes 「 」『 』"] },
  {
    value: "corner_when_traditional",
    label: ["繁体输出时用直角引号", "Corner quotes for Traditional Chinese"],
  },
];

export const bracketStyleOptions: readonly { value: BracketStyle; label: PunctuationText }[] = [
  { value: "solid", label: ["实心 【 】", "Solid 【 】"] },
  { value: "hollow", label: ["空心 〖 〗", "Hollow 〖 〗"] },
];
