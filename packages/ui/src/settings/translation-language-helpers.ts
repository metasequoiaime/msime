import type { SettingsLanguage } from "./settings-language";

export type TranslationLanguage = "en" | "fr" | "ja" | "es" | "ru" | "de" | "ko";
export type TranslationSecondaryLanguage = TranslationLanguage | "";
export type TranslationLanguageOption = readonly [TranslationLanguage, string];
export type TranslationSecondaryLanguageOption = readonly [TranslationSecondaryLanguage, string];

export const translationLanguages: [TranslationLanguage, string][] = [
  ["en", "英语"],
  ["fr", "法语"],
  ["ja", "日语"],
  ["es", "西班牙语"],
  ["ru", "俄语"],
  ["de", "德语"],
  ["ko", "韩语"],
];

const englishLanguageNames: Record<TranslationLanguage, string> = {
  en: "English",
  fr: "French",
  ja: "Japanese",
  es: "Spanish",
  ru: "Russian",
  de: "German",
  ko: "Korean",
};

export function translationLanguageName(
  value: TranslationLanguage,
  language: SettingsLanguage,
): string {
  return language === "en"
    ? (englishLanguageNames[value] ?? value)
    : (translationLanguages.find(([code]) => code === value)?.[1] ?? value);
}

export const translationSecondaryLanguages: [TranslationSecondaryLanguage, string][] = [
  ["", "不显示第二种语言"],
  ...translationLanguages,
];

export const mobileTranslationLanguages = translationLanguages.filter(([value]) => value !== "ru");

function englishTranslationLabels<T extends TranslationSecondaryLanguage>(
  choices: readonly (readonly [T, string])[],
  mobile: boolean,
): [T, string][] {
  return choices.map(([value]) => [
    value,
    value === ""
      ? "No second language"
      : value === "ru" && mobile
        ? "Russian (saved)"
        : translationLanguageName(value, "en"),
  ]);
}

export function translationLanguageChoices(
  mobile: boolean,
  translationTargetLanguage: TranslationLanguage,
  translationSecondaryLanguage: TranslationSecondaryLanguage,
  language: SettingsLanguage = "zh-CN",
) {
  const visibleTranslationLanguages = mobile
    ? [...mobileTranslationLanguages]
    : translationLanguages;
  if (
    mobile &&
    translationTargetLanguage === "ru" &&
    !visibleTranslationLanguages.some(([value]) => value === "ru")
  ) {
    visibleTranslationLanguages.push(["ru", "俄语（已保存）"]);
  }
  const visibleSecondaryLanguages = mobile
    ? [
        ["", "不显示第二种语言"] as ["", string],
        ...mobileTranslationLanguages,
        ...(translationSecondaryLanguage === "ru"
          ? [["ru", "俄语（已保存）"] as ["ru", string]]
          : []),
      ]
    : translationSecondaryLanguages;
  return language === "en"
    ? {
        visibleTranslationLanguages: englishTranslationLabels(visibleTranslationLanguages, mobile),
        visibleSecondaryLanguages: englishTranslationLabels(visibleSecondaryLanguages, mobile),
      }
    : { visibleTranslationLanguages, visibleSecondaryLanguages };
}
