import { Checks, GroupList } from "../core/platform-controls";
import { SettingsGroupBlock } from "./settings-group-block";
import { SettingsGroupNote } from "./settings-group-note";
import { SelectRow } from "./select-row";
import { SwitchRow } from "./switch-row";
import { useSettingsText } from "./settings-language";
import {
  harmonyToolbarOptions,
  harmonyToolbarPreferences,
  type HarmonyToolbarPreferences,
  touchToolbarOptions,
  touchToolbarPreferences,
  type TouchToolbarPreferences,
  type TouchVoiceShortcutKind,
} from "./touch-keyboard-toolbar-preferences";

export interface TouchKeyboardToolbarSectionProps {
  touchVoiceShortcut: boolean;
  voiceShortcutKind?: TouchVoiceShortcutKind;
  toolbarComponents: boolean;
  toolbar?: Partial<TouchToolbarPreferences>;
  onTouchVoiceShortcutChange: (enabled: boolean) => void;
  onToolbarChange: (value: TouchToolbarPreferences) => void;
  /** 宿主报告 `touch_toolbar_tools` 时（HarmonyOS 手机）给出 `harmony_toolbar` 的当前值，没存过时给空对象；不给时不画显示方式和工具开关。 */
  harmonyToolbar?: Partial<HarmonyToolbarPreferences>;
  onHarmonyToolbarChange?: (value: HarmonyToolbarPreferences) => void;
}

/** 触屏键盘顶部语音入口和工具栏按钮设置，不支持的宿主不显示空分组。 */
export function TouchKeyboardToolbarSection({
  touchVoiceShortcut,
  voiceShortcutKind = "start-voice",
  toolbarComponents,
  toolbar,
  onTouchVoiceShortcutChange,
  onToolbarChange,
  harmonyToolbar,
  onHarmonyToolbarChange,
}: TouchKeyboardToolbarSectionProps) {
  const text = useSettingsText();
  const showVoiceShortcut = voiceShortcutKind !== "hidden";
  if (!showVoiceShortcut && !toolbarComponents && !harmonyToolbar) return null;
  const toolbarValues = touchToolbarPreferences(toolbar);
  const harmonyValues = harmonyToolbar && harmonyToolbarPreferences(harmonyToolbar);
  // 与鸿蒙键盘的 `TouchToolbarPolicy.rowHidden` 同一条规则：选了「隐藏」或五个工具全关时，空闲时整行不显示。
  const harmonyRowHidden =
    harmonyValues !== undefined &&
    (harmonyValues.hidden || harmonyToolbarOptions.every(([key]) => !harmonyValues[key]));
  return (
    <GroupList title={text("工具栏", "Toolbar")}>
      {showVoiceShortcut && (
        <SwitchRow
          title={text("顶部语音入口", "Voice shortcut")}
          description={
            voiceShortcutKind === "last-result"
              ? text(
                  "在触屏键盘工具栏直接打开最近一次语音结果",
                  "Open the latest voice input result from the keyboard toolbar.",
                )
              : text(
                  "在键盘顶部显示一个语音按钮，点按开始语音输入",
                  "Show a button at the top of the keyboard to start voice input.",
                )
          }
          checked={touchVoiceShortcut}
          onChange={onTouchVoiceShortcutChange}
        />
      )}
      {toolbarComponents && (
        <SettingsGroupBlock>
          <Checks
            legend={text("工具栏按钮", "Toolbar buttons")}
            description={text(
              "勾选要显示在键盘顶部工具栏的功能；未勾选的仍在「更多」里",
              "Choose which buttons appear on the toolbar. Other buttons stay under More.",
            )}
            items={touchToolbarOptions.map(([key, label, englishLabel]) => ({
              value: key,
              // 隐藏前缀保留辅助技术读出的「工具栏：…」名称。
              label: (
                <>
                  <span className="sr-only">{text("工具栏：", "Toolbar: ")}</span>
                  {text(label, englishLabel)}
                </>
              ),
              checked: toolbarValues[key],
            }))}
            onChange={(key, checked) => onToolbarChange({ ...toolbarValues, [key]: checked })}
          />
        </SettingsGroupBlock>
      )}
      {harmonyValues && (
        <>
          <SelectRow
            title={text("显示方式", "Visibility")}
            aria-label={text("工具栏显示方式", "Toolbar visibility")}
            value={harmonyValues.hidden ? "hidden" : "typing"}
            onChange={(event) =>
              onHarmonyToolbarChange?.({
                ...harmonyValues,
                hidden: event.target.value === "hidden",
              })
            }
          >
            <option value="typing">{text("输入时显示", "Show while typing")}</option>
            <option value="hidden">{text("隐藏", "Hidden")}</option>
          </SelectRow>
          {harmonyToolbarOptions.map(([key, label, englishLabel]) => (
            <SwitchRow
              key={key}
              title={text(label, englishLabel)}
              aria-label={text(`工具栏：${label}`, `Toolbar: ${englishLabel}`)}
              checked={harmonyValues[key]}
              disabled={harmonyValues.hidden}
              onChange={(checked) => onHarmonyToolbarChange?.({ ...harmonyValues, [key]: checked })}
            />
          ))}
          {harmonyRowHidden && (
            <SettingsGroupNote inline>
              {harmonyValues.hidden
                ? text(
                    "工具栏已隐藏：键盘变矮，打字时照常显示候选栏。",
                    "The hidden toolbar makes the keyboard shorter. Candidates still appear while typing.",
                  )
                : text(
                    "没有打开的工具，工具栏不显示：键盘变矮，打字时照常显示候选栏。",
                    "With no tools enabled, the toolbar is hidden and the keyboard is shorter. Candidates still appear while typing.",
                  )}
            </SettingsGroupNote>
          )}
        </>
      )}
    </GroupList>
  );
}
