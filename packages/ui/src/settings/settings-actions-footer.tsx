import { useSettingsText } from "./settings-language";
import * as settings from "./settings-style";
import type { SettingsSaveState } from "./use-settings-persistence";
import { ActionButton } from "./action-button";

export interface SettingsActionsFooterProps {
  busy: boolean;
  /** Where the automatic save stands; drawn as a quiet status on the right. */
  saveState: SettingsSaveState;
  /** Why the last save failed, shown while `saveState` is `failed`. */
  saveError: string;
  showRestoreDefaults: boolean;
  onRestoreDefaults: () => void;
  /** Saves the unsaved changes again after a failure. */
  onRetry: () => void;
  /** Discards the draft and reads the saved settings again; passed only when loading or saving failed and the page allows it. */
  onReload?: () => void;
}

/** Shared action row at the bottom of settings forms: 恢复默认设置 on the left, the save status and the recovery actions a failure needs on the right. */
export function SettingsActionsFooter({
  busy,
  saveState,
  saveError,
  showRestoreDefaults,
  onRestoreDefaults,
  onRetry,
  onReload,
}: SettingsActionsFooterProps) {
  const text = useSettingsText();
  const failed = saveState === "failed";
  return (
    <footer className={settings.settingsActions}>
      {showRestoreDefaults && (
        <ActionButton action={onRestoreDefaults} disabled={busy} label="恢复默认设置" />
      )}
      {failed ? (
        <span role="alert">{saveError}</span>
      ) : (
        <span aria-live="polite">
          {saveState === "saving"
            ? text("正在保存…", "Saving…")
            : saveState === "saved"
              ? text("已保存", "Saved")
              : ""}
        </span>
      )}
      {failed && <ActionButton action={onRetry} disabled={busy} label="重试" />}
      {onReload && <ActionButton action={onReload} disabled={busy} label="重新读取" />}
    </footer>
  );
}
