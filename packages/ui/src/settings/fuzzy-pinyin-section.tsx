import type { ConfirmRequest } from "../core/confirm";
import { SwitchRow } from "./switch-row";
import { SettingCheck } from "./setting-check";
import { SettingSectionTitle } from "./setting-section-title";
import { ActionButton } from "../core/action-button";
import { SettingsGroupBlock } from "./settings-group-block";
import { SettingsRowStack } from "./settings-row-stack";
import { Checks, MoreOptions, Row } from "../core/platform-controls";
import { useSettingsText } from "./settings-language";
import {
  fuzzyPinyinGroups,
  fuzzyPinyinEnabledChange,
  fuzzyPinyinRuleChange,
  resetFuzzyPinyin,
  type FuzzyPinyinPreferences,
} from "./fuzzy-pinyin-preferences";
export { defaultFuzzyPinyin, type FuzzyPinyinPreferences } from "./fuzzy-pinyin-preferences";

export interface FuzzyPinyinSectionProps {
  preferences: FuzzyPinyinPreferences;
  onChange: (preferences: FuzzyPinyinPreferences) => void;
  confirm: (request: ConfirmRequest) => Promise<boolean>;
  /** `row` 是鸿蒙手机的形态：在所在分组（中文）的行里放一个「模糊音」开关，规则对收在它下面的「更多选项」折叠里。 */
  layout?: "section" | "row";
}

/** 有模糊音能力的宿主共用的模糊音设置：输入页「模糊音」组的内容。总开关关闭时收起规则列表和重置按钮，只留总开关；关闭总开关仍保留已选规则，重新打开后原样展开。 */
export function FuzzyPinyinSection({
  preferences,
  onChange,
  confirm,
  layout = "section",
}: FuzzyPinyinSectionProps) {
  const text = useSettingsText();
  const title = text("模糊音", "Fuzzy Pinyin");
  const enableLabel = text("启用模糊音", "Enable fuzzy Pinyin");
  const resetLabel = text("重置模糊音配置", "Reset fuzzy Pinyin");
  const setEnabled = (enabled: boolean) => onChange(fuzzyPinyinEnabledChange(preferences, enabled));
  const setRule = (id: string, checked: boolean) =>
    onChange(fuzzyPinyinRuleChange(preferences, id, checked));
  const reset = () => {
    void confirm({
      title: text("关闭模糊音", "Disable fuzzy Pinyin"),
      message: text("所有模糊音规则会被清空。", "This clears all selected fuzzy Pinyin rules."),
      confirmLabel: text("关闭并清空", "Disable and clear rules"),
      cancelLabel: text("取消", "Cancel"),
      danger: true,
    }).then((confirmed) => {
      if (!confirmed) return;
      onChange(resetFuzzyPinyin(preferences));
    });
  };
  if (layout === "row")
    return (
      <>
        <SwitchRow
          title={title}
          aria-label={enableLabel}
          checked={preferences.enabled}
          onChange={setEnabled}
        />
        {/* 折叠区是分组里的一行，所以开关关闭时由一个隐藏的包裹元素把它连同细线一起拿掉。 */}
        <div className="min-w-0" hidden={!preferences.enabled}>
          <MoreOptions>
            {fuzzyPinyinGroups.map(([group, rules, englishGroup]) => (
              // 说明文字落在行首内边距上，读起来是下方两列规则对列表的标题。
              <div
                key={group}
                className="pt-2.5 [&>fieldset>legend]:px-4 [&>fieldset>legend]:[font-size:var(--p-sub-fs)] [&>fieldset>legend]:[color:var(--p-sub)]"
              >
                <Checks
                  legend={text(group, englishGroup)}
                  layout="grid"
                  items={rules.map(([id, label]) => ({
                    value: id,
                    label,
                    checked: preferences.rules.includes(id),
                  }))}
                  onChange={setRule}
                />
              </div>
            ))}
            <Row
              title={resetLabel}
              description={text(
                "关闭模糊音并清空所有规则",
                "Disable fuzzy Pinyin and clear all selected rules.",
              )}
            >
              <ActionButton
                className="secondary"
                action={reset}
                ariaLabel={resetLabel}
                label={text("重置", "Reset")}
              />
            </Row>
          </MoreOptions>
        </div>
      </>
    );
  return (
    <SettingsRowStack role="group" aria-label={title}>
      <SwitchRow
        title={enableLabel}
        description={text(
          "全拼、九键与双拼均支持；更改会在当前输入结束后生效。勾选容易混淆的读音后，会补充对应候选。关闭总开关会保留已选规则。",
          "Add candidates for similar sounds in Full Pinyin, 9-key Pinyin, and Double Pinyin. Changes apply after the current composition ends. Turning fuzzy Pinyin off keeps your selected rules.",
        )}
        aria-label={enableLabel}
        checked={preferences.enabled}
        onChange={setEnabled}
      />
      <SettingsGroupBlock hidden={!preferences.enabled}>
        {fuzzyPinyinGroups.map(([group, rules, englishGroup]) => (
          <div key={group} className="fuzzy-pinyin-group">
            <SettingSectionTitle as="div" title={text(group, englishGroup)} />
            <div className="input-option-content">
              {rules.map(([id, label], index) => (
                <div className="input-option-item" key={id}>
                  {index > 0 && <div className="input-option-divider" />}
                  <SettingCheck
                    label={label}
                    ariaLabel={text(`模糊音规则 ${id}`, `Fuzzy Pinyin rule ${label}`)}
                    disabled={!preferences.enabled}
                    checked={preferences.rules.includes(id)}
                    onChange={(checked) => setRule(id, checked)}
                  />
                </div>
              ))}
            </div>
          </div>
        ))}
        <ActionButton className="secondary fuzzy-pinyin-reset" action={reset} label={resetLabel} />
      </SettingsGroupBlock>
    </SettingsRowStack>
  );
}
