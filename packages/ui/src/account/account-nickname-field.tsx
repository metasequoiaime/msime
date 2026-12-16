import { useSettingsText } from "../settings/settings-language";
import { AccountInputField } from "./account-input-field";

export interface AccountNicknameFieldProps {
  value: string;
  disabled?: boolean;
  maxLength?: number;
  ariaLabel?: string;
  onChange: (value: string) => void;
}

/** 资料页共用的昵称输入框，长度上限由共享校验结果传入。 */
export function AccountNicknameField({
  value,
  disabled,
  maxLength,
  ariaLabel,
  onChange,
}: AccountNicknameFieldProps) {
  const text = useSettingsText();
  const label = text("社区昵称", "Community nickname");
  return (
    <AccountInputField
      label={label}
      ariaLabel={ariaLabel ?? label}
      maxLength={maxLength}
      value={value}
      disabled={disabled}
      onChange={onChange}
    />
  );
}
