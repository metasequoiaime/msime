import { useSettingsText, type SettingsText } from "./settings-language";

/** 反馈页共用的反馈类别。写成返回 Fragment 的普通函数，鸿蒙手机的 `SelectRow` 才能从中读出面板选项。 */
export function feedbackKindOptions(text: SettingsText = (chinese) => chinese) {
  return (
    <>
      <option value="功能异常">{text("功能异常", "Something is broken")}</option>
      <option value="候选词不对">{text("候选词不对", "Incorrect suggestions")}</option>
      <option value="功能建议">{text("功能建议", "Feature suggestion")}</option>
      <option value="其他">{text("其他", "Other")}</option>
    </>
  );
}

/** 以组件形式提供同一组反馈类别，供原生 select 使用。 */
export function FeedbackKindOptions() {
  return feedbackKindOptions(useSettingsText());
}
