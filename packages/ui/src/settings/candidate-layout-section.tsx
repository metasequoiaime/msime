import { useSettingsText } from "./settings-language";
import { SegmentedRow } from "./segmented-row";
import { candidateLayoutOptions, type CandidateLayout } from "./candidate-layout-options";

export type { CandidateLayout } from "./candidate-layout-options";

export interface CandidateLayoutSectionProps {
  value?: CandidateLayout;
  fixed: boolean;
  onChange: (value: CandidateLayout) => void;
}

/** Candidate orientation selector for hosts whose candidate panel exposes a choice: one row of the 候选窗口 page's layout group. */
export function CandidateLayoutSection({ value, fixed, onChange }: CandidateLayoutSectionProps) {
  const text = useSettingsText();
  if (fixed) return null;
  return (
    <SegmentedRow
      title={text("候选项排列方式", "Candidate layout")}
      options={candidateLayoutOptions.map((option) => ({
        ...option,
        label: text(option.label, option.value === "horizontal" ? "Horizontal" : "Vertical"),
      }))}
      value={value ?? "vertical"}
      onChange={onChange}
    />
  );
}
