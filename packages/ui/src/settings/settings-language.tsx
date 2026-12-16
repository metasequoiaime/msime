import { createContext, useContext } from "react";
import type { SettingsPageId } from "./settings-page-registry";

export type SettingsLanguage = "zh-CN" | "en";
export type SettingsText = (chinese: string, translated: string) => string;
export const SettingsLanguageContext = createContext<SettingsLanguage>("zh-CN");

/** 由宿主读取系统语言；其他宿主和尚无资源的语言继续使用简体中文。 */
export function settingsLanguage(tag: unknown): SettingsLanguage {
  return typeof tag === "string" && /^en(?:-[a-z0-9]{2,8})*$/i.test(tag.trim()) ? "en" : "zh-CN";
}

export function useSettingsText(): SettingsText {
  const english = useContext(SettingsLanguageContext) === "en";
  return (chinese: string, translated: string) => (english ? translated : chinese);
}

const englishPageTitles: Record<SettingsPageId, string> = {
  home: "Metasequoia IME",
  input: "Input",
  expression: "Punctuation & Translation",
  shortcuts: "Shortcuts",
  dictionary: "Dictionaries",
  skin: "Themes",
  appearance: "Candidate Window",
  "floating-toolbar": "Floating Toolbar",
  "screen-keyboard": "On-screen Keyboard",
  voice: "Voice Input",
  handwriting: "Handwriting",
  tools: "Clipboard",
  "typing-statistics": "Typing Stats",
  plugins: "Plugins",
  ai: "AI",
  account: "Account & Sync",
  community: "Community",
  developer: "Maintenance & Diagnostics",
  feedback: "Help & Feedback",
  about: "About",
  chat: "AI Chat",
  vocabulary: "Vocabulary Practice",
  help: "Help",
  "usage-reporting": "What Gets Sent",
  mcp: "Connect AI Assistant",
  privacy: "Privacy",
  "blocked-authors": "Blocked Authors",
  "try-keyboard": "Try Keyboard",
};

const englishMobileTitles: Partial<Record<SettingsPageId, string>> = {
  expression: "Expression",
  skin: "Skins",
  appearance: "Candidate Bar",
  "screen-keyboard": "Keyboard",
  "typing-statistics": "Stats",
  account: "Me",
  developer: "Developer Options",
  feedback: "Feedback",
};

export function englishSettingsPageTitle(
  page: SettingsPageId,
  mobile: boolean,
  keyboardAndHandwriting: boolean,
): string {
  if (page === "screen-keyboard" && keyboardAndHandwriting) return "Keyboard & Handwriting";
  return (mobile ? englishMobileTitles[page] : undefined) ?? englishPageTitles[page];
}
