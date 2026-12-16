import { CloudDictionaryItem } from "./cloud-dictionary-item";
import { useSettingsText } from "../settings/settings-language";

export interface CloudDictionaryEntryCardEntry {
  code: string;
  word: string;
  weight: number;
}

export interface CloudDictionaryEntryCardProps {
  entry: CloudDictionaryEntryCardEntry;
  editLabel: string;
  busy?: boolean;
  onEdit: () => void;
  onRemove: () => void;
  onDownload?: () => void;
}

/** Shared editable dictionary entry card used by the cloud list and complete catalog panels. */
export function CloudDictionaryEntryCard({
  entry,
  editLabel,
  busy = false,
  onEdit,
  onRemove,
  onDownload,
}: CloudDictionaryEntryCardProps) {
  const text = useSettingsText();
  return (
    <CloudDictionaryItem
      ariaLabel={editLabel}
      busy={busy}
      onClick={onEdit}
      actions={
        <>
          {onDownload && (
            <button
              type="button"
              className="secondary"
              aria-label={text(`下载到本机 ${entry.word}`, `Download ${entry.word} to this device`)}
              onClick={onDownload}
              disabled={busy}
            >
              {text("下载到本机", "Download")}
            </button>
          )}
          <button type="button" className="secondary" onClick={onEdit} disabled={busy}>
            {text("编辑", "Edit")}
          </button>
          <button type="button" className="secondary" onClick={onRemove} disabled={busy}>
            {text("删除", "Delete")}
          </button>
        </>
      }
    >
      <strong>{entry.word}</strong>
      <small>
        {entry.code} · {text(`权重 ${entry.weight}`, `Weight ${entry.weight}`)}
      </small>
    </CloudDictionaryItem>
  );
}
