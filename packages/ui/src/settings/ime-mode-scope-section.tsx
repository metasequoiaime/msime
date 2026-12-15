import { SelectRow } from "./select-row";
import { useSettingsText } from "./settings-language";

export type ImeModeScope = "app" | "global";

export interface ImeModeScopeSectionProps {
  value?: ImeModeScope;
  onChange: (value: ImeModeScope) => void;
}

/** Input-mode state scope selector for hosts that remember the mode per context: one row of the 中英文 group. */
export function ImeModeScopeSection({ value, onChange }: ImeModeScopeSectionProps) {
  const text = useSettingsText();
  return (
    <SelectRow
      title={text("中英文状态", "Remember input mode")}
      description={text(
        "按应用分别记忆输入状态，或让所有输入上下文保持同一状态",
        "Remember the input mode for each app or share one mode across all input sessions.",
      )}
      value={value ?? "app"}
      onChange={(event) => onChange(event.target.value as ImeModeScope)}
    >
      <option value="app">{text("按应用记忆", "Per app")}</option>
      <option value="global">{text("全局统一", "Across all apps")}</option>
    </SelectRow>
  );
}
