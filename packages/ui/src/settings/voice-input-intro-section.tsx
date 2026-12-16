import { useSettingsText } from "./settings-language";
import { SettingsGroupNote } from "./settings-group-note";
import * as settings from "./settings-style";
import { OpenPanelRow } from "./open-panel-row";
import { ActionRow } from "./action-row";
import { GroupList } from "../core/platform-controls";

export interface VoiceInputIntroSectionProps {
  localVoice: boolean;
  localVoiceModelsAvailable: boolean;
  systemVoice: boolean;
  systemVoiceHostName: string;
  android: boolean;
  ios: boolean;
  macos: boolean;
  harmony: boolean;
  linux: boolean;
  showVoiceProviderSettings: boolean;
  onOpenVoice?: () => void;
}

/** 本地识别做什么，无论宿主有没有模型管理器。 */
export function localVoiceIntro(
  localVoiceModelsAvailable: boolean,
  text: ReturnType<typeof useSettingsText> = (chinese) => chinese,
): string {
  return localVoiceModelsAvailable
    ? text(
        "录音和识别都在这台设备上完成，音频不会离开本机，也不需要任何 API Key。下载一个模型并点击“使用”即可生效；下载只会连接 GitHub 或你配置的镜像。你的用户词库会作为热词提高专有名词的识别率。可选的文本润色仍会调用你配置的云服务。",
        "Recording and recognition happen on this device without an API key. Download a model and select Use. Downloads connect to GitHub or the configured mirror. Words from your dictionary help recognize proper names. Optional text polishing still uses your configured cloud service.",
      )
    : text(
        "录音和识别都在这台机器上完成，音频不会离开本机，也不需要任何 API Key。需要一个已安装模型目录（包含 msime-model.json）的绝对路径，填在「本地模型目录」里；模型越大越准也越慢，首次识别要等模型载入。可选的文本润色仍会调用你配置的云服务。",
        "Recording and recognition happen on this device without an API key. Enter the absolute path to a model folder containing msime-model.json. Larger models are more accurate but slower. The first request waits for the model to load. Optional text polishing still uses your configured cloud service.",
      );
}

/** 平台自带的识别器做什么。 */
export const systemVoiceIntro =
  "在目标应用中启用水杉输入法，使用键盘内的语音入口录音。不需要识别 API Key；首次使用需授予麦克风和语音识别权限。服务可用性及是否联网由系统决定，可选文本润色仍使用你配置的云服务。";

/** Windows 的系统识别是 SAPI 听写：在本机识别、不需要权限弹窗，但要装好识别语言的语音识别组件。 */
export const windowsSystemVoiceIntro =
  "用下方语音快捷键或悬浮工具栏开始语音输入，由 Windows 自带的语音识别在这台电脑上完成识别，音频不会离开本机，也不需要识别 API Key。需要先在 Windows 设置 › 时间和语言 › 语言和区域 中为识别语言安装“语音识别”。可选文本润色仍使用你配置的云服务。";

/** 鸿蒙键盘如何借助云服务或 CoreSpeechKit 录音和识别。 */
export const harmonyVoiceIntro =
  "豆包配置有效时，键盘直接采集 16 kHz 麦克风音频并进行实时识别；选择系统识别时由 HarmonyOS CoreSpeechKit 处理。识别结果会回到键盘，确认后才插入当前输入框。";

/** 鸿蒙手机在「识别服务」组下作为脚注显示的介绍，而不是单独成组；选择方式与 {@link VoiceInputIntroSection} 选它的组相同。 */
export function harmonyPhoneVoiceFooter(
  {
    localVoice,
    systemVoice,
  }: Pick<VoiceInputIntroSectionProps, "localVoice" | "localVoiceModelsAvailable" | "systemVoice">,
  text: ReturnType<typeof useSettingsText> = (chinese) => chinese,
) {
  // 手机上只说用户需要知道的一句：用的是什么、要不要配置、去哪配置。采样率、CoreSpeechKit、热词这些实现细节留给 2in1 和桌面的说明。
  if (localVoice)
    return text(
      "在手机上识别，音频不离开手机。先在「服务配置」里下载一个模型。",
      "Audio stays on your device. Download a model under Service settings.",
    );
  if (systemVoice)
    return text(
      "使用系统自带的语音识别，不用配置，只识别普通话。",
      "The built-in recognizer supports Mandarin and needs no setup.",
    );
  return text(
    "使用云端语音识别，先在「服务配置」里填好 API Key。说完后文字先出现在键盘上，确认后才输入。",
    "Add an API key under Service settings to use cloud recognition. Review the result on the keyboard before inserting it.",
  );
}

/** Platform-specific voice entry guidance: the first group of the 语音输入 page. */
export function VoiceInputIntroSection({
  localVoice,
  localVoiceModelsAvailable,
  systemVoice,
  systemVoiceHostName,
  android,
  ios,
  macos,
  harmony,
  linux,
  showVoiceProviderSettings,
  onOpenVoice,
}: VoiceInputIntroSectionProps) {
  const text = useSettingsText();
  if (localVoice) {
    return (
      <GroupList title={text("本地识别", "On-device recognition")}>
        <SettingsGroupNote>{localVoiceIntro(localVoiceModelsAvailable, text)}</SettingsGroupNote>
      </GroupList>
    );
  }
  if (systemVoice) {
    return (
      <GroupList title={`${systemVoiceHostName} 系统语音`}>
        <SettingsGroupNote>
          {systemVoiceHostName === "Windows" ? windowsSystemVoiceIntro : systemVoiceIntro}
        </SettingsGroupNote>
      </GroupList>
    );
  }
  if (android) {
    return (
      <GroupList title={showVoiceProviderSettings ? "Android 语音输入" : "Android 系统语音"}>
        <SettingsGroupNote>
          {showVoiceProviderSettings
            ? "键盘的语音入口按这里配置的服务商录音并转写；没有配置可用的服务商时回退到设备自带的系统语音识别，不需要任何 API Key。本地模型、豆包和系统语音识别在键盘里聆听，识别结果直接插入当前输入框；上传式服务商的结果会回到键盘，确认后才插入。"
            : "从键盘的语音入口调用设备上的系统语音识别服务，在键盘里聆听，识别结果直接插入当前输入框。"}
        </SettingsGroupNote>
      </GroupList>
    );
  }
  if (ios) {
    return (
      <GroupList title="iOS 应用语音">
        <SettingsGroupNote>
          在应用内点「开始 iOS 语音」录音，识别结果回到当前页面，确认后再使用。
        </SettingsGroupNote>
        {onOpenVoice && <ActionRow title="应用内语音" action={onOpenVoice} label="开始 iOS 语音" />}
      </GroupList>
    );
  }
  if (macos) {
    return (
      <GroupList title="macOS 输入法语音">
        <SettingsGroupNote>
          请在要输入的应用里，用下方语音快捷键或输入法悬浮工具栏开始语音输入；识别结果直接输入到该应用。
        </SettingsGroupNote>
      </GroupList>
    );
  }
  if (harmony) {
    return (
      <GroupList title="HarmonyOS 输入法语音">
        <SettingsGroupNote>{harmonyVoiceIntro}</SettingsGroupNote>
      </GroupList>
    );
  }
  return (
    <GroupList title="语音面板">
      <OpenPanelRow
        title="打开语音输入"
        description={
          linux
            ? "录音和识别由已配置的语音服务完成"
            : "在本机录音，音频发送给下方选择的识别服务转写"
        }
        action={onOpenVoice}
        className={`secondary ${settings.openButton}`}
      />
      {linux && (
        <SettingsGroupNote>
          语音需要单独运行的语音服务：录音、模型和凭据都由它负责，服务未运行时无法录音。
        </SettingsGroupNote>
      )}
    </GroupList>
  );
}
