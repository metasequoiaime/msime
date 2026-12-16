import type { ReactNode } from "react";
import { GroupList } from "../core/platform-controls";
import { NiuTransSection } from "./niutrans-section";
import { useSettingsText } from "./settings-language";

export interface NiuTransSettingsSectionProps {
  grouped?: boolean;
  available: boolean;
  appId: string;
  apiKey: string;
  onAppIdChange: (value: string) => void;
  onApiKeyChange: (value: string) => void;
  credentialTest?: ReactNode;
}

/** 共享的 NiuTrans 配置，由宿主决定是否使用外层分组。 */
export function NiuTransSettingsSection({
  grouped = false,
  available,
  appId,
  apiKey,
  onAppIdChange,
  onApiKeyChange,
  credentialTest,
}: NiuTransSettingsSectionProps) {
  const text = useSettingsText();
  const content = (
    <NiuTransSection
      available={available}
      appId={appId}
      apiKey={apiKey}
      onAppIdChange={onAppIdChange}
      onApiKeyChange={onApiKeyChange}
    >
      {credentialTest}
    </NiuTransSection>
  );
  return grouped ? <GroupList title={text("小牛翻译", "NiuTrans")}>{content}</GroupList> : content;
}
