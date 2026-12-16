import { ActionButton } from "../core/action-button";
import { ErrorAlert } from "../core/error-alert";
import { useSettingsText } from "../settings/settings-language";

export interface CommunityErrorAlertProps {
  message: string;
  signInRequired?: boolean;
  onLogin?: () => void;
}

export function CommunityErrorAlert({
  message,
  signInRequired = false,
  onLogin,
}: CommunityErrorAlertProps) {
  const text = useSettingsText();
  return (
    <ErrorAlert>
      {message}
      {signInRequired && onLogin && (
        <>
          {" "}
          <ActionButton action={onLogin} label={text("去登录", "Sign in")} />
        </>
      )}
    </ErrorAlert>
  );
}
