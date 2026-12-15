import { ActionButton } from "../core/action-button";
import type { PanelClient } from "./panel-client";
import { usePanelDrag } from "./use-panel-drag";
import { useSettingsText } from "../settings/settings-language";

export interface CloudPanelHeaderProps {
  title: string;
  onClose: () => void;
  client?: Pick<PanelClient, "beginWindowDrag">;
  onBack?: () => void;
  backClassName?: string;
}

/** 云面板共用标题栏，可选返回操作。 */
export function CloudPanelHeader({
  title,
  onClose,
  client,
  onBack,
  backClassName,
}: CloudPanelHeaderProps) {
  const text = useSettingsText();
  const drag = usePanelDrag(client ?? {}, () => undefined);
  return (
    <header className="native-panel-header" {...drag}>
      {onBack && (
        <ActionButton
          action={onBack}
          ariaLabel={text("返回云词库", "Back to cloud dictionary")}
          className={backClassName}
          label="‹"
        />
      )}
      <span>{title}</span>
      <ActionButton action={onClose} ariaLabel={text("关闭", "Close")} label="×" />
    </header>
  );
}
