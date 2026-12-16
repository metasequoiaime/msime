import type { Dispatch, SetStateAction } from "react";
import type { Preferences } from "../core/preferences-model";
import { useSettingsText, type SettingsText } from "./settings-language";

export interface TouchKeyboardSettingsResetConfirmOptions {
  title: string;
  message: string;
  confirmLabel: string;
  cancelLabel?: string;
}

export interface UseTouchKeyboardSettingsResetOptions {
  draft: Preferences | undefined;
  setDraft: Dispatch<SetStateAction<Preferences | undefined>>;
  setError: (error: string) => void;
  setNotice: (notice: string) => void;
  confirm: (options: TouchKeyboardSettingsResetConfirmOptions) => Promise<boolean>;
}

/** 「恢复默认」说明和确认框里列出的几项：只列这一页实际给出的控件，例如 macOS 没有键盘高度，桌面宿主没有工具栏按钮，不在文案里提它们。 */
export function touchKeyboardResetSubjects(
  {
    height,
    spacing,
    voiceShortcut,
    toolbar,
  }: {
    height: boolean;
    spacing: boolean;
    voiceShortcut: boolean;
    toolbar: boolean;
  },
  text: SettingsText = (chinese) => chinese,
) {
  const subjects = [
    height && text("高度", "height"),
    spacing && text("间距", "spacing"),
    voiceShortcut && text("顶部语音入口", "the voice shortcut"),
    toolbar && text("工具栏按钮", "toolbar buttons"),
  ].filter((subject): subject is string => Boolean(subject));
  if (subjects.length < 2) return subjects[0] ?? text("屏幕键盘设置", "keyboard settings");
  return text(
    `${subjects.slice(0, -1).join("、")}和${subjects[subjects.length - 1]}`,
    new Intl.ListFormat("en").format(subjects),
  );
}

/** Resets optional touch-keyboard overrides by removing them from the draft. */
export function useTouchKeyboardSettingsReset({
  draft,
  setDraft,
  setError,
  setNotice,
  confirm,
}: UseTouchKeyboardSettingsResetOptions) {
  const text = useSettingsText();
  /** `subjects` 是页面上「恢复默认」说明里列出的几项（见 `touchKeyboardResetSubjects`），确认框用同一句话。 */
  async function resetTouchKeyboardSettings(subjects: string) {
    if (!draft) return;
    const confirmed = await confirm({
      title: text("恢复屏幕键盘默认值", "Restore keyboard defaults"),
      message: text(`${subjects}都会回到默认。`, `Restore default values for ${subjects}.`),
      confirmLabel: text("恢复", "Restore"),
      cancelLabel: text("取消", "Cancel"),
    });
    if (!confirmed || !draft) return;
    const next = { ...draft };
    // Delete optional fields instead of storing current defaults. This keeps reset forward-compatible
    // when a host changes its fallback values.
    delete next.touch_key_spacing_tenths;
    delete next.touch_row_spacing_tenths;
    delete next.touch_keyboard_height_adjustment;
    delete next.touch_voice_shortcut;
    delete next.touch_toolbar;
    delete next.harmony_toolbar;
    setDraft(next);
    setError("");
    setNotice(text("屏幕键盘设置已恢复默认。", "Keyboard defaults restored."));
  }

  return resetTouchKeyboardSettings;
}
