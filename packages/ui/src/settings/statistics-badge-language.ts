import { badgeToast, caption, unlocked, type AchievementSummary } from "./typing-summary";
import type { SettingsLanguage } from "./settings-language";

type BadgeCopy = {
  glyph: string;
  title: string;
  description: (target: number) => string;
  unit?: string;
};

const number = (value: number) => value.toLocaleString("en");
const totalCharacters = (target: number) => `Type ${number(target)} characters in total`;
const streak = (target: number) => `Type for ${number(target)} days in a row`;

/** 用宿主的稳定徽章 ID 和门槛展示英文；新版本宿主增加的徽章沿用原附带文案。 */
const englishBadges = new Map<string, BadgeCopy>([
  [
    "chars_10k",
    { glyph: "10K", title: "First 10,000", description: totalCharacters, unit: "character" },
  ],
  [
    "chars_100k",
    { glyph: "100K", title: "100,000 Characters", description: totalCharacters, unit: "character" },
  ],
  [
    "chars_1m",
    { glyph: "1M", title: "One Million", description: totalCharacters, unit: "character" },
  ],
  ["streak_7", { glyph: "7", title: "One Week", description: streak, unit: "day" }],
  ["streak_30", { glyph: "30", title: "30-Day Streak", description: streak, unit: "day" }],
  ["streak_100", { glyph: "100", title: "100-Day Streak", description: streak, unit: "day" }],
  [
    "speed_60",
    {
      glyph: "60",
      title: "Fast Fingers",
      description: (target) => `Average ${target} characters per minute`,
    },
  ],
  [
    "accuracy_90",
    {
      glyph: "✓",
      title: "On Target",
      description: (target) => `Choose the first candidate more than ${target}% of the time`,
    },
  ],
  [
    "sentence_1000",
    {
      glyph: "S",
      title: "Full Sentences",
      description: (target) => `Enter ${number(target)} full sentences`,
      unit: "sentence",
    },
  ],
  [
    "night_owl",
    {
      glyph: "Zz",
      title: "Night Owl",
      description: (target) => `Type ${number(target)} characters late at night`,
      unit: "character",
    },
  ],
  ["early_bird", { glyph: "AM", title: "Early Bird", description: () => "Type before 6 a.m." }],
  [
    "shuangpin_10k",
    {
      glyph: "2P",
      title: "Double Pinyin",
      description: (target) => `Type ${number(target)} characters with Double Pinyin`,
      unit: "character",
    },
  ],
  [
    "handwriting_500",
    {
      glyph: "Pen",
      title: "Calligrapher",
      description: (target) => `Write ${number(target)} characters by hand`,
      unit: "character",
    },
  ],
  [
    "voice_1h",
    {
      glyph: "Mic",
      title: "Voice Typist",
      description: (target) => `Use voice input for ${target} minutes`,
      unit: "minute",
    },
  ],
  [
    "words_50",
    {
      glyph: "W",
      title: "Word Builder",
      description: (target) => `Add ${target} custom words`,
      unit: "custom word",
    },
  ],
  [
    "skins_5",
    {
      glyph: "Skin",
      title: "Style Explorer",
      description: (target) => `Try ${target} themes`,
      unit: "theme",
    },
  ],
]);

export function statisticsBadgeCopy(badge: AchievementSummary, language: SettingsLanguage) {
  const english = language === "en" ? englishBadges.get(badge.id) : undefined;
  const on = unlocked(badge);
  const state = language === "en" ? (on ? "Unlocked" : "Locked") : on ? "已解锁" : "未解锁";
  if (!english) {
    const localizedCaption = caption(badge);
    return {
      glyph: badge.glyph,
      title: badge.title,
      caption: localizedCaption,
      label: `${badge.title}${language === "en" ? `, ${state}, ` : `，${state}，`}${localizedCaption}`,
      toast:
        language === "en"
          ? `${on ? "Unlocked " : ""}${badge.title} · ${localizedCaption}`
          : badgeToast(badge),
    };
  }
  const description = english.description(badge.target);
  const missing = Math.max(0, badge.target - badge.current);
  const remaining =
    !on && english.unit && missing > 0
      ? `${number(missing)} more ${english.unit}${missing === 1 ? "" : "s"}`
      : description;
  return {
    glyph: english.glyph,
    title: english.title,
    caption: remaining,
    label: `${english.title}, ${state}, ${remaining}`,
    toast: on ? `Unlocked ${english.title} · ${description}` : `${english.title} · ${remaining}`,
  };
}
