import * as style from "./community-style";
import { ActionButton } from "../core/action-button";
import { useSettingsText } from "../settings/settings-language";

export function CommunityBackButton({
  disabled,
  onClick,
  ariaLabel,
}: {
  disabled: boolean;
  onClick: () => void;
  ariaLabel?: string;
}) {
  const text = useSettingsText();
  return (
    <ActionButton
      action={onClick}
      className={style.back}
      disabled={disabled}
      ariaLabel={ariaLabel ?? text("返回社区", "Back to community")}
      label={text("← 社区", "← Community")}
    />
  );
}

export function CommunityLoadMoreButton({
  disabled,
  onClick,
  className = `secondary ${style.more}`,
}: {
  disabled: boolean;
  onClick: () => void;
  className?: string;
}) {
  const text = useSettingsText();
  return (
    <ActionButton
      action={onClick}
      className={className}
      disabled={disabled}
      label={text("加载更多", "Load more")}
    />
  );
}
