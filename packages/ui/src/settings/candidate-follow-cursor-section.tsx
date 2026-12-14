import { useSettingsText } from "./settings-language";
import { SwitchRow } from "./switch-row";

export interface CandidateFollowCursorSectionProps {
  value?: boolean;
  onChange: (value: boolean) => void;
}

/** 候选窗口定位开关，供提供该设置的宿主使用：「候选窗口」页「更多选项」里的一行。 */
export function CandidateFollowCursorSection({
  value,
  onChange,
}: CandidateFollowCursorSectionProps) {
  const text = useSettingsText();
  return (
    <SwitchRow
      title={text("跟随光标", "Follow cursor")}
      description={text(
        "关闭后保持首次出现的位置，直到候选窗口消失。",
        "When off, the candidate window stays where it first opens until it closes.",
      )}
      checked={value ?? true}
      onChange={onChange}
    />
  );
}
