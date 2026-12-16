import type { DictionaryClient } from "../dictionary/dictionary-contracts";
import { GroupList } from "../core/platform-controls";
import { SwitchRow } from "./switch-row";
import { SummaryRow } from "./summary-row";
import { ActionRow } from "./action-row";
import { SettingsGroupNote } from "./settings-group-note";
import { useSettingsText } from "./settings-language";
import { DICTIONARY_AUTO_UPDATE_DESCRIPTION, useDictionaryUpdates } from "./use-dictionary-updates";

/** 开关只控制之后的自动检查，已下载的词库保留；手动检查由宿主启动后台任务。 */
export function DictionaryUpdates({
  request,
}: {
  request: NonNullable<DictionaryClient["updates"]>;
}) {
  const text = useSettingsText();
  const { status, running, message, action } = useDictionaryUpdates(request);
  return (
    <GroupList title={text("词库更新", "Dictionary updates")}>
      <SwitchRow
        title={text("自动更新词库", "Automatically update dictionary")}
        description={text(
          DICTIONARY_AUTO_UPDATE_DESCRIPTION,
          "Check for compatible dictionary updates daily. Your personal entries and learned words are kept.",
        )}
        checked={status?.enabled ?? true}
        disabled={!status}
        onChange={(enabled) => {
          void action("configure", enabled);
        }}
      />
      <SummaryRow title={text("词库版本", "Dictionary version")}>
        {status?.version ?? text("读取中…", "Loading…")}
      </SummaryRow>
      <ActionRow
        title={text("检查词库更新", "Check for dictionary updates")}
        label={running ? text("更新中…", "Updating…") : text("检查更新", "Check for updates")}
        disabled={running || !status}
        action={() => action("check")}
      />
      {status?.can_rollback && (
        <ActionRow
          title={text("恢复上一版词库", "Restore previous dictionary")}
          description={text(
            "恢复后跳过这一版，有更新的版本时仍会自动更新；下次启动生效",
            "Restore the previous version on the next start and skip the current one. Future versions will still update automatically.",
          )}
          label={text("恢复", "Restore")}
          disabled={running}
          action={() => action("rollback")}
        />
      )}
      {message && <SettingsGroupNote inline>{message}</SettingsGroupNote>}
    </GroupList>
  );
}
