import { useId, useState } from "react";
import { useConfirm } from "../core/confirm";
import { formatZhNumber } from "../core/format-number";
import { GroupList, NavRow } from "../core/platform-controls";
import * as controls from "../core/platform-controls-style";
import { useToast } from "../core/toast";
import { useLatestRef } from "../core/use-latest-ref";
import { SwitchRow } from "../settings/switch-row";
import * as settings from "../settings/settings-style";
import {
  CANTONESE_NEW_WORD_WEIGHT,
  displayPinyinCode,
  type DictionaryCollection,
  type DictionaryCollectionsView,
} from "./dictionary-collections";
import { DictionaryWordDialog } from "./dictionary-edit-dialogs";
import { Badge, PlusGlyph } from "./dictionary-detail-parts";
import type { DictionaryClient } from "./dictionary-contracts";
import { useBuiltinDictionaryEntries } from "./use-builtin-dictionary-entries";
import { SettingsSubViewHeader } from "../settings/settings-subview-header";
import { useSettingsText } from "../settings/settings-language";

/** 删除这类危险操作：一行红字，没有图标和箭头。 */
function DangerRow({
  title,
  disabled,
  onClick,
}: {
  title: string;
  disabled?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      className={`${controls.navRow} ${controls.navRowButton}`}
      disabled={disabled}
      onClick={onClick}
    >
      {/* 颜色给到文字上：行本身的样式固定用正文色。 */}
      <span
        className="flex min-h-[52px] min-w-0 flex-1 items-center text-[16px] text-danger"
        data-row-title=""
      >
        {title}
      </span>
    </button>
  );
}

/** 一个命名词库：启用开关、条数、添加词条和删除。集合接口不列出单个集合的词条，所以和 Android 一样只显示条数。 */
export function CollectionDetail({
  collection,
  busy,
  onEnabled,
  onAddWord,
  onDelete,
}: {
  collection: DictionaryCollection;
  busy: boolean;
  onEnabled: (enabled: boolean) => void;
  onAddWord: (word: string, code: string) => Promise<DictionaryCollectionsView | undefined>;
  onDelete: () => Promise<void>;
}) {
  const text = useSettingsText();
  const [adding, setAdding] = useState(false);
  const { confirm, confirmation } = useConfirm();
  const entries = formatZhNumber(collection.entry_count);
  const pendingCount = formatZhNumber(collection.pending);
  const pending =
    collection.pending > 0
      ? text(`，还有 ${pendingCount} 条等键盘同步`, ` · Pending keyboard sync: ${pendingCount}`)
      : "";
  return (
    <>
      <SettingsSubViewHeader title={collection.name} />
      <GroupList>
        <SwitchRow
          title={text("启用此词库", "Enable this dictionary")}
          detail={`${text(`${entries} 条`, `Entries: ${entries}`)}${pending}`}
          checked={collection.enabled}
          disabled={busy}
          onChange={onEnabled}
        />
      </GroupList>
      <GroupList>
        <NavRow
          variant="me"
          icon={
            <Badge>
              <PlusGlyph />
            </Badge>
          }
          title={text("添加词条", "Add entry")}
          disabled={busy}
          onClick={() => setAdding(true)}
        />
      </GroupList>
      <GroupList>
        <DangerRow
          title={text("删除此词库", "Delete this dictionary")}
          disabled={busy}
          onClick={async () => {
            const confirmed = await confirm({
              title: text(`删除「${collection.name}」？`, `Delete “${collection.name}”?`),
              message: text(
                "这个词库带来的词会从候选里去掉，你自己加过的词会留下。",
                "This removes the dictionary’s entries from suggestions. Entries you added separately will stay.",
              ),
              confirmLabel: text("删除", "Delete"),
              cancelLabel: text("取消", "Cancel"),
              danger: true,
            });
            if (confirmed) await onDelete();
          }}
        />
      </GroupList>
      {adding && (
        <DictionaryWordDialog
          onClose={() => setAdding(false)}
          onSubmit={async (word, code) => {
            if (await onAddWord(word, code)) setAdding(false);
          }}
        />
      )}
      {confirmation}
    </>
  );
}

/** 内置拼音词库：始终启用，可以搜词条、加词和导出自己加过的词。`kind` 为 `cantonese` 时是粤语词库：只有自己加的粤语词，粤语方案打字时和发布的粤语词一起出候选。 */
export function BuiltinDictionaryDetail({
  dictionary,
  count,
  onExport,
  kind = "pinyin",
}: {
  dictionary: DictionaryClient;
  count: number | null;
  onExport?: () => Promise<string>;
  kind?: "pinyin" | "cantonese";
}) {
  const toast = useToast();
  const text = useSettingsText();
  const currentText = useLatestRef(text);
  const cantonese = kind === "cantonese";
  const { query, setQuery, entries, more, loading, reload, loadMore } = useBuiltinDictionaryEntries(
    { dictionary, kind, onNotice: toast },
  );
  const [adding, setAdding] = useState(false);
  const searchId = useId();
  const searchLabel = text("搜索词条", "Search entries");
  const title = cantonese
    ? text("粤语词库", "Cantonese dictionary")
    : text("拼音词库", "Pinyin dictionary");
  const enabledStatus = cantonese
    ? text("粤语方案始终启用", "Always enabled for Cantonese input")
    : text("内置词库始终启用", "Built-in dictionary is always enabled");
  const personalCount = count
    ? text(
        `，有 ${formatZhNumber(count)} 条自己的词`,
        ` · Personal entries: ${formatZhNumber(count)}`,
      )
    : "";

  return (
    <>
      <SettingsSubViewHeader title={title} />
      <GroupList>
        <SwitchRow
          title={text("启用此词库", "Enable this dictionary")}
          detail={enabledStatus + personalCount}
          checked
          disabled
          onChange={() => undefined}
        />
      </GroupList>
      <label htmlFor={searchId} className="sr-only">
        {searchLabel}
      </label>
      <input
        id={searchId}
        type="search"
        className="box-border h-10 w-full rounded-full border-0 px-4 text-[15px] [background:var(--p-group-bg)] [color:var(--p-text)]"
        placeholder={searchLabel}
        value={query}
        onChange={(event) => setQuery(event.target.value)}
      />
      {/* 与 Android 的词库详情页一样：词条和「添加词条」在同一张卡片里，导出单独一张。 */}
      <GroupList>
        {entries.map((entry) => (
          <div
            key={`${entry.key}\u0000${entry.value}`}
            className="flex min-h-[48px] items-center gap-3 px-3.5 py-2"
          >
            <span className="min-w-0 flex-1">
              <span className="block truncate text-[16px] [color:var(--p-text)]">
                {entry.value}
              </span>
              <span className="block truncate text-[12px] [color:var(--p-sub)]">
                {cantonese ? entry.key : displayPinyinCode(entry.key)}
              </span>
            </span>
            <span className="shrink-0 text-[13px] [color:var(--p-sub)]">{entry.weight}</span>
          </div>
        ))}
        {!loading && entries.length === 0 && (
          <p className={settings.groupNote}>
            {query
              ? text("没有匹配的词条。", "No matching entries.")
              : cantonese
                ? text(
                    "还没有自己加的粤语词。加进来的词在粤语方案里打同样的粤拼时出现。",
                    "No personal Cantonese entries yet. Added entries appear as suggestions when you type their Jyutping.",
                  )
                : text(
                    "还没有自己添加或学到的词。输入拼音可以搜索内置词条。",
                    "No personal or learned entries yet. Enter Pinyin to search the built-in dictionary.",
                  )}
          </p>
        )}
        {more && (
          <NavRow
            variant="me"
            title={loading ? text("正在读取…", "Loading…") : text("加载更多", "Load more")}
            disabled={loading}
            onClick={() => void loadMore()}
          />
        )}
        <NavRow
          variant="me"
          icon={
            <Badge>
              <PlusGlyph />
            </Badge>
          }
          title={text("添加词条", "Add entry")}
          onClick={() => setAdding(true)}
        />
      </GroupList>
      {onExport && (
        <GroupList>
          <NavRow
            variant="me"
            title={text("导出词库", "Export dictionary")}
            description={
              cantonese
                ? text("导出自己加过的粤语词条", "Export personal Cantonese entries")
                : text("导出自己加过的拼音词条", "Export personal Pinyin entries")
            }
            onClick={() => void onExport().then((message) => message && toast(message))}
          />
        </GroupList>
      )}
      {adding && (
        <DictionaryWordDialog
          cantonese={cantonese}
          onClose={() => setAdding(false)}
          onSubmit={async (word, code) => {
            try {
              await dictionary.edit(
                null,
                {
                  kind,
                  key: code,
                  value: word,
                  weight: cantonese ? CANTONESE_NEW_WORD_WEIGHT : 10,
                },
                `phone-dictionary-${Date.now()}`,
              );
              setAdding(false);
              toast(currentText.current("已添加", "Entry added"));
              void reload();
            } catch {
              toast(
                currentText.current(
                  "添加失败，请稍后重试。",
                  "Could not add the entry. Try again.",
                ),
              );
            }
          }}
        />
      )}
    </>
  );
}
