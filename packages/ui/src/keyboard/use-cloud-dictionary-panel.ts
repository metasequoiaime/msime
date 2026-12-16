import { useEffect, useState } from "react";
import { useConfirm } from "../core/confirm";
import { useLatestRef } from "../core/use-latest-ref";
import { useSettingsText, type SettingsText } from "../settings/settings-language";
import { usePanelAction } from "./use-panel-action";
import { cloudDictionaryErrorMessage } from "./cloud-dictionary-errors";
import { cloudDictionaryEntries, cloudResponseInteger } from "./cloud-response";
import { removeQuickPhraseSnapshotRecords } from "./cloud-quick-phrase-snapshot";
import type { CloudDictionaryEntryFormValue } from "./cloud-dictionary-entry-form";
import type {
  CloudDictionaryKind,
  CloudDictionaryEntry,
  CloudDictionaryPanelClient,
} from "./panel-client";

/** 管理云词库列表、编辑状态和带代次保护的面板交互。 */
export function useCloudDictionaryPanel(client: CloudDictionaryPanelClient, embedded = false) {
  const text = useSettingsText();
  const currentText = useLatestRef(text);
  const liveText: SettingsText = (chinese, english) => currentText.current(chinese, english);
  const { confirm, dismiss, confirmation } = useConfirm();
  const [kind, setKind] = useState<CloudDictionaryKind>("pinyin");
  const [search, setSearch] = useState("");
  const [offset, setOffset] = useState(0);
  const [entries, setEntries] = useState<CloudDictionaryEntry[]>([]);
  const [hasMore, setHasMore] = useState(false);
  const [loadError, setLoadError] = useState(false);
  const [form, setForm] = useState<{
    entry: CloudDictionaryEntry | null;
    code: string;
    word: string;
    weight: number;
  } | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const { busy, busyRef, revisionRef, run, invalidate, isCurrent } = usePanelAction(
    setNotice,
    (error, fallback) => cloudDictionaryErrorMessage(error, fallback, liveText),
  );
  const searchRef = useLatestRef(search);

  async function load(
    revision: number,
    nextOffset: number,
    nextSearch: string,
    nextKind: CloudDictionaryKind,
  ) {
    let result;
    try {
      result = await client.request({
        operation: "list",
        kind: nextKind,
        offset: nextOffset,
        search: nextSearch,
      });
    } catch (error) {
      if (isCurrent(revision)) {
        setEntries([]);
        setHasMore(false);
        setForm(null);
      }
      throw error;
    }
    if (!isCurrent(revision)) return;
    setEntries(cloudDictionaryEntries<CloudDictionaryEntry>(result));
    setOffset(cloudResponseInteger(result.offset) ? result.offset : nextOffset);
    setHasMore(result.has_more === true);
  }

  function refresh(nextOffset = 0, nextSearch = searchRef.current, nextKind = kind) {
    const failure = () =>
      liveText(
        "无法加载云词库，请检查网络后重试。",
        "Could not load the cloud dictionary. Check your network connection and try again.",
      );
    return run(async (revision) => {
      try {
        await load(revision, nextOffset, nextSearch, nextKind);
        if (isCurrent(revision)) {
          setLoadError(false);
          setNotice(liveText("云词库已刷新", "Cloud dictionary refreshed."));
        }
      } catch (error) {
        if (isCurrent(revision)) {
          setLoadError(true);
          setNotice(cloudDictionaryErrorMessage(error, failure(), liveText));
        }
      }
    }, failure());
  }

  useEffect(() => {
    invalidate();
    dismiss();
    setEntries([]);
    setOffset(0);
    setHasMore(false);
    setForm(null);
    const timer = window.setTimeout(() => void refresh(0), embedded ? 280 : 0);
    return () => {
      window.clearTimeout(timer);
      invalidate();
    };
  }, [client, dismiss, invalidate, embedded, embedded ? kind : null, embedded ? search : null]);

  function beginAdd() {
    if (!busyRef.current) setForm({ entry: null, code: "", word: "", weight: 100000 });
  }
  function beginEdit(entry: CloudDictionaryEntry) {
    if (!busyRef.current)
      setForm({ entry, code: entry.code, word: entry.word, weight: entry.weight });
  }

  async function reloadAfterMutation(revision: number, success: () => string) {
    if (!isCurrent(revision)) return;
    try {
      await load(revision, 0, searchRef.current, kind);
      if (isCurrent(revision)) setNotice(success());
    } catch {
      if (isCurrent(revision)) {
        setEntries([]);
        setOffset(0);
        setHasMore(false);
        setNotice(
          `${success()}${liveText("，但列表刷新失败，请重新查询", " Could not refresh the list. Search again.")}`,
        );
      }
    }
  }

  function save() {
    if (busyRef.current) return;
    if (!form || !form.code.trim() || !form.word.trim()) {
      setNotice(text("编码和词条不能为空", "Enter both a code and an entry."));
      return;
    }
    return run(
      async (revision) => {
        const code = form.code.trim();
        const word = form.word;
        if (form.entry) {
          await client.request({
            operation: "update",
            kind,
            id: form.entry.id,
            code,
            word,
            weight: form.weight,
            revision: form.entry.revision,
          });
        } else {
          await client.request({ operation: "add", kind, code, word, weight: form.weight });
        }
        if (!isCurrent(revision)) return;
        setForm(null);
        await reloadAfterMutation(revision, () => liveText("云词条已保存", "Cloud entry saved."));
      },
      text(
        "云词条保存失败，请刷新后重试",
        "Could not save the cloud entry. Refresh and try again.",
      ),
    );
  }

  function remove(entry: CloudDictionaryEntry) {
    return run(
      async (revision) => {
        await client.request({ operation: "delete", kind, id: entry.id, revision: entry.revision });
        if (!isCurrent(revision)) return;
        setForm((current) => (current?.entry?.id === entry.id ? null : current));
        await reloadAfterMutation(revision, () => liveText("云词条已删除", "Cloud entry deleted."));
      },
      text(
        "云词条删除失败，请刷新后重试",
        "Could not delete the cloud entry. Refresh and try again.",
      ),
    );
  }

  async function confirmRemove(entry: CloudDictionaryEntry) {
    if (busyRef.current) return;
    const revision = revisionRef.current;
    const confirmed = await confirm({
      title: text("删除云词条", "Delete cloud entry"),
      message: text(
        `“${entry.word}”只会从云端删除，本机词库不会改变。`,
        `Delete “${entry.word}” from the cloud dictionary?`,
      ),
      confirmLabel: text("删除", "Delete"),
      cancelLabel: text("取消", "Cancel"),
      danger: true,
    });
    // 确认期间可能更换客户端或开始其他操作，回答后重新核对代次和互斥。
    if (!confirmed || !isCurrent(revision) || busyRef.current) return;
    void remove(entry);
  }

  async function downloadToLocal(entry: CloudDictionaryEntry) {
    if (busyRef.current || !client.downloadToLocal) return;
    const revision = revisionRef.current;
    const confirmed = await confirm({
      title: text("加入本机词典", "Add to this device"),
      message: text(
        `云词条“${entry.word}”会被加入本机个人词典。`,
        `Add “${entry.word}” to the personal dictionary on this device?`,
      ),
      confirmLabel: text("加入", "Add"),
      cancelLabel: text("取消", "Cancel"),
    });
    if (!confirmed || !isCurrent(revision) || busyRef.current || !client.downloadToLocal) return;
    const download = client.downloadToLocal;
    return run(
      async (revision) => {
        await download(entry);
        if (isCurrent(revision))
          setNotice(
            liveText("云词条已加入本机词典队列", "Entry queued for the dictionary on this device."),
          );
      },
      text("加入本机词典失败，请重试", "Could not add the entry to this device. Try again."),
    );
  }

  function changeKind(next: CloudDictionaryKind) {
    if (busyRef.current || next === kind) return;
    setKind(next);
    setForm(null);
    setOffset(0);
    setEntries([]);
    setHasMore(false);
    if (!embedded) void refresh(0, searchRef.current, next);
  }
  function changeForm(patch: Partial<CloudDictionaryEntryFormValue>) {
    setForm((current) => (current ? { ...current, ...patch } : null));
  }

  function cancelForm() {
    setForm(null);
  }

  function clearQuickPhrases() {
    if (kind !== "quick" || !client.snapshot || client.snapshotNative || busyRef.current) return;
    return run(
      async (revision) => {
        const exported = await client.request({ operation: "snapshot_export" });
        if (!isCurrent(revision)) return;
        const snapshotText = exported.text ?? exported.content;
        if (typeof snapshotText !== "string" || !snapshotText) throw new Error("invalid snapshot");
        const filtered = await removeQuickPhraseSnapshotRecords(snapshotText);
        if (!isCurrent(revision)) return;
        if (!filtered.entries) {
          setNotice(
            liveText(
              "当前没有可清空的云端快捷短语。",
              "There are no cloud quick phrases to clear.",
            ),
          );
          return;
        }
        const confirmed = await confirm({
          title: liveText("清空云端快捷短语", "Clear cloud quick phrases"),
          message: liveText(
            `将永久删除 ${filtered.entries} 条云端快捷短语，本机词库不受影响。此操作无法撤销。`,
            `Permanently delete ${filtered.entries} quick phrases from the cloud dictionary?`,
          ),
          confirmLabel: liveText("清空", "Clear"),
          cancelLabel: liveText("取消", "Cancel"),
          danger: true,
        });
        if (!confirmed || !isCurrent(revision)) return;
        const preview = await client.request({
          operation: "snapshot_restore_preview",
          text: filtered.text,
        });
        if (
          !isCurrent(revision) ||
          !preview.snapshot ||
          typeof preview.expectedRevision !== "number"
        )
          throw new Error("invalid snapshot preview");
        // 清空是基于导出版本的定向删除；确认期间有其他更新时，不用较新的预览版本覆盖回旧快照。
        if (preview.expectedRevision !== filtered.revision)
          throw Object.assign(new Error("conflict"), { code: "conflict" });
        await client.request({
          operation: "snapshot_restore",
          text: filtered.text,
          expected_sha256: preview.snapshot.sha256,
          revision: filtered.revision,
        });
        if (!isCurrent(revision)) return;
        await load(revision, 0, searchRef.current, kind);
        if (isCurrent(revision))
          setNotice(
            liveText(
              `已清空 ${filtered.entries} 条云端快捷短语。`,
              `Cloud quick phrases removed: ${filtered.entries}.`,
            ),
          );
      },
      text(
        "清空云端快捷短语失败，云端词库未改变，请刷新后重试",
        "Could not clear cloud quick phrases. Refresh and try again.",
      ),
    );
  }

  return {
    confirmation,
    kind,
    search,
    setSearch,
    offset,
    entries,
    hasMore,
    loadError,
    form,
    notice: notice ?? text("管理当前账号的云端词条", "Manage the cloud entries in your account."),
    busy,
    refresh,
    beginAdd,
    beginEdit,
    save,
    confirmRemove,
    downloadToLocal,
    changeKind,
    changeForm,
    cancelForm,
    clearQuickPhrases,
  };
}

export type CloudDictionaryPanelState = ReturnType<typeof useCloudDictionaryPanel>;
