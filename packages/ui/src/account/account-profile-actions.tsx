import { useSettingsText } from "../settings/settings-language";
import { ActionButton } from "../core/action-button";
import { ProfileGroup } from "./account-identity-details";
import * as account from "./account-style";

export type AccountProfileAction = "logout" | "logout-all" | "relogin" | "delete";
export type HarmonyProfileAction = Exclude<AccountProfileAction, "relogin">;

type Props =
  | {
      variant: "mobile";
      busy: boolean;
      onSelect: (action: AccountProfileAction) => void;
    }
  | {
      variant: "harmony";
      busy: boolean;
      onSelect: (action: HarmonyProfileAction) => void;
    };

const logoutActions = [
  { action: "logout", label: "退出登录", english: "Sign out" },
  { action: "logout-all", label: "退出所有设备", english: "Sign out of all devices" },
] as const;

/** Account session choices shared by the mobile and Harmony profile pages. */
export function AccountProfileActions(props: Props) {
  const text = useSettingsText();
  if (props.variant === "mobile")
    return (
      <section className={`${account.section} ${account.stack}`}>
        <h2 className={account.heading}>{text("账号操作", "Account actions")}</h2>
        <div className={account.actionRow}>
          {logoutActions.map(({ action, label, english }) => (
            <ActionButton
              key={action}
              action={() => props.onSelect(action)}
              className="secondary"
              disabled={props.busy}
              label={text(label, english)}
            />
          ))}
          <ActionButton
            action={() => props.onSelect("relogin")}
            className="secondary"
            disabled={props.busy}
            label={text("重新登录", "Sign in again")}
          />
          <ActionButton
            action={() => props.onSelect("delete")}
            className="danger-text"
            disabled={props.busy}
            label={text("注销账号", "Delete account")}
          />
        </div>
      </section>
    );

  return (
    <>
      <ProfileGroup>
        {logoutActions.map(({ action, label, english }) => (
          <button
            key={action}
            type="button"
            className={account.profileDangerRow}
            disabled={props.busy}
            onClick={() => props.onSelect(action)}
          >
            {text(label, english)}
          </button>
        ))}
      </ProfileGroup>
      <ProfileGroup>
        <button
          type="button"
          className={account.profileDangerRow}
          disabled={props.busy}
          onClick={() => props.onSelect("delete")}
        >
          {text("注销账号", "Delete account")}
        </button>
      </ProfileGroup>
    </>
  );
}
