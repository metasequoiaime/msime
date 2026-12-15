import { useSettingsText } from "./settings-language";
import { SettingsGroupNote } from "./settings-group-note";

/** Explains why font controls are unavailable on hosts that draw the panel themselves. */
export function CandidateFontUnsupportedNotice() {
  const text = useSettingsText();
  return (
    <SettingsGroupNote inline>
      {text(
        "当前宿主的候选窗口不支持自定义字体或字号。",
        "The candidate window on this device does not support custom fonts or sizes.",
      )}
    </SettingsGroupNote>
  );
}
