import * as cloud from "./cloud-panel-style";
import { ActionButton } from "../core/action-button";
import { useSettingsText } from "../settings/settings-language";

export interface CloudDictionaryEntryFormValue {
  code: string;
  word: string;
  weight: number;
}

export interface CloudDictionaryEntryFormProps {
  value: CloudDictionaryEntryFormValue;
  busy?: boolean;
  onChange: (patch: Partial<CloudDictionaryEntryFormValue>) => void;
  onSave: () => void;
  onCancel: () => void;
}

/** Shared editor used by the cloud dictionary list and complete catalog panels. */
export function CloudDictionaryEntryForm({
  value,
  busy = false,
  onChange,
  onSave,
  onCancel,
}: CloudDictionaryEntryFormProps) {
  const text = useSettingsText();
  return (
    <div className={cloud.dictionaryForm}>
      <label className={cloud.dictionaryField}>
        {text("编码", "Code")}
        <input
          className={cloud.dictionaryInput}
          disabled={busy}
          value={value.code}
          onChange={(event) => onChange({ code: event.target.value })}
        />
      </label>
      <label className={cloud.dictionaryWordField}>
        {text("词条", "Entry")}
        <input
          className={cloud.dictionaryInput}
          disabled={busy}
          value={value.word}
          onChange={(event) => onChange({ word: event.target.value })}
        />
      </label>
      <label className={cloud.dictionaryField}>
        {text("权重", "Weight")}
        <input
          className={cloud.dictionaryInput}
          disabled={busy}
          type="number"
          min="0"
          value={value.weight}
          onChange={(event) => onChange({ weight: Number(event.target.value) })}
        />
      </label>
      <ActionButton action={onSave} disabled={busy} label={text("保存", "Save")} />
      <ActionButton
        action={onCancel}
        className="secondary"
        disabled={busy}
        label={text("取消", "Cancel")}
      />
    </div>
  );
}
