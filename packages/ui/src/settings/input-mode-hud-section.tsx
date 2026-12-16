import { SwitchRow } from "./switch-row";
import { useSettingsText } from "./settings-language";

export interface InputModeHudSectionProps {
  value?: boolean;
  onChange: (value: boolean) => void;
  /** 只有 Linux 提供聚焦提示；与切换提示各自保存，不互相禁用。 */
  focus?: { value?: boolean; onChange: (value: boolean) => void };
  /** Linux 的角落附加提示开关，不影响光标旁提示。 */
  corner?: { value?: boolean; onChange: (value: boolean) => void };
  /** Use the wording of the shortcut group, where macOS keeps this switch with the chords that trigger it. */
  shortcut?: boolean;
}

/** 中英文切换提示开关：设置窗口里是输入页「中英文」组的一行；`shortcut` 措辞留给把它放进快捷键组的宿主。 */
export function InputModeHudSection({
  value,
  onChange,
  focus,
  corner,
  shortcut = false,
}: InputModeHudSectionProps) {
  const text = useSettingsText();
  const switchRow = shortcut ? (
    <SwitchRow
      title={text("切换中英文时显示提示", "Show input mode when switching")}
      description={text(
        "切换后在光标下方短暂显示「中」或「英」。",
        "Briefly show the Chinese or English mode below the cursor after switching.",
      )}
      checked={value ?? true}
      onChange={onChange}
    />
  ) : (
    <SwitchRow
      title={text("中英文切换提示", "Show input mode when switching")}
      description={text(
        "切换输入模式后，在光标附近短暂显示“中”或“英”，不会抢占焦点。",
        "Briefly show the Chinese or English mode near the cursor after switching, without taking focus.",
      )}
      checked={value ?? true}
      onChange={onChange}
    />
  );
  return (
    <>
      {switchRow}
      {corner && (
        <SwitchRow
          title={text("屏幕角落模式提示", "Show input mode in a screen corner")}
          description={text(
            "开启“显示水杉图标”且徽章无法跟随光标时，在屏幕角落追加提示。关闭后仍保留光标旁提示。",
            "With the Metasequoia icon enabled, show an extra badge in a screen corner when it cannot follow the cursor. Turning this off keeps the cursor badge.",
          )}
          checked={corner.value ?? true}
          onChange={corner.onChange}
        />
      )}
      {focus && (
        <SwitchRow
          title={text("聚焦输入框时提示", "Show input mode on focus")}
          description={text(
            "进入输入框时，短暂显示当前的中英文状态。",
            "Briefly show the current input mode when a text field gains focus.",
          )}
          checked={focus.value ?? false}
          onChange={focus.onChange}
        />
      )}
    </>
  );
}
