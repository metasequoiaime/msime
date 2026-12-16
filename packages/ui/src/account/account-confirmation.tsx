import * as account from "./account-style";
import { useSettingsText, type SettingsText } from "../settings/settings-language";
import { ActionButton } from "../core/action-button";

export type AccountConfirmationAction = "logout" | "logout-all" | "relogin" | "delete";

export interface AccountConfirmationProps {
  action: AccountConfirmationAction;
  busy: boolean;
  confirmLabel?: string;
  onConfirm: () => void;
  onCancel: () => void;
}

/** 每种账号操作的确认文案：页内确认卡片和鸿蒙「个人资料」页的居中确认弹窗共用。 */
const accountConfirmationDetails: Record<
  AccountConfirmationAction,
  { label: string; message: string }
> = {
  logout: {
    label: "确认退出登录",
    message: "退出登录后，云端功能和社区发布都需要重新登录才能使用。",
  },
  "logout-all": {
    label: "确认退出所有设备",
    message: "退出所有设备后，所有设备都需要重新登录。",
  },
  relogin: {
    label: "确认重新登录",
    message: "清除本机登录状态后需要重新登录。",
  },
  delete: {
    label: "确认注销账号",
    message: "注销账号将删除已发布皮肤、评分及其他云端账号数据，无法撤销。",
  },
};

const englishAccountConfirmationDetails: typeof accountConfirmationDetails = {
  logout: {
    label: "Confirm sign-out",
    message: "Sign in again to use cloud features or publish in the community.",
  },
  "logout-all": {
    label: "Confirm sign-out on all devices",
    message: "You will need to sign in again on all devices.",
  },
  relogin: {
    label: "Confirm sign-in reset",
    message: "You will need to sign in again after clearing this device’s sign-in state.",
  },
  delete: {
    label: "Confirm account deletion",
    message:
      "Deleting your account removes your published skins, ratings, and other cloud account data. This action cannot be undone.",
  },
};

export function accountConfirmationDetail(action: AccountConfirmationAction, text: SettingsText) {
  const chinese = accountConfirmationDetails[action];
  const english = englishAccountConfirmationDetails[action];
  return {
    label: text(chinese.label, english.label),
    message: text(chinese.message, english.message),
  };
}

export function AccountConfirmation({
  action,
  busy,
  confirmLabel,
  onConfirm,
  onCancel,
}: AccountConfirmationProps) {
  const text = useSettingsText();
  const detail = accountConfirmationDetail(action, text);
  return (
    <div className={account.confirmation} role="alertdialog" aria-label={detail.label}>
      <p className={account.note}>{detail.message}</p>
      <div className={account.actionRow}>
        <ActionButton
          action={onConfirm}
          className={action === "delete" ? account.dangerButton : account.primary}
          disabled={busy}
          label={confirmLabel ?? detail.label}
        />
        <ActionButton action={onCancel} disabled={busy} label={text("取消", "Cancel")} />
      </div>
    </div>
  );
}
