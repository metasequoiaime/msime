import type { ReactNode } from "react";
import { GroupList } from "../core/platform-controls";
import { SelectRow } from "./select-row";
import { useSettingsText } from "./settings-language";

export interface AiTranslationSettingsSectionProps {
  grouped?: boolean;
  /** 「当前服务商与模型」一行的展示值；未配置时为空。 */
  summary: string;
  /** AI 辅助的接口地址、Token、模型是否已可用；不可用时显示提示而不是静默不翻译。 */
  ready: boolean;
  credentialTest?: ReactNode;
}

/** 「翻译服务」选「AI 辅助」时的设置区块：复用「AI 与云联想」页的服务商、接口地址、Token 与模型（与 Windows 设置页同名区块一致）。 */
export function AiTranslationSettingsSection({
  grouped = false,
  summary,
  ready,
  credentialTest,
}: AiTranslationSettingsSectionProps) {
  const text = useSettingsText();
  const displayedSummary = summary || text("未配置", "Not configured");
  const content = (
    <>
      <SelectRow
        title={text("当前服务商与模型", "Current provider and model")}
        detail={
          ready
            ? undefined
            : text(
                "请先在「AI 与云联想」页面填写接口地址、Token 和模型",
                "Enter an endpoint, token, and model in AI settings first.",
              )
        }
        value={displayedSummary}
        disabled
      >
        <option value="">{displayedSummary}</option>
      </SelectRow>
      {credentialTest}
    </>
  );
  return grouped ? (
    <GroupList title={text("复用 AI 辅助配置", "Shared AI configuration")}>{content}</GroupList>
  ) : (
    content
  );
}
