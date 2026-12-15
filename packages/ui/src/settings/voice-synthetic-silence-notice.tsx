import { useSettingsText } from "./settings-language";
import { SettingsPreviewLabel } from "./settings-preview-label";

/** Explains the synthetic audio used when testing a voice recognition provider. */
export function VoiceSyntheticSilenceNotice() {
  const text = useSettingsText();
  return (
    <SettingsPreviewLabel as="p">
      {text(
        "测试会向当前服务发送一秒合成静音，不使用麦克风；服务可能计入 API 用量。",
        "The test sends one second of synthetic silence to this provider without using the microphone. The provider may count it toward your API usage.",
      )}
    </SettingsPreviewLabel>
  );
}
