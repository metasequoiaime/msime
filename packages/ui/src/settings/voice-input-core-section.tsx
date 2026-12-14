import { useSettingsText } from "./settings-language";
import type { ReactNode } from "react";
import { GroupList } from "../core/platform-controls";
import { ASR_PROVIDER_OPTIONS } from "../voice/voice-provider-options";
import {
  MOBILE_VOICE_LANGUAGES,
  VoiceLanguageOptions,
  mobileVoiceLanguageOf,
  mobileVoiceLanguageSupported,
  mobileVoiceLanguageValue,
} from "../voice/voice-language-options";
import { VoiceProviderRow } from "./voice-provider-row";
import { useOptionalSettingsForm } from "./settings-form-context";
import { harmonyIsHuawei, harmonyOsName } from "./label-helpers";
import { SelectRow } from "./select-row";
import { SwitchRow } from "./switch-row";
import { TextInputRow } from "./text-input-row";

export interface VoiceInputCoreSectionProps {
  enabled: boolean;
  provider: string;
  language: string;
  showProviderSettings: boolean;
  systemVoice: boolean;
  macos: boolean;
  harmony: boolean;
  android: boolean;
  /** 提供「Windows 系统识别」（SAPI 听写）。 */
  windows?: boolean;
  localVoiceAvailable: boolean;
  nativeVoicePlatform: boolean;
  harmonyUnsupportedAsr: boolean;
  onEnabledChange: (enabled: boolean) => void;
  onProviderChange: (provider: string) => void;
  onLanguageChange: (language: string) => void;
  /** 不画识别语言：当前服务的识别请求不读它（macOS 和 Windows 上的豆包）。值照旧保存、照旧上云。 */
  hideLanguage?: boolean;
  /** 紧跟在识别服务选择后面的行，例如桌面的「服务配置 ›」。 */
  serviceRow?: ReactNode;
  /** 识别语言后面、同一组里的行，例如桌面的自动添加标点和边说边显示。 */
  children?: ReactNode;
}

export type VoiceInputServiceRowsProps = Omit<
  VoiceInputCoreSectionProps,
  "language" | "systemVoice" | "onLanguageChange" | "hideLanguage" | "serviceRow" | "children"
>;

/** 语音输入总开关和识别服务选择，不带分组：大多数宿主上由识别分组容纳它们，HarmonyOS 手机上由识别服务分组容纳。 */
export function VoiceInputServiceRows({
  enabled,
  provider,
  showProviderSettings,
  macos,
  harmony,
  android,
  windows = false,
  localVoiceAvailable,
  nativeVoicePlatform,
  harmonyUnsupportedAsr,
  onEnabledChange,
  onProviderChange,
}: VoiceInputServiceRowsProps) {
  // 系统识别器（鸿蒙上即 CoreSpeechKit）只有带 HMS 的华为设备才有；非华为的 OpenHarmony 设备（KaihongOS 等）
  // 不画这个选项，写死的「HarmonyOS」也换成设备自报的系统名。
  const host = useOptionalSettingsForm()?.host;
  const osName = harmonyOsName(host);
  const huaweiDevice = harmonyIsHuawei(host);
  const text = useSettingsText();
  return (
    <>
      <SwitchRow
        title={text("语音输入", "Voice input")}
        description={text(
          "使用语音识别将录音转换为文字",
          "Transcribe audio into text with speech recognition.",
        )}
        aria-label={text("启用语音输入", "Enable voice input")}
        checked={enabled}
        onChange={onEnabledChange}
      />
      {showProviderSettings && (
        <VoiceProviderRow
          title={text("识别服务", "Recognition service")}
          options={ASR_PROVIDER_OPTIONS}
          ariaLabel={text("识别服务", "Recognition service")}
          value={provider}
          onChange={onProviderChange}
        >
          {macos && (
            <option value="system">{text("macOS 系统识别", "macOS speech recognition")}</option>
          )}
          {windows && (
            <option value="system">{text("Windows 系统识别", "Windows speech recognition")}</option>
          )}
          {localVoiceAvailable && (
            <option value="local">{text("本地模型（离线）", "On-device model (offline)")}</option>
          )}
          {!localVoiceAvailable && provider === "local" && (
            <option value="local" disabled>
              {text("本地模型（当前平台不可用）", "On-device model (unavailable on this platform)")}
            </option>
          )}
          {harmony && huaweiDevice && (
            <option value="system">
              {text(`${osName} 系统识别`, `${osName} speech recognition`)}
            </option>
          )}
          {android && (
            <option value="system">{text("Android 系统识别", "Android speech recognition")}</option>
          )}
          {/* 非华为的鸿蒙设备没有系统识别器：选中它时留一行禁用的当前值，下拉里不再出现可选的系统识别。 */}
          {(!nativeVoicePlatform || (harmony && !huaweiDevice)) && provider === "system" && (
            <option value="system" disabled>
              {text(
                "系统识别（当前平台不可用）",
                "System speech recognition (unavailable on this platform)",
              )}
            </option>
          )}
          {harmonyUnsupportedAsr && (
            <option value={provider} disabled>
              {provider}
              {text(`（当前 ${osName} 版本不可用）`, ` (unavailable on this ${osName} version)`)}
            </option>
          )}
        </VoiceProviderRow>
      )}
    </>
  );
}

export interface MobileVoiceLanguageRowProps {
  /** 存储的 `voice_input.language`。 */
  language: string;
  /** 选中的是系统识别器：语言以 locale 形式传给它，且它只识别普通话。 */
  systemVoice: boolean;
  onLanguageChange: (language: string) => void;
}

/** 手机语音页的识别语言：四个具名选项而不是自由填写的语言代码，与 Android 的 VoicePage 提供的一致。 */
export function MobileVoiceLanguageRow({
  language,
  systemVoice,
  onLanguageChange,
}: MobileVoiceLanguageRowProps) {
  const text = useSettingsText();
  const known = mobileVoiceLanguageOf(language);
  return (
    <SelectRow
      title={text("识别语言", "Recognition language")}
      description={
        systemVoice
          ? text("系统识别只支持普通话", "The system recognizer supports Mandarin only.")
          : undefined
      }
      aria-label={text("识别语言", "Recognition language")}
      value={known ?? language}
      onChange={(event) => {
        const next = mobileVoiceLanguageOf(event.target.value);
        // 选择未知存储值的原样选项不改变任何东西。
        if (next !== null && next !== known)
          onLanguageChange(mobileVoiceLanguageValue(next, systemVoice));
      }}
    >
      {/* 这里直接写成 `<option>` 而不通过组件，因为 HarmonyOS 面板从 select 的直接子元素读取选项。识别器无法支持的选项被禁用；不属于这四个的存储值保留一个自己的选项，以便这一行能显示它。 */}
      {MOBILE_VOICE_LANGUAGES.map((choice) => (
        <option
          key={choice.value}
          value={choice.value}
          disabled={!mobileVoiceLanguageSupported(choice.value, systemVoice)}
        >
          {text(
            choice.label,
            { "zh-cn": "Mandarin", yue: "Cantonese", en: "English", auto: "Automatic" }[
              choice.value
            ] ?? choice.label,
          )}
        </option>
      ))}
      {known === null && <option value={language}>{language}</option>}
    </SelectRow>
  );
}

/** 共享的语音启用、服务和语言控件：语音输入页的识别分组。 */
export function VoiceInputCoreSection({
  language,
  systemVoice,
  onLanguageChange,
  hideLanguage = false,
  serviceRow,
  children,
  ...serviceRows
}: VoiceInputCoreSectionProps) {
  const text = useSettingsText();
  return (
    <GroupList title={text("识别", "Recognition")}>
      <VoiceInputServiceRows {...serviceRows} />
      {serviceRow}
      {!hideLanguage && (
        <TextInputRow
          title={text("识别语言", "Recognition language")}
          description={
            systemVoice
              ? text(
                  "选择明确的语言代码，例如 zh-CN、en-US；可用语言由系统决定",
                  "Enter a language code such as zh-CN or en-US. Available languages depend on your system.",
                )
              : undefined
          }
          label={text("识别语言", "Recognition language")}
          maxLength={64}
          list="settings-voice-language-options"
          value={language}
          onChange={onLanguageChange}
        >
          <datalist id="settings-voice-language-options">
            <VoiceLanguageOptions systemVoice={systemVoice} />
          </datalist>
        </TextInputRow>
      )}
      {children}
    </GroupList>
  );
}
