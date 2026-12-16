import type { ReactNode } from "react";
import { GroupList } from "../core/platform-controls";
import { SettingsGroupNote } from "./settings-group-note";
import { SummaryRow } from "./summary-row";
import type { PluginPackage } from "./plugin-types";
import { useSettingsText } from "./settings-language";

export interface PluginInfoGroupProps {
  pack: PluginPackage;
  kindLabel: string;
  children?: ReactNode;
}

/** Metadata shared by installed packs and script plugins; kind-specific rows go before the description. */
export function PluginInfoGroup({ pack, kindLabel, children }: PluginInfoGroupProps) {
  const text = useSettingsText();
  return (
    <GroupList title={text("信息", "Information")}>
      <SummaryRow title={text("类型", "Type")} breakAnywhere>
        {kindLabel}
      </SummaryRow>
      <SummaryRow title={text("版本", "Version")} breakAnywhere>
        {pack.version}
      </SummaryRow>
      {pack.author && (
        <SummaryRow title={text("作者", "Author")} breakAnywhere>
          {pack.author}
        </SummaryRow>
      )}
      <SummaryRow title={text("许可证", "License")} breakAnywhere>
        {pack.license}
      </SummaryRow>
      {children}
      {pack.description && <SettingsGroupNote inline>{pack.description}</SettingsGroupNote>}
    </GroupList>
  );
}
