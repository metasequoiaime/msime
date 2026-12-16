import type { ReactNode } from "react";
import { MoreOptions } from "../core/platform-controls";
import { SelectRow } from "./select-row";
import { SwitchRow } from "./switch-row";
import { useSettingsText } from "./settings-language";
import {
  translationLanguageName,
  type TranslationLanguage,
  type TranslationLanguageOption,
  type TranslationSecondaryLanguage,
  type TranslationSecondaryLanguageOption,
} from "./translation-language-helpers";
export type {
  TranslationLanguage,
  TranslationLanguageOption,
  TranslationSecondaryLanguage,
  TranslationSecondaryLanguageOption,
} from "./translation-language-helpers";

/** 候选词翻译的范围，取值与 `crates/client-core` 的 `CandidateTranslationScope` 相同。 */
export type CandidateTranslationScope = "highlighted" | "all";

/** 文档里没有这个键（旧版本写的）或值不认识时按「仅当前高亮」读，与共享 Rust 的反序列化一致。 */
export function candidateTranslationScope(value: unknown): CandidateTranslationScope {
  return value === "all" ? "all" : "highlighted";
}

export interface CandidateTranslationOptionsSectionProps {
  enabled: boolean;
  targetLanguage: TranslationLanguage;
  secondaryLanguage: TranslationSecondaryLanguage | null;
  candidateGlossLanguagesEnabled: boolean;
  visibleLanguages: readonly TranslationLanguageOption[];
  visibleSecondaryLanguages: readonly TranslationSecondaryLanguageOption[];
  showSecondaryLanguage: boolean;
  showAccountTranslation: boolean;
  accountTranslation: boolean;
  onEnabledChange: (enabled: boolean) => void;
  onTargetLanguageChange: (language: TranslationLanguage) => void;
  onSecondaryLanguageChange: (language: TranslationSecondaryLanguage) => void;
  onAccountTranslationChange: (enabled: boolean) => void;
  /** 「翻译范围」：只翻译当前高亮的候选，还是当前页全部候选。缺省按「仅当前高亮」。 */
  scope?: CandidateTranslationScope;
  /** 不传时不画「翻译范围」这一行。 */
  onScopeChange?: (scope: CandidateTranslationScope) => void;
  /** 候选释义里显示词性标记；只在宿主消费这个偏好时传入（当前只有 macOS）。 */
  showPos?: boolean;
  /** 候选释义只显示第一条；只在宿主消费这个偏好时传入（当前只有 macOS）。 */
  singleSense?: boolean;
  onShowPosChange?: (enabled: boolean) => void;
  onSingleSenseChange?: (enabled: boolean) => void;
  /** `phone` 是 HarmonyOS 手机的「翻译」组：开关注明它显示哪种语言，目标行是普通的「翻译目标语言」选项，`beforeMore` 紧随其后，第二语言和账号相关的行收进「更多选项」折叠区。`default` 布局只把第二种语言收进「更多选项」；账号开关留在外面，因为在 Android 上它是唯一的在线翻译来源。 */
  layout?: "default" | "phone";
  /** 绘制在目标语言之后、折叠区之前的行：`phone` 布局放离线释义开关，桌面「候选释义」标签放「显示读音」。 */
  beforeMore?: ReactNode;
}

/** Candidate translation enablement and language choices shared by desktop and mobile settings. */
export function CandidateTranslationOptionsSection({
  enabled,
  targetLanguage,
  secondaryLanguage,
  candidateGlossLanguagesEnabled,
  visibleLanguages,
  visibleSecondaryLanguages,
  showSecondaryLanguage,
  showAccountTranslation,
  accountTranslation,
  onEnabledChange,
  onTargetLanguageChange,
  onSecondaryLanguageChange,
  onAccountTranslationChange,
  scope = "highlighted",
  onScopeChange,
  showPos,
  singleSense,
  onShowPosChange,
  onSingleSenseChange,
  layout = "default",
  beforeMore,
}: CandidateTranslationOptionsSectionProps) {
  const text = useSettingsText();
  const phone = layout === "phone";
  // 完整列表里的语言名称不带「已保存」标记；手机列表会给已不再提供的已保存选项加上这个标记。
  const enabledRow = (
    <SwitchRow
      title={text("候选词翻译", "Translate candidates")}
      description={
        phone
          ? text(
              `在候选词下方显示${translationLanguageName(targetLanguage, "zh-CN")}释义`,
              `Show ${translationLanguageName(targetLanguage, "en")} translations below candidates.`,
            )
          : text(
              "为当前候选请求翻译结果并显示在候选行",
              "Request and display translations for the current candidates.",
            )
      }
      checked={enabled}
      onChange={onEnabledChange}
    />
  );
  // 范围只管候选词翻译（翻译服务和为它查的离线词典），「显示英文释义」的离线释义照旧每个候选都有。候选词翻译关着时置灰，已存的值不动。
  const scopeRow = onScopeChange && (
    <SelectRow
      title={text("翻译范围", "Translation scope")}
      description={text(
        "仅当前高亮：只翻译高亮的候选，高亮移动时译文跟着走；离线英文释义不受影响",
        "When set to Highlighted only, translations follow the highlighted candidate. Offline English definitions are unaffected.",
      )}
      aria-label={text("候选词翻译范围", "Candidate translation scope")}
      disabled={!enabled}
      value={scope}
      onChange={(event) => onScopeChange(candidateTranslationScope(event.target.value))}
    >
      <option value="highlighted">{text("仅当前高亮", "Highlighted only")}</option>
      <option value="all">{text("全部", "All candidates")}</option>
    </SelectRow>
  );
  const targetRow = (
    <SelectRow
      title={
        phone
          ? text("翻译目标语言", "Translation target language")
          : text("目标语言", "Target language")
      }
      aria-label={text("候选词翻译目标语言", "Candidate translation target language")}
      disabled={!candidateGlossLanguagesEnabled}
      value={targetLanguage}
      onChange={(event) => onTargetLanguageChange(event.target.value as TranslationLanguage)}
    >
      {visibleLanguages.map(([value, label]) => (
        <option key={value} value={value}>
          {label}
        </option>
      ))}
    </SelectRow>
  );
  const secondaryRow = showSecondaryLanguage && (
    <SelectRow
      title={text("第二种语言", "Second language")}
      description={text(
        "候选词下方可同时显示第二种释义",
        "Show a second translation below each candidate.",
      )}
      aria-label={text("候选词翻译第二种语言", "Candidate translation second language")}
      disabled={!candidateGlossLanguagesEnabled}
      value={secondaryLanguage ?? ""}
      onChange={(event) =>
        onSecondaryLanguageChange(event.target.value as TranslationSecondaryLanguage)
      }
    >
      {visibleSecondaryLanguages.map(([value, label]) => (
        <option key={value || "none"} value={value}>
          {label}
        </option>
      ))}
    </SelectRow>
  );
  const accountRow = showAccountTranslation && (
    <SwitchRow
      title={text("使用水杉账号翻译候选词", "Translate candidates with your Metasequoia account")}
      description={text(
        "当前页的中文候选词会发送到 api.msime.app；匿名账号在 Linux 安装后的用户初始化中自动注册；不开启则不联网翻译",
        "Sends Chinese candidates on the current page to api.msime.app. Linux registers an anonymous account during user setup. Turn this off to disable account-based translation.",
      )}
      disabled={!enabled}
      checked={accountTranslation}
      onChange={onAccountTranslationChange}
    />
  );
  // 「显示词性」和「只显示单条释义」是释义的子行：没有任何释义来源打开时没有释义可整理，两行不出现，已存的值不动。
  const glossDisplayRows = candidateGlossLanguagesEnabled && (
    <>
      {onShowPosChange && (
        <SwitchRow
          title={text("显示词性", "Show parts of speech")}
          description={text(
            "显示译文中的 n.、v. 等词性标记，关闭后仅显示释义",
            "Show labels such as n. and v. Turn this off to display only the definitions.",
          )}
          checked={showPos ?? true}
          onChange={onShowPosChange}
        />
      )}
      {onSingleSenseChange && (
        <SwitchRow
          title={text("只显示单条释义", "Show only the first definition")}
          description={text(
            "每个候选只显示第一条译文释义；Ctrl+Enter 仍可选择全部释义上屏",
            "Show only the first definition for each candidate. Ctrl+Enter still lets you choose all definitions to commit.",
          )}
          checked={singleSense ?? false}
          onChange={onSingleSenseChange}
        />
      )}
    </>
  );
  if (phone)
    return (
      <>
        {enabledRow}
        {scopeRow}
        {targetRow}
        {glossDisplayRows}
        {beforeMore}
        {(secondaryRow || accountRow) && (
          <MoreOptions>
            {secondaryRow}
            {accountRow}
          </MoreOptions>
        )}
      </>
    );
  return (
    <>
      {enabledRow}
      {scopeRow}
      {targetRow}
      {glossDisplayRows}
      {beforeMore}
      {accountRow}
      {secondaryRow && <MoreOptions>{secondaryRow}</MoreOptions>}
    </>
  );
}
