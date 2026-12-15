import { useSettingsText } from "./settings-language";
import type { ReactNode } from "react";
import { SelectRow } from "./select-row";
import { TextInputRow } from "./text-input-row";
import { useModelPickerRows } from "./use-model-picker-rows";

/** 「自定义…」的选项值：已知模型里的空名字都滤掉了，所以空值不会和哪个模型撞上。 */
const CUSTOM = "";

export interface ModelPickerRowsProps {
  title: ReactNode;
  description?: ReactNode;
  /** 下拉框的无障碍名称；文本框用它加「（自定义）」。 */
  label: string;
  /** 已知的模型：服务商预置的，以及从服务获取的。重复的只列一次。 */
  models: readonly string[];
  model: string;
  onChange: (model: string) => void;
}

/**
 * 模型只用一个控件选：下拉里是已知的模型，末项「自定义…」；选了它，或者当前模型不在列表里，下面多一行文本框自己填写。没有已知模型时只有文本框。
 *
 * 以前预置模型、模型文本框、已获取模型各占一行，三处显示同一个值。在文本框里打字时即使打出列表里有的名字，文本框也不收起，免得打到一半控件消失；列表换了（换服务商、获取到新列表）才回到按当前模型判断。
 */
export function ModelPickerRows({
  title,
  description,
  label,
  models,
  model,
  onChange,
}: ModelPickerRowsProps) {
  const text = useSettingsText();
  const { known, custom, select, edit } = useModelPickerRows({ models, model, onChange });
  if (known.length === 0)
    return (
      <TextInputRow
        title={title}
        description={description}
        label={label}
        value={model}
        onChange={onChange}
      />
    );
  return (
    <>
      <SelectRow
        title={title}
        description={description}
        aria-label={label}
        value={custom ? CUSTOM : model}
        onChange={(event) => {
          select(event.target.value);
        }}
      >
        {known.map((entry) => (
          <option key={entry} value={entry}>
            {entry}
          </option>
        ))}
        <option value={CUSTOM}>{text("自定义…", "Custom…")}</option>
      </SelectRow>
      {custom && (
        <TextInputRow
          title={text("自定义模型", "Custom model")}
          label={text(`${label}（自定义）`, `${label} (custom)`)}
          value={model}
          onChange={(value) => {
            edit(value);
          }}
        />
      )}
    </>
  );
}
