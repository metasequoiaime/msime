import type { ReactNode } from "react";
import { useSettingsText } from "../settings/settings-language";
import { CommunityConfirmation } from "./community-confirmation";

export interface CommunityUnpublishConfirmationProps {
  ariaLabel: string;
  message: ReactNode;
  actionBusy: boolean;
  onConfirm: () => void;
  onCancel: () => void;
  actionsClassName?: string;
  confirmLabel?: string;
}

/** Shared confirmation dialog for removing a published community item. */
export function CommunityUnpublishConfirmation({
  ariaLabel,
  message,
  actionBusy,
  onConfirm,
  onCancel,
  actionsClassName,
  confirmLabel,
}: CommunityUnpublishConfirmationProps) {
  const text = useSettingsText();
  return (
    <CommunityConfirmation
      ariaLabel={ariaLabel}
      message={message}
      actionBusy={actionBusy}
      onConfirm={onConfirm}
      onCancel={onCancel}
      confirmLabel={confirmLabel ?? text("确认下架", "Confirm removal")}
      actionsClassName={actionsClassName}
    />
  );
}
