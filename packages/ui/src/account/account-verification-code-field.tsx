import type { KeyboardEventHandler } from "react";
import { useSettingsText } from "../settings/settings-language";
import { AccountInputField } from "./account-input-field";

export function AccountVerificationCodeField({
  value,
  onChange,
  disabled,
  visuallyHiddenLabel = false,
  className,
  placeholder,
  onKeyDown,
}: {
  value: string;
  onChange: (value: string) => void;
  disabled?: boolean;
  visuallyHiddenLabel?: boolean;
  className?: string;
  placeholder?: string;
  onKeyDown?: KeyboardEventHandler<HTMLInputElement>;
}) {
  const text = useSettingsText();
  const label = text("6 位验证码", "6-digit code");
  return (
    <AccountInputField
      label={visuallyHiddenLabel ? <span className="sr-only">{label}</span> : label}
      ariaLabel={label}
      className={className}
      inputMode="numeric"
      autoComplete="one-time-code"
      placeholder={placeholder}
      maxLength={6}
      value={value}
      disabled={disabled}
      onKeyDown={onKeyDown}
      onChange={(nextValue) => onChange(nextValue.replace(/\D/g, "").slice(0, 6))}
    />
  );
}
