import { useSettingsText } from "../settings/settings-language";
import { useId, useState } from "react";
import { ControlledInput } from "./controlled-input";
import * as style from "./platform-controls-style";
import { useCredentialFocus } from "./use-credential-focus";

/** A credential field whose value can be revealed to check a pasted key. */
export function SecretInput({
  label,
  value,
  disabled,
  onChange,
  placeholder,
}: {
  label: string;
  value: string;
  disabled?: boolean;
  onChange: (value: string) => void;
  placeholder?: string;
}) {
  const text = useSettingsText();
  const [revealed, setRevealed] = useState(false);
  const action = revealed ? text("隐藏", "Hide") : text("显示", "Show");
  const describedBy = useId();
  const { inputRef, release } = useCredentialFocus(!revealed);
  return (
    <span className={`secret-input ${style.secretInput}`}>
      <ControlledInput
        ref={inputRef}
        className={style.textInput}
        aria-label={label}
        type={revealed ? "text" : "password"}
        value={value}
        disabled={disabled}
        placeholder={placeholder}
        aria-describedby={describedBy}
        onChange={onChange}
      />
      <button
        type="button"
        className={`secret-input-toggle ${style.secretToggle}`}
        id={describedBy}
        aria-pressed={revealed}
        aria-label={text(`${action}${label}`, `${action} ${label}`)}
        title={action}
        disabled={disabled}
        onClick={() => {
          release();
          setRevealed((current) => !current);
        }}
      >
        {action}
      </button>
    </span>
  );
}
