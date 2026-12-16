import * as skin from "../keyboard/touch-skin-style";
import { SettingsRowStack } from "./settings-row-stack";
import { Row } from "../core/platform-controls";
import { ActionButton } from "../core/action-button";
import { SwitchRow } from "./switch-row";
import { useSettingsText } from "./settings-language";

export interface TouchKeyboardSchemesSectionProps {
  options: readonly (readonly [string, string])[];
  enabled: readonly string[];
  selected: string;
  onSelect: (scheme: string) => void;
  onToggle: (scheme: string, enabled: boolean) => void;
}

/** Touch keyboard scheme choices and visibility switches, as rows of the 输入 page's 方案 group. */
export function TouchKeyboardSchemesSection({
  options,
  enabled,
  selected,
  onSelect,
  onToggle,
}: TouchKeyboardSchemesSectionProps) {
  const text = useSettingsText();
  const title = text("输入方案", "Input schemes");
  return (
    <SettingsRowStack role="group" aria-label={title}>
      <Row
        title={title}
        description={text(
          "开启的方案会显示在键盘快捷切换中，至少保留一种。点击名称设为当前方案。",
          "Enabled schemes appear in the keyboard switcher. Keep at least one enabled. Tap a name to select that scheme.",
        )}
      />
      {options.map(([scheme, label]) => {
        const isEnabled = enabled.includes(scheme);
        const isSelected = selected === scheme;
        return (
          <SwitchRow
            key={scheme}
            title={
              <ActionButton
                action={() => onSelect(scheme)}
                ariaLabel={text(`设为当前输入方案 ${label}`, `Select ${label}`)}
                ariaPressed={isSelected}
                className={skin.schemeSelect(isSelected)}
                disabled={!isEnabled}
                label={
                  <>
                    <span>{label}</span>
                    {isSelected && <span aria-hidden="true">✓</span>}
                  </>
                }
              />
            }
            aria-label={text(`显示输入方案 ${label}`, `Show ${label} in the switcher`)}
            checked={isEnabled}
            disabled={isEnabled && enabled.length === 1}
            onChange={(checked) => onToggle(scheme, checked)}
          />
        );
      })}
    </SettingsRowStack>
  );
}
