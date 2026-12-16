import type { InputScheme } from "../core/input-scheme";
import type { Dispatch, SetStateAction } from "react";

import { GroupList } from "../core/platform-controls";
import { schemeTableModeNote } from "./plugin-catalog-helpers";
import { PluginViewHeader } from "./plugin-view-header";
import type { MentionEntry, PluginSettingsPage } from "./plugin-types";
import { ActionButton } from "./action-button";
import { SettingsInputField } from "./settings-input-field";
import { SettingsManagerNote } from "./settings-manager-note";
import { SettingsGroupNote } from "./settings-group-note";
import { SettingsManagerActions } from "./settings-manager-actions";
import { SettingsPhraseForm } from "./settings-phrase-form";
import { SettingsManagerBlock } from "./settings-manager-block";
import { SettingsWarning } from "./settings-warning";
import { useSettingsText, type SettingsText } from "./settings-language";

/** `client-services::plugins::mentions::MAX_ENTRIES`. */
export const MAX_MENTIONS = 1000;
/** `mentions::MAX_TEXT_UTF16`: the Windows candidate pipe's text field. */
const MAX_MENTION_TEXT_UTF16 = 199;
/** `mentions::MAX_KEY_BYTES`. */
const MAX_MENTION_KEY_BYTES = 64;
const MENTION_KEY = /^[a-z]+(?:'[a-z]+)*$/;

/** 在发送前按 `mentions::validate_entry` 指出要修正的行，宿主保存时还会校验。 */
export function mentionListIssue(
  entries: readonly MentionEntry[],
  text: SettingsText = (chinese) => chinese,
): string | null {
  if (entries.length > MAX_MENTIONS)
    return text(
      `名单最多 ${MAX_MENTIONS} 条。`,
      `The list can contain up to ${MAX_MENTIONS} entries.`,
    );
  const seen = new Set<string>();
  for (const [index, entry] of entries.entries()) {
    const row = text(`第 ${index + 1} 行`, `Row ${index + 1}`);
    const name = entry.text.trim();
    if (name.length === 0)
      return text(`${row}还没有填写名字或地点。`, `${row} needs a name or place.`);
    // String.length 按 UTF-16 代码单元计数。
    if (entry.text.length > MAX_MENTION_TEXT_UTF16)
      return text(`${row}太长了。`, `${row} is too long.`);
    if (/\p{Cc}/u.test(entry.text))
      return text(`${row}含有控制字符。`, `${row} contains a control character.`);
    if (
      entry.key.length > 0 &&
      (entry.key.length > MAX_MENTION_KEY_BYTES || !MENTION_KEY.test(entry.key))
    ) {
      return text(
        `${row}的拼音只能是小写字母，音节之间用 ' 分隔，例如 zhang'san。`,
        `${row} needs lowercase Pinyin. Separate syllables with an apostrophe, as in zhang'san.`,
      );
    }
    // 按保存后的内容比较，`saveMentions` 会去掉首尾空白。
    if (seen.has(name)) return text(`「${name}」重复了。`, `“${name}” appears more than once.`);
    seen.add(name);
  }
  return null;
}

/** @ 名单的编辑由 `usePluginsSection` 保留，离开子视图不丢失；@ 模式关闭或方案不支持时说明名单不会出候选。 */
export function PluginMentionsView({
  mentions,
  setMentions,
  issue,
  dirty,
  working,
  mode,
  scheme,
  onEnableMode,
  onOpenPage,
  onSave,
  onBack,
}: {
  mentions: MentionEntry[];
  setMentions: Dispatch<SetStateAction<MentionEntry[]>>;
  issue: string | null;
  dirty: boolean;
  working: boolean;
  /** @ 模式是否打开：`local_modes.mention`。 */
  mode: boolean;
  /** 当前输入方案；打不开 @ 模式的方案下会说明。缺省时不提示。 */
  scheme?: InputScheme;
  /** 就地打开 @ 模式；没有时改为提供跳到输入页的链接。 */
  onEnableMode?: () => void;
  onOpenPage?: (page: PluginSettingsPage) => void;
  onSave: () => void;
  onBack: () => void;
}) {
  const text = useSettingsText();
  const schemeNote = schemeTableModeNote(scheme, "名字与地点（@ 模式）");
  const updateMention = (index: number, patch: Partial<MentionEntry>) =>
    setMentions((current) =>
      current.map((entry, position) => (position === index ? { ...entry, ...patch } : entry)),
    );
  return (
    <>
      <PluginViewHeader title={text("@ 名单", "Mention list")} onBack={onBack} />
      {(!mode || schemeNote) && (
        <GroupList>
          {!mode && (
            <SettingsManagerBlock>
              <SettingsManagerNote>
                {text(
                  "@ 名字与地点（「输入 → 快捷模式」里的开关）已关闭，名单里的名字不会出候选。",
                  "Enable @ mode under Input → Quick Modes to show these names and places as candidates.",
                )}
              </SettingsManagerNote>
              {onEnableMode ? (
                <SettingsManagerActions>
                  <ActionButton
                    action={onEnableMode}
                    label={text("打开 @ 模式", "Enable @ mode")}
                  />
                </SettingsManagerActions>
              ) : (
                onOpenPage && (
                  <SettingsManagerActions>
                    <ActionButton
                      action={() => onOpenPage("input")}
                      label={text("前往输入设置", "Open input settings")}
                    />
                  </SettingsManagerActions>
                )
              )}
            </SettingsManagerBlock>
          )}
          {schemeNote && (
            <SettingsManagerBlock>
              <SettingsManagerNote>
                {text(schemeNote, "Switch to Full Pinyin, Double Pinyin, or Wubi to use @ mode.")}
              </SettingsManagerNote>
            </SettingsManagerBlock>
          )}
        </GroupList>
      )}
      <GroupList title={text("名单", "Names and places")}>
        {/* 名单怎么用、存在哪里：收进组名旁的「?」，不常驻在名单上方。 */}
        <SettingsGroupNote>
          {text(
            "在「输入 → 快捷模式」打开 @ 名字与地点后，按 @ 再输入拼音或首字母，就会从这份名单里出候选。名单只保存在本机，不随账号同步，也不会读取通讯录或位置。拼音可以留空，中文名字会自动取读音。",
            "Enable @ mode under Input → Quick Modes, then press @ and type Pinyin or initials to search this list. The list stays on this device and does not read contacts or location. Leave Pinyin blank to use the automatic pronunciation for Chinese names.",
          )}
        </SettingsGroupNote>
        <SettingsManagerBlock>
          {mentions.map((entry, index) => (
            <SettingsPhraseForm key={index}>
              <SettingsInputField
                label={text("名字或地点", "Name or place")}
                ariaLabel={text("名字或地点", "Name or place")}
                value={entry.text}
                maxLength={MAX_MENTION_TEXT_UTF16}
                onChange={(value) => updateMention(index, { text: value })}
              />
              <SettingsInputField
                label={text("拼音", "Pinyin")}
                ariaLabel={text("拼音", "Pinyin")}
                value={entry.key}
                placeholder="zhang'san"
                maxLength={MAX_MENTION_KEY_BYTES}
                autoCapitalize="off"
                spellCheck={false}
                onChange={(value) => updateMention(index, { key: value })}
              />
              <ActionButton
                action={() =>
                  setMentions((current) => current.filter((_, position) => position !== index))
                }
                ariaLabel={text(`删除第 ${index + 1} 行`, `Remove row ${index + 1}`)}
                label={text("删除", "Remove")}
              />
            </SettingsPhraseForm>
          ))}
          {issue && dirty && <SettingsWarning role="alert">{issue}</SettingsWarning>}
          <SettingsManagerActions>
            <ActionButton
              action={() => setMentions((current) => [...current, { text: "", key: "" }])}
              disabled={mentions.length >= MAX_MENTIONS}
              label={text("添加", "Add")}
            />
            <ActionButton
              action={onSave}
              className="primary"
              disabled={working || !dirty || issue !== null}
              label={text("保存名单", "Save list")}
            />
          </SettingsManagerActions>
        </SettingsManagerBlock>
      </GroupList>
    </>
  );
}
