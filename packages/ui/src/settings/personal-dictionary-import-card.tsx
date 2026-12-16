import { downloadBlob } from "../core/download-blob";
import { exceptionMessage } from "../core/exception-message";
import { SettingsGroupNote } from "./settings-group-note";
import { InfoTip } from "../core/info-tip";
import { SettingsManagerActions } from "./settings-manager-actions";
import { useRef, useState } from "react";
import { useAsyncActionRunner } from "../core/use-async-action";
import { useLatestRef } from "../core/use-latest-ref";
import {
  parsePersonalDictionaryImport,
  personalDictionaryExample,
  readDictionaryFile,
  type PersonalDictionaryImportEntry,
} from "../dictionary/dictionary-file";
import { GroupList } from "../core/platform-controls";
import { rowTitle } from "../core/platform-controls-style";
import { personalDictionaryKindTitle } from "../dictionary/dictionary-messages";
import { dictionaryErrorMessage } from "../dictionary/dictionary-errors";
import * as settings from "./settings-style";
import { SettingsManagerBlock } from "./settings-manager-block";
import { ActionButton } from "./action-button";
import { ErrorAlert } from "../core/error-alert";
import { SettingsNotice } from "./settings-notice";
import { StatusMessage } from "../core/status-message";
import { useSettingsText, type SettingsText } from "./settings-language";

export interface PersonalDictionaryImportClient {
  importPersonal?: (
    text: string,
    requestId: string,
  ) => Promise<{ queued: boolean; pending_count: number }>;
}

export interface PersonalDictionaryImportCardProps {
  dictionary: PersonalDictionaryImportClient;
  platform?: string;
  /** 词库页把它并进「导入与导出」组时为真：画成组内带名字的一块（`role="group"`），不再自成一组。 */
  embedded?: boolean;
}

/** Imports an Apple-compatible personal dictionary into the host's sync queue. */
export function PersonalDictionaryImportCard({
  dictionary,
  platform,
  embedded = false,
}: PersonalDictionaryImportCardProps) {
  const text = useSettingsText();
  const currentText = useLatestRef(text);
  const liveText: SettingsText = (chinese, english) => currentText.current(chinese, english);
  const title = text("个人词库文件", "Personal dictionary file");
  const input = useRef<HTMLInputElement>(null);
  const [fileName, setFileName] = useState("");
  const [entries, setEntries] = useState<PersonalDictionaryImportEntry[] | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const { busy, run: runDictionaryAction } = useAsyncActionRunner(setError, setNotice, dictionary);

  const chooseFile = async (file: File | undefined) => {
    if (!file || busy) return;
    setEntries(null);
    setFileName(file.name);
    await runDictionaryAction(
      async (isCurrent) => {
        // Apple 兼容的个人词库文件不超过 1 MiB。
        const parsed = parsePersonalDictionaryImport(
          await readDictionaryFile(file, 1_048_576, liveText),
          liveText,
        );
        if (!isCurrent()) return;
        setEntries(parsed);
      },
      {
        formatError: (cause) =>
          exceptionMessage(
            cause,
            liveText("无法读取所选文件，请重新选择。", "Could not read the file. Select it again."),
          ),
      },
    );
  };

  const importEntries = async () => {
    const importPersonal = dictionary.importPersonal;
    if (!entries || !importPersonal || busy) return;
    await runDictionaryAction(
      async (isCurrent) => {
        const text = JSON.stringify({ format: "msime-personal-dictionary", version: 1, entries });
        const result = await importPersonal(text, `ui-personal-import-${Date.now()}`);
        if (!isCurrent()) return;
        setNotice(
          liveText(
            `已加入本机同步队列，共 ${entries.length} 条；当前等待同步 ${result.pending_count} 条。`,
            `Queued entries: ${entries.length}. Total pending sync: ${result.pending_count}.`,
          ),
        );
        setEntries(null);
        setFileName("");
      },
      {
        formatError: (cause) =>
          liveText(
            exceptionMessage(cause, "导入失败，请稍后重试。"),
            dictionaryErrorMessage(
              cause,
              "Could not import the dictionary. Try again later.",
              undefined,
              liveText,
            ),
          ),
      },
    );
  };

  const saveExample = () => {
    downloadBlob(
      new Blob([personalDictionaryExample], { type: "application/json" }),
      "msime-personal-dictionary-example.json",
    );
  };

  const countByKind = entries
    ? Array.from(new Set(entries.map((entry) => entry.kind)))
        .map((kind) => {
          const count = entries.filter((entry) => entry.kind === kind).length;
          return `${personalDictionaryKindTitle(kind, text)} ${text(`${count} 条`, String(count))}`;
        })
        .join(" · ")
    : "";

  const os = platform === "ios" ? " iOS " : platform === "android" ? " Android " : "";
  const note = text(
    `导入 Apple 兼容的 JSON 词条，确认后加入${os}键盘同步队列；文件内容不会上传。`,
    `Import Apple-compatible JSON entries into the${os || " "}keyboard sync queue. The file stays on this device.`,
  );
  const content = (
    <>
      <SettingsManagerActions>
        <ActionButton
          action={() => input.current?.click()}
          disabled={busy}
          label={text("选择 JSON 文件", "Choose JSON file")}
        />
        <ActionButton
          action={saveExample}
          disabled={busy}
          label={text("保存示例文件", "Save example file")}
        />
        <input
          ref={input}
          hidden
          type="file"
          aria-label={text("选择个人词库 JSON 文件", "Choose personal dictionary JSON file")}
          accept=".json,application/json"
          onChange={(event) => {
            void chooseFile(event.currentTarget.files?.[0]);
            event.currentTarget.value = "";
          }}
        />
      </SettingsManagerActions>
      {busy && (
        <StatusMessage role="status">
          {text("正在读取或加入同步队列…", "Reading or queuing entries…")}
        </StatusMessage>
      )}
      {fileName && entries && (
        <div className={settings.importPreview}>
          <strong>{fileName}</strong>
          <span>
            {text(
              `已校验 ${entries.length} 条（${countByKind}），确认后逐条同步。`,
              `Validated entries: ${entries.length} (${countByKind}). Confirm to queue them for sync.`,
            )}
          </span>
          {entries.map((entry, index) => (
            <div key={`${entry.kind}-${entry.key}-${index}`}>
              <span>{entry.value}</span>
              <code>
                {personalDictionaryKindTitle(entry.kind, text)} · {entry.key}
              </code>
            </div>
          ))}
        </div>
      )}
      {error && <ErrorAlert>{error}</ErrorAlert>}
      {notice && <SettingsNotice role="status">{notice}</SettingsNotice>}
      {entries && (
        <ActionButton
          action={() => void importEntries()}
          className="primary"
          disabled={busy}
          label={text("确认导入", "Confirm import")}
        />
      )}
    </>
  );
  if (embedded) {
    return (
      <SettingsManagerBlock role="group" aria-label={title}>
        {/* 嵌在别的组里时没有组名可挂，「?」跟在这一块的标题后面。 */}
        <div className="flex items-center gap-1">
          <span className={rowTitle} data-row-title="">
            {title}
          </span>
          <InfoTip subject={title}>{note}</InfoTip>
        </div>
        {content}
      </SettingsManagerBlock>
    );
  }
  return (
    <GroupList title={title}>
      <SettingsGroupNote>{note}</SettingsGroupNote>
      <SettingsManagerBlock>{content}</SettingsManagerBlock>
    </GroupList>
  );
}
