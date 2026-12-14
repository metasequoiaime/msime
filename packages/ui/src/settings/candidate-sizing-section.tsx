import { useSettingsText } from "./settings-language";
import {
  candidateFontSize,
  candidateFontSizes,
  candidatePreeditFontSize,
} from "../candidate/candidate-font-size";
import { SelectRow } from "./select-row";
import { SliderRow } from "./slider-row";
import type { CandidateSizingPreferences as CandidateSizingValues } from "../candidate/candidate-preferences";

export interface CandidateSizingPreferences extends CandidateSizingValues {}

export interface CandidateSizingSectionProps {
  preferences: CandidateSizingPreferences;
  showFontControls: boolean;
  showPreeditFont: boolean;
  showTranslationFont?: boolean;
  onChange: (patch: Partial<CandidateSizingPreferences>) => void;
}

/** 设置宿主共用的候选字号控件：「候选窗口」页主流程里的「字号」一行和「更多选项」里的「预编辑字号」，标题不再写出界面名称，因为页面已经点明。 */
export function CandidateSizingSection({
  preferences,
  showFontControls,
  showPreeditFont,
  showTranslationFont = false,
  onChange,
}: CandidateSizingSectionProps) {
  const text = useSettingsText();
  return (
    <>
      {showFontControls && (
        <SelectRow
          title={text("字号", "Font size")}
          value={candidateFontSize(preferences.candidate_font_size)}
          onChange={(event) => onChange({ candidate_font_size: Number(event.target.value) })}
        >
          {candidateFontSizes.map((size) => (
            <option key={size} value={size}>
              {size}
            </option>
          ))}
        </SelectRow>
      )}
      {showPreeditFont && (
        <SelectRow
          title={text("预编辑字号", "Composition preview font size")}
          value={candidatePreeditFontSize(preferences.candidate_preedit_font_size)}
          onChange={(event) =>
            onChange({ candidate_preedit_font_size: Number(event.target.value) })
          }
        >
          {candidateFontSizes.map((size) => (
            <option key={size} value={size}>
              {size}
            </option>
          ))}
        </SelectRow>
      )}
      {showTranslationFont && (
        <SelectRow
          title={text("译文字号", "Translation font size")}
          value={preferences.candidate_translation_font_size ?? ""}
          onChange={(event) =>
            onChange({
              candidate_translation_font_size:
                event.target.value === "" ? null : Number(event.target.value),
            })
          }
        >
          <option value="">{text("默认（12 点）", "Default (12 pt)")}</option>
          {candidateFontSizes.map((size) => (
            <option key={size} value={size}>
              {size}
            </option>
          ))}
        </SelectRow>
      )}
    </>
  );
}

/** HarmonyOS 手机候选字号滑块提供的范围，即设计稿的 14–24 px；存储的偏好可以是 12 到 32 之间的任意字号。 */
export const candidateFontSizeSlider = { min: 14, max: 24, step: 1 } as const;

export interface CandidateFontSizeSliderRowProps {
  preferences: Pick<CandidateSizingPreferences, "candidate_font_size">;
  onChange: (patch: Pick<CandidateSizingPreferences, "candidate_font_size">) => void;
}

/** 「候选字号」滑块，HarmonyOS 手机「候选栏」页「候选栏」组的一行。超出滑块范围的存储字号显示在最近的一端，只有用户拖动滑块后才写回，所以打开页面不会改写偏好。 */
export function CandidateFontSizeSliderRow({
  preferences,
  onChange,
}: CandidateFontSizeSliderRowProps) {
  const text = useSettingsText();
  const size = Math.min(
    Math.max(candidateFontSize(preferences.candidate_font_size), candidateFontSizeSlider.min),
    candidateFontSizeSlider.max,
  );
  return (
    <SliderRow
      title={text("候选字号", "Candidate font size")}
      {...candidateFontSizeSlider}
      value={size}
      valueText={`${size}px`}
      displayValue={`${size}px`}
      onChange={(candidate_font_size) => onChange({ candidate_font_size })}
    />
  );
}
