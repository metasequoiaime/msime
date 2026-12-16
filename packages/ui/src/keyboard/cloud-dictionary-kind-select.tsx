import { ControlledSelect } from "../core/controlled-select";
import * as cloud from "./cloud-panel-style";
import {
  cloudDictionaryKinds,
  englishCloudDictionaryKinds,
  type CloudDictionaryKind,
} from "./cloud-dictionary-kind-tabs";
import { useSettingsText } from "../settings/settings-language";

export interface CloudDictionaryKindSelectProps {
  value: CloudDictionaryKind;
  disabled?: boolean;
  onChange: (kind: CloudDictionaryKind) => void;
}

/** Shared kind selector used by cloud dictionary panel toolbars. */
export function CloudDictionaryKindSelect({
  value,
  disabled = false,
  onChange,
}: CloudDictionaryKindSelectProps) {
  const text = useSettingsText();
  return (
    <ControlledSelect
      className={cloud.dictionaryInput}
      aria-label={text("词库类型", "Dictionary type")}
      value={value}
      onChange={(value) => onChange(value as CloudDictionaryKind)}
      disabled={disabled}
    >
      {cloudDictionaryKinds.map(([kind, label]) => (
        <option key={kind} value={kind}>
          {text(label, englishCloudDictionaryKinds[kind])}
        </option>
      ))}
    </ControlledSelect>
  );
}
