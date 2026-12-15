import * as style from "./community-style";
import { ActionButton } from "../core/action-button";
import { useSettingsText } from "../settings/settings-language";

/** Shared primary install action used by community detail pages. */
export function CommunityInstallButton({
  actionBusy,
  detailBusy,
  confirmReplace,
  onInstall,
}: {
  actionBusy: boolean;
  detailBusy: boolean;
  confirmReplace: boolean;
  onInstall: () => void;
}) {
  const text = useSettingsText();
  return (
    <ActionButton
      action={onInstall}
      className={`primary ${style.action}`}
      disabled={actionBusy || detailBusy || confirmReplace}
      ariaBusy={actionBusy}
      label={actionBusy ? text("正在安装…", "Installing…") : text("一键安装", "Install")}
    />
  );
}
