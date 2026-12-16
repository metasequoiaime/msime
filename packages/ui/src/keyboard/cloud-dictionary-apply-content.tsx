import { useSettingsText } from "../settings/settings-language";
import type {
  CloudDictionarySnapshotMetadata,
  CloudDictionarySnapshotRequest,
} from "./panel-client";
import * as cloud from "./cloud-panel-style";

export interface CloudDictionaryApplyContentProps {
  localVersion: string | null;
  request: CloudDictionarySnapshotRequest | null;
  preview: CloudDictionarySnapshotMetadata | null;
  canApply: boolean;
  busy: boolean;
  appliesInPanel: boolean;
  onDownload: () => void;
  onRefresh: () => void;
  onEnqueue: () => void;
  onDiscardPreview: () => void;
  onCancel: () => void;
}

const englishSnapshotStatuses: Record<CloudDictionarySnapshotRequest["status"], string> = {
  queued: "Queued",
  preparing: "Preparing",
  applied: "Applied",
  conflict: "Conflict",
  failed: "Failed",
  cancelled: "Canceled",
};

export function CloudDictionaryApplyContent({
  localVersion,
  request,
  preview,
  canApply,
  busy,
  appliesInPanel,
  onDownload,
  onRefresh,
  onEnqueue,
  onDiscardPreview,
  onCancel,
}: CloudDictionaryApplyContentProps) {
  const text = useSettingsText();
  return (
    <>
      <section
        className={cloud.dictionarySection}
        aria-label={text("准备本机词库", "Prepare local dictionary")}
      >
        <h2>{text("准备本机词库", "Prepare local dictionary")}</h2>
        <p className={cloud.dictionaryNote}>
          {text(
            "请启用水杉键盘并打开一次，让宿主提供当前本机词库版本。测试区或编辑器内容不会上传。",
            "Enable and open the Metasequoia keyboard to read your local dictionary version. Text from the test area and editors stays on your device.",
          )}
        </p>
        <div className={cloud.dictionarySnapshotFact}>
          {localVersion ? (
            <>
              <strong>{text("已获取本机词库版本", "Local dictionary version detected")}</strong>
              <small>{localVersion}</small>
            </>
          ) : (
            <strong>{text("尚未获取本机词库版本", "Local dictionary version unavailable")}</strong>
          )}
        </div>
        <button
          className={cloud.dictionaryButton}
          type="button"
          onClick={onDownload}
          disabled={
            busy || !localVersion || request?.status === "queued" || request?.status === "preparing"
          }
        >
          {text("下载云词库并预览", "Download and preview cloud dictionary")}
        </button>
        <button
          type="button"
          className="secondary"
          onClick={() => void onRefresh()}
          disabled={busy}
        >
          {text("刷新状态", "Refresh status")}
        </button>
      </section>
      {preview && (
        <section
          className={cloud.dictionarySection}
          aria-label={text("确认应用", "Confirm and apply")}
        >
          <h2>{text("确认应用", "Confirm and apply")}</h2>
          <p className={cloud.dictionaryNote}>
            {text(
              `云端 revision ${preview.cloudRevision} · ${preview.records} 条记录 · ${preview.bytes} 字节`,
              `Cloud revision ${preview.cloudRevision} · ${preview.records} records · ${preview.bytes} bytes`,
            )}
          </p>
          <p className={cloud.dictionaryNote}>
            {text(
              `词条 ${preview.entries} · 覆盖 ${preview.overlays} · 固定 ${preview.positions} · 选择 ${preview.selections}`,
              `Entries ${preview.entries} · Overrides ${preview.overlays} · Pinned positions ${preview.positions} · Selections ${preview.selections}`,
            )}
          </p>
          <button type="button" onClick={onEnqueue} disabled={busy || !canApply}>
            {text("替换本机词库", "Replace local dictionary")}
          </button>
          <button type="button" className="secondary" onClick={onDiscardPreview} disabled={busy}>
            {text("丢弃预览", "Discard preview")}
          </button>
        </section>
      )}
      {request && (
        <section
          className={cloud.dictionarySection}
          aria-label={text("处理结果", "Snapshot status")}
        >
          <h2>{text("处理结果", "Snapshot status")}</h2>
          <p className={cloud.dictionaryNote}>
            {text(
              `状态：${request.status} · 云端 revision ${request.cloudRevision}`,
              `Status: ${englishSnapshotStatuses[request.status]} · Cloud revision ${request.cloudRevision}`,
            )}
          </p>
          {appliesInPanel && (request.status === "queued" || request.status === "preparing") && (
            <p className={cloud.dictionaryNote}>
              {text(
                "快照只在这个面板开着时应用，关掉面板会停在待应用；之后输入改变了本机词库，这份快照会因冲突作废。",
                "Keep this panel open to apply the snapshot. Changes to the local dictionary while the snapshot is queued will invalidate it.",
              )}
            </p>
          )}
          {(request.status === "queued" || request.status === "preparing") && (
            <button type="button" className="secondary" onClick={onCancel} disabled={busy}>
              {text("取消待应用快照", "Cancel pending snapshot")}
            </button>
          )}
        </section>
      )}
    </>
  );
}
