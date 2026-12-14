import { useSettingsText } from "./settings-language";
import type { ReactNode } from "react";
import type { VoiceInputPreferences } from "../index";
import { isAsrServiceProvider } from "../voice/voice-providers";
import {
  asrServiceCredentialTestConfig,
  asrServiceCredentialTestDisabled,
} from "./voice-credential-test-config";
import type { DoubaoAuthMode } from "./doubao-auth-mode-section";
import { VoiceSyntheticSilenceNotice } from "./voice-synthetic-silence-notice";
import { SettingsGroupBlock } from "./settings-group-block";

export interface VoiceAsrServiceTestSectionProps {
  available: boolean;
  voiceInput: VoiceInputPreferences;
  doubaoAuthMode: DoubaoAuthMode;
  credentialTestControl: (
    service: "voice.asr",
    label: string,
    config: Record<string, unknown>,
    disabled?: boolean,
  ) => ReactNode;
}

/** Shared remote ASR test notice and credential test control. */
export function VoiceAsrServiceTestSection({
  available,
  voiceInput,
  doubaoAuthMode,
  credentialTestControl,
}: VoiceAsrServiceTestSectionProps) {
  const text = useSettingsText();
  const provider = voiceInput.asr_provider ?? "";
  if (!available || !isAsrServiceProvider(provider)) return null;

  return (
    <SettingsGroupBlock>
      <VoiceSyntheticSilenceNotice />
      {credentialTestControl(
        "voice.asr",
        provider === "doubao"
          ? text("测试豆包识别配置", "Test Doubao recognition settings")
          : text("测试语音识别配置", "Test recognition settings"),
        asrServiceCredentialTestConfig(voiceInput, doubaoAuthMode),
        asrServiceCredentialTestDisabled(voiceInput, doubaoAuthMode),
      )}
    </SettingsGroupBlock>
  );
}
