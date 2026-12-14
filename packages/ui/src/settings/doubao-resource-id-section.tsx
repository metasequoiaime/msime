import { useSettingsText } from "./settings-language";
import { TextInputRow } from "./text-input-row";

export interface DoubaoResourceIdSectionProps {
  value: string;
  onChange: (value: string) => void;
}

/** Doubao resource identifier used by the selected voice provider. */
export function DoubaoResourceIdSection({ value, onChange }: DoubaoResourceIdSectionProps) {
  const text = useSettingsText();
  const label = text("Doubao 资源 ID", "Doubao resource ID");
  return (
    <TextInputRow
      title={label}
      description={text("仅豆包识别使用", "Used only by Doubao recognition.")}
      label={label}
      value={value}
      onChange={onChange}
    />
  );
}
