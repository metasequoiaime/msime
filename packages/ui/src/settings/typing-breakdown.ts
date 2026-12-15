import { withUnknown, type TypingBreakdown } from "./typing-speed";
import type { SettingsText } from "./settings-language";

type StatisticsBreakdownSource = {
  total: number;
  days: Record<string, number>;
  detail?: Partial<TypingBreakdown>;
  dailyDetails?: Record<string, Partial<TypingBreakdown>>;
};

export function scopedBreakdown(
  statistics: StatisticsBreakdownSource,
  keys: string[] | null,
): TypingBreakdown {
  if (keys === null) return withUnknown(statistics.detail, statistics.total);
  const result: TypingBreakdown = { characters: {}, sources: {} };
  for (const key of keys) {
    const detail = withUnknown(statistics.dailyDetails?.[key], statistics.days[key] ?? 0);
    for (const [id, value] of Object.entries(detail.characters))
      result.characters[id] = (result.characters[id] ?? 0) + value;
    for (const [id, value] of Object.entries(detail.sources))
      result.sources[id] = (result.sources[id] ?? 0) + value;
  }
  return result;
}

/** 整体中带标签的一部分，即统计概览图表绘制的单元。 */
export type BreakdownShare = { title: string; count: number };

function count(values: Record<string, number>, key: string): number {
  const value = values[key];
  return typeof value === "number" && Number.isFinite(value) ? Math.max(0, value) : 0;
}

/** 按给定顺序保留非空的分组。 */
function shares(groups: [string, number][]): BreakdownShare[] {
  return groups.filter(([, value]) => value > 0).map(([title, value]) => ({ title, count: value }));
}

/**
 * 统计概览上的「输入构成」：汉字、英文、符号（数字、标点和符号）、表情，以及「其他」（其他文字加上未分类的剩余部分）。只列出有字符的分组。分组方式与 Android 的 `TypingStatisticsSummary.composition` 一致。
 */
export function summaryComposition(
  characters: Record<string, number>,
  text: SettingsText = (chinese) => chinese,
): BreakdownShare[] {
  return shares([
    [text("汉字", "Han characters"), count(characters, "han")],
    [text("英文", "Latin letters"), count(characters, "latin")],
    [
      text("符号", "Symbols"),
      count(characters, "number") + count(characters, "punctuation") + count(characters, "symbol"),
    ],
    [text("表情", "Emoji"), count(characters, "emoji")],
    [text("其他", "Other"), count(characters, "otherLetter") + count(characters, "unknown")],
  ]);
}

/** 不属于文字输入方式的来源：AI 改写、回复建议和未分类的剩余部分。 */
const notInputMethods = new Set([
  "nineKey",
  "fourteenKey",
  "eighteenKey",
  "voice",
  "handwriting",
  "unknown",
  "ai",
  "reply",
]);

/**
 * 统计概览上的「输入方式」：26 键（九宫格和 14 键以外的所有键盘方案）、14 键、9 键、语音和手写。AI 改写、回复和未分类字符不算输入方式，不计入。分组方式与 Android 的 `TypingStatisticsSummary.methods` 一致。
 */
export function summaryMethods(
  sources: Record<string, number>,
  text: SettingsText = (chinese) => chinese,
): BreakdownShare[] {
  const full = Object.keys(sources)
    .filter((key) => !notInputMethods.has(key))
    .reduce((sum, key) => sum + count(sources, key), 0);
  return shares([
    [text("26 键", "26-key"), full],
    [text("14 键", "14-key"), count(sources, "fourteenKey")],
    [text("18 键", "18-key"), count(sources, "eighteenKey")],
    [text("9 键", "9-key"), count(sources, "nineKey")],
    [text("语音", "Voice"), count(sources, "voice")],
    [text("手写", "Handwriting"), count(sources, "handwriting")],
  ]);
}
