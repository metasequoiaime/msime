import { useSettingsText } from "./settings-language";
import { SelectRow } from "./select-row";

export type DoubaoAuthMode = "api_key" | "legacy";

export interface DoubaoAuthModeSectionProps {
  value: DoubaoAuthMode;
  linux: boolean;
  onChange: (value: DoubaoAuthMode) => void;
}

/** Doubao authentication mode selector shared by desktop and provider hosts. */
export function DoubaoAuthModeSection({ value, linux, onChange }: DoubaoAuthModeSectionProps) {
  const text = useSettingsText();
  const title = text("豆包鉴权方式", "Doubao authentication");
  return (
    <SelectRow
      title={title}
      description={
        linux
          ? text("语音服务必须与此模式匹配", "The voice service must use the same mode.")
          : text(
              "新版控制台使用单 API Key；旧版使用 App ID + Access Token",
              "The new console uses an API key. The legacy console uses an app ID and access token.",
            )
      }
      aria-label={title}
      value={value}
      onChange={(event) => onChange(event.target.value === "legacy" ? "legacy" : "api_key")}
    >
      <option value="api_key">{text("新版 API Key", "API key")}</option>
      <option value="legacy">
        {text("旧版 App ID + Access Token", "Legacy app ID + access token")}
      </option>
    </SelectRow>
  );
}
