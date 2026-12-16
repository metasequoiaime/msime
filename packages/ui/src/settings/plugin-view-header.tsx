import { SettingsSubViewHeader } from "./settings-subview-header";
import { useSettingsText } from "./settings-language";

/** 从「我的插件」打开的子页标题栏；`data-plugin-back` 是重新进入时的焦点位置。 */
export function PluginViewHeader({ title, onBack }: { title: string; onBack: () => void }) {
  const text = useSettingsText();
  return (
    <SettingsSubViewHeader
      title={title}
      back={{
        label: text("我的插件", "My plugins"),
        ariaLabel: text("返回我的插件", "Back to my plugins"),
        onClick: onBack,
        marker: "data-plugin-back",
      }}
    />
  );
}
