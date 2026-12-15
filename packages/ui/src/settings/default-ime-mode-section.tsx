import { SelectRow } from "./select-row";
import { useSettingsText } from "./settings-language";

export type DefaultImeMode = "chinese" | "english";

export interface DefaultImeModeSectionProps {
  value?: DefaultImeMode;
  onChange: (value: DefaultImeMode) => void;
}

/** Default language mode selector for new input focus sessions: one row of the 中英文 group. */
export function DefaultImeModeSection({ value, onChange }: DefaultImeModeSectionProps) {
  const text = useSettingsText();
  return (
    <SelectRow
      title={text("默认中英文", "Default input mode")}
      description={text(
        "新焦点会话开始时使用的中文或英文状态",
        "Start new input sessions in Chinese or English.",
      )}
      value={value ?? "chinese"}
      onChange={(event) => onChange(event.target.value as DefaultImeMode)}
    >
      <option value="chinese">{text("中文", "Chinese")}</option>
      <option value="english">{text("英文", "English")}</option>
    </SelectRow>
  );
}
