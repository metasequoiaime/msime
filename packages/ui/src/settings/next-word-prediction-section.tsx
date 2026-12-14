import { useSettingsText } from "./settings-language";
import type { NextWordPredictionButtons } from "../core/preferences-model";
import { SelectRow } from "./select-row";
import { SwitchRow } from "./switch-row";

export interface NextWordPredictionSectionProps {
  value?: boolean;
  buttons?: NextWordPredictionButtons;
  /** 触屏宿主的候选栏右端有展开、关闭键可放，给出「联想栏按键」一行；桌面候选窗没有这两个键，不列出。 */
  showButtons: boolean;
  onChange: (change: {
    next_word_prediction?: boolean;
    next_word_prediction_buttons?: NextWordPredictionButtons;
  }) => void;
}

const BUTTONS_DESCRIPTION =
  "联想出现时候选栏右端的按键：× 关闭联想，不输入任何字符；∨ 展开更多联想。只有关闭时左右滑动候选栏选词";

/** 「上屏后联想」开关与联想栏按键样式，文字与 Android 原生的「表达 → 智能」一致。缺省为关；只在声明 `HostCapabilities.next_word_prediction` 的宿主上列出。按键样式只在开关打开时可选。 */
export function NextWordPredictionSection({
  value,
  buttons,
  showButtons,
  onChange,
}: NextWordPredictionSectionProps) {
  const text = useSettingsText();
  const enabled = value ?? false;
  return (
    <>
      <SwitchRow
        title={text("上屏后联想", "Next-word suggestions")}
        description={text(
          "选词上屏后推荐后续文字，点选、按数字键或空格上屏，继续输入其他内容时消失；使用现有词库，开启学习时也参考个人词序，隐私输入不显示",
          "Suggest what to type next after you choose a candidate. Tap a suggestion or press a number key or Space to insert it. Suggestions use your dictionaries and learned word order when learning is on. They are hidden during private input.",
        )}
        checked={enabled}
        onChange={(next_word_prediction) => onChange({ next_word_prediction })}
      />
      {showButtons && (
        <SelectRow
          title={text("联想栏按键", "Suggestion bar buttons")}
          description={text(
            BUTTONS_DESCRIPTION,
            "The × button dismisses suggestions without inserting text. The ∨ button expands the list. With Dismiss only selected, swipe across the bar to browse suggestions.",
          )}
          value={buttons ?? "expand_only"}
          disabled={!enabled}
          onChange={(event) =>
            onChange({
              next_word_prediction_buttons: event.target.value as NextWordPredictionButtons,
            })
          }
        >
          <option value="expand_only">{text("只有展开 ∨", "Expand only ∨")}</option>
          <option value="close_and_expand">
            {text("关闭 × 和展开 ∨", "Dismiss × and expand ∨")}
          </option>
          <option value="close_only">{text("只有关闭 ×", "Dismiss only ×")}</option>
        </SelectRow>
      )}
    </>
  );
}
