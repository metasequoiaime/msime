import { useSettingsText, type SettingsText } from "../settings/settings-language";
import { AccountInputField } from "./account-input-field";
import { AccountNicknameField } from "./account-nickname-field";
import * as account from "./account-style";

export const accountNicknameHelp = (text: SettingsText) =>
  text(
    "昵称会显示在社区作品中，已发布的作品也会同步更新。",
    "Your nickname appears on your community posts and updates on existing posts.",
  );

/** 资料页共用的昵称输入与提示，业务规则和长度上限来自共享 Rust。 */
export function AccountNicknameEditor({
  variant,
  value,
  normalizedName,
  validName,
  disabled,
  maximumChars,
  maximumUtf16Units,
  checking,
  unavailable,
  onChange,
}: {
  variant: "mobile" | "sheet" | "desktop";
  value: string;
  normalizedName: string;
  validName: boolean;
  disabled: boolean;
  maximumChars?: number;
  maximumUtf16Units?: number;
  checking: boolean;
  unavailable: boolean;
  onChange: (value: string) => void;
}) {
  const text = useSettingsText();
  const count = [...normalizedName].length;
  const invalidNameText =
    maximumChars === undefined
      ? text("请勿使用换行或控制字符。", "Do not use line breaks or control characters.")
      : text(
          `昵称最多 ${maximumChars} 个字符，请勿使用换行或控制字符。`,
          `Use up to ${maximumChars} characters, with no line breaks or control characters.`,
        );
  const counter = maximumChars === undefined ? String(count) : `${count}/${maximumChars}`;
  const guidance = unavailable
    ? text("昵称校验暂不可用，请稍后重试。", "Could not check your nickname. Try again.")
    : checking
      ? text("正在检查昵称…", "Checking nickname…")
      : normalizedName
        ? validName
          ? accountNicknameHelp(text)
          : invalidNameText
        : text("取一个喜欢的名字，让大家记住你。", "Choose a name for your community posts.");

  const hasError = unavailable || (!checking && !validName && !!normalizedName);

  if (variant === "sheet")
    return (
      <>
        <AccountInputField
          label={<span className="sr-only">{text("社区昵称", "Community nickname")}</span>}
          ariaLabel={text("编辑社区昵称", "Edit community nickname")}
          className={account.sheetInput}
          maxLength={maximumUtf16Units}
          value={value}
          disabled={disabled}
          data-sheet-autofocus=""
          onChange={onChange}
        />
        <p className={hasError ? account.sheetHintError : account.sheetHint}>
          {!checking && normalizedName && validName ? counter : guidance}
        </p>
      </>
    );

  return (
    <>
      <AccountNicknameField
        value={value}
        disabled={disabled}
        maxLength={maximumUtf16Units}
        ariaLabel={text("编辑社区昵称", "Edit community nickname")}
        onChange={onChange}
      />
      {variant === "mobile" ? (
        <>
          <p className={`account-muted${hasError ? " error" : ""}`}>{guidance}</p>
          <p className={account.muted}>{counter}</p>
        </>
      ) : (
        <p className={hasError ? `${account.muted} error` : account.muted}>{guidance}</p>
      )}
    </>
  );
}
