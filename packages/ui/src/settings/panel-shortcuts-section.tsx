import { SettingsGroupNote } from "./settings-group-note";
import { SettingsRowStack } from "./settings-row-stack";
import { GroupList } from "../core/platform-controls";
import { ShortcutRow } from "./shortcut-row";
import { useSettingsText, type SettingsText } from "./settings-language";

export interface PanelShortcutsSectionProps {
  visible: boolean;
  macos: boolean;
  harmony: boolean;
}

/** 「打开屏幕键盘」一行，说明这个组合键在哪些情况下可用。桌面快捷键页把它放进「按键速查」，不再单占一组。 */
export function PanelShortcutRow({ macos, harmony }: Omit<PanelShortcutsSectionProps, "visible">) {
  const text = useSettingsText();
  return (
    <ShortcutRow
      title={text("打开屏幕键盘", "Open the on-screen keyboard")}
      description={panelShortcutNote(macos, harmony, text)}
      chord={`Ctrl+Shift+${macos ? "Command" : "Super"}+K`}
    />
  );
}

function panelShortcutNote(macos: boolean, harmony: boolean, text: SettingsText) {
  return macos
    ? text(
        "可从当前输入上下文使用 Command 组合键打开面板。",
        "Use this Command shortcut to open the keyboard while typing.",
      )
    : harmony
      ? text(
          "连接实体键盘后，在输入状态下可用 Super 组合键打开面板。",
          "Use this Super shortcut while typing on a connected physical keyboard.",
        )
      : text(
          "桌面环境转发 Super 组合键时可从当前输入上下文打开面板。",
          "Use this shortcut while typing if the desktop environment forwards Super key combinations.",
        );
}

/** Static panel shortcut guidance shared by desktop-capable hosts. */
export function PanelShortcutsSection({ visible, macos, harmony }: PanelShortcutsSectionProps) {
  const text = useSettingsText();
  if (!visible) return null;

  const title = text("面板快捷键", "Panel shortcuts");
  return (
    <GroupList title={title}>
      <SettingsRowStack role="group" aria-label={title}>
        <SettingsGroupNote>{panelShortcutNote(macos, harmony, text)}</SettingsGroupNote>
        <ShortcutRow
          title={text("打开屏幕键盘", "Open the on-screen keyboard")}
          chord={`Ctrl+Shift+${macos ? "Command" : "Super"}+K`}
        />
      </SettingsRowStack>
    </GroupList>
  );
}
