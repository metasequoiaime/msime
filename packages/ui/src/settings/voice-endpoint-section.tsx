import { useSettingsText } from "./settings-language";
import { EndpointSettingRow } from "./endpoint-setting-row";

export interface VoiceEndpointSectionProps {
  value: string;
  onChange: (value: string) => void;
}

/** Endpoint override for a remote voice recognition provider. */
export function VoiceEndpointSection({ value, onChange }: VoiceEndpointSectionProps) {
  const text = useSettingsText();
  const label = text("识别接口地址", "Recognition endpoint URL");
  return (
    <EndpointSettingRow
      title={label}
      description={text(
        "留空使用当前服务的默认地址",
        "Leave blank to use the current provider’s default endpoint.",
      )}
      inputLabel={label}
      value={value}
      onChange={onChange}
    />
  );
}
