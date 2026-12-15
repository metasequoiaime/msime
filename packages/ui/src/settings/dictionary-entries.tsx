import { useId, type RefObject } from "react";
import type {
  DictionaryEntry,
  DictionaryLookupEntry,
  DictionaryLookupKind,
  LocalDictionaryKind,
} from "../dictionary/dictionary-file";
import { dictionaryKindKeyHint } from "../dictionary/dictionary-messages";
import { localDictionaryKinds, resourceDictionaryKinds } from "../dictionary/dictionary-kinds";
import * as settings from "./settings-style";
import { SettingsPhraseForm } from "./settings-phrase-form";
import { InfoTip } from "../core/info-tip";
import { ActionButton } from "./action-button";
import { QUICK_PHRASE_DICTIONARY_CURSOR_NOTE } from "./plugin-editor-model";
import { SettingsEmptyMessage } from "./settings-empty-message";
import { useSettingsText } from "./settings-language";

export interface DictionaryPhraseForm {
  key: string;
  value: string;
  weight: number;
  previous: DictionaryEntry | null;
}

export interface DictionaryEntriesProps {
  kind: LocalDictionaryKind;
  /** macOS 设置允许调整或删除随包快捷短语；其他共享宿主继续保持基础词库只读。 */
  allowBundledActions?: boolean;
  entries: DictionaryEntry[];
  form: DictionaryPhraseForm | null;
  busy: boolean;
  emptyMessage?: string;
  listRef: RefObject<HTMLUListElement | null>;
  onFormChange: (form: DictionaryPhraseForm) => void;
  onSave: () => void;
  onCancel: () => void;
  onEdit: (entry: DictionaryEntry) => void;
  onRemove: (entry: DictionaryEntry) => void;
}

/** 本地词条的单页编辑与查询结果。 */
export function DictionaryEntries({
  kind,
  allowBundledActions = false,
  entries,
  form,
  busy,
  emptyMessage,
  listRef,
  onFormChange,
  onSave,
  onCancel,
  onEdit,
  onRemove,
}: DictionaryEntriesProps) {
  const text = useSettingsText();
  const keyHintId = useId();
  const keyHint = dictionaryKindKeyHint(kind, text);
  return (
    <>
      {form && (
        // 每一栏都是标题在上、输入框在下，栏高一致，按底边对齐后三个框和按钮才齐。
        <SettingsPhraseForm>
          <label className={settings.field}>
            {text("编码", "Code")}
            <input
              className={settings.fieldInput}
              value={form.key}
              readOnly={form.previous?.source === "bundled"}
              aria-describedby={keyHint ? keyHintId : undefined}
              onChange={(event) => onFormChange({ ...form, key: event.target.value })}
            />
          </label>
          <label className={settings.field}>
            {/* 光标标记怎么写是解释：在 label 里只能放悬停的「?」，文本框照旧以 label 命名。「?」和标题同一行，放在输入框前面，不在框下面另起一行。 */}
            <span className={settings.fieldTitleRow}>
              {kind === "quick_phrase" ? text("短语", "Phrase") : text("词条", "Entry")}
              {kind === "quick_phrase" && (
                <InfoTip passive subject={text("短语", "Phrase")}>
                  {text(
                    QUICK_PHRASE_DICTIONARY_CURSOR_NOTE,
                    'Use ${cursor} to place the caret after inserting the phrase. For example, title:"${cursor}" places it between the quotes. Only the first marker sets the position. Write $${cursor} to insert the marker literally, including in older phrases. In editors without caret positioning, the caret stays at the end.',
                  )}
                </InfoTip>
              )}
            </span>
            <input
              className={settings.fieldInput}
              value={form.value}
              readOnly={form.previous?.source === "bundled"}
              onChange={(event) => onFormChange({ ...form, value: event.target.value })}
            />
          </label>
          <label className={settings.field}>
            {text("权重", "Weight")}
            <input
              className={settings.fieldNumberInput}
              type="number"
              value={form.weight}
              onChange={(event) => onFormChange({ ...form, weight: Number(event.target.value) })}
            />
          </label>
          <div className={settings.phraseFormActions}>
            <ActionButton
              action={onSave}
              ariaBusy={busy}
              className="primary"
              disabled={busy}
              label={text("保存", "Save")}
            />
            <ActionButton action={onCancel} disabled={busy} label={text("取消", "Cancel")} />
          </div>
          {/* 编码长度是输入约束，常驻显示；放在整行末尾独占一行，不塞进「编码」那一栏把它撑高。 */}
          {keyHint && (
            <small id={keyHintId} className={settings.keyHint}>
              {keyHint}
            </small>
          )}
        </SettingsPhraseForm>
      )}
      <DictionaryEntryList
        kind={kind}
        allowBundledActions={allowBundledActions}
        resource={false}
        entries={entries}
        busy={busy}
        emptyMessage={emptyMessage}
        listRef={listRef}
        onEdit={onEdit}
        onRemove={onRemove}
      />
    </>
  );
}

/** 查询结果共用同一列表；资源类型即使来源标记异常也不出现写入操作。`resource` 由调用方说明：粤语既是个人词库也是资源词库，只看种类分不出来。 */
export function DictionaryEntryList({
  kind,
  allowBundledActions = false,
  resource,
  entries,
  busy,
  emptyMessage,
  listRef,
  onEdit,
  onRemove,
}: {
  kind: DictionaryLookupKind;
  allowBundledActions?: boolean;
  resource: boolean;
  entries: DictionaryLookupEntry[];
  busy: boolean;
  emptyMessage?: string;
  listRef: RefObject<HTMLUListElement | null>;
  onEdit?: (entry: DictionaryEntry) => void;
  onRemove?: (entry: DictionaryEntry) => void;
}) {
  const text = useSettingsText();
  const columns = resource ? settings.phraseResourceColumns : settings.phrasePersonalColumns;
  const reading = kind === "japanese" || kind === "korean_hanja";
  const label =
    (resource ? resourceDictionaryKinds : localDictionaryKinds).find(
      ([value]) => value === kind,
    )?.[1] ?? "词库";

  return entries.length === 0 ? (
    <SettingsEmptyMessage compact>
      {emptyMessage ||
        text(`输入关键词后查看${label}词条`, "Enter a word or code to find entries.")}
    </SettingsEmptyMessage>
  ) : (
    <div className={settings.phraseTable}>
      <div className={`${settings.phraseListHeader} ${columns}`} aria-hidden="true">
        <span>{reading ? text("读音", "Reading") : text("编码", "Code")}</span>
        <span>{kind === "quick_phrase" ? text("短语", "Phrase") : text("词条", "Entry")}</span>
        {!resource && (
          <>
            <span className="text-right">{text("权重", "Weight")}</span>
            <span>{text("来源", "Source")}</span>
            <span className="text-right">{text("操作", "Actions")}</span>
          </>
        )}
      </div>
      <ul
        ref={listRef}
        className={settings.phraseList}
        aria-label={text("词库查询结果", "Dictionary results")}
      >
        {entries.map((entry, index) => (
          <li
            key={`${entry.key}-${entry.value}-${index}`}
            className={`${settings.phraseListItem} ${columns}`}
          >
            <code className={settings.phraseEntryKey} title={entry.key}>
              {entry.key}
            </code>
            <span className={settings.phraseEntryValue} title={entry.value}>
              {entry.value}
            </span>
            {!resource && (
              <>
                <small className="text-right text-muted" title={text("权重", "Weight")}>
                  {entry.weight}
                </small>
                <small className="text-xs text-muted">
                  {entry.source === "bundled" ? text("内置", "Built-in") : text("个人", "Personal")}
                </small>
                <span className={settings.phraseEntryActions}>
                  {(entry.source !== "bundled" ||
                    (allowBundledActions && kind === "quick_phrase")) &&
                    onEdit &&
                    onRemove && (
                      <>
                        <ActionButton
                          action={() => onEdit(entry as DictionaryEntry)}
                          disabled={busy}
                          label={
                            entry.source === "bundled"
                              ? text("调权重", "Adjust weight")
                              : text("编辑", "Edit")
                          }
                        />
                        <ActionButton
                          action={() => onRemove(entry as DictionaryEntry)}
                          disabled={busy}
                          label={text("删除", "Delete")}
                        />
                      </>
                    )}
                </span>
              </>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
