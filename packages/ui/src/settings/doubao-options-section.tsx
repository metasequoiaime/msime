import { useSettingsText } from "./settings-language";
import { SettingsGroupNote } from "./settings-group-note";
import { TextInputRow } from "./text-input-row";
import { SwitchRow } from "./switch-row";

export interface DoubaoOptionsSectionProps {
  linux: boolean;
  enableItn: boolean;
  enablePunc: boolean;
  enableDdc: boolean;
  boostingTableId: string;
  onEnableItnChange: (enabled: boolean) => void;
  onEnablePuncChange: (enabled: boolean) => void;
  onEnableDdcChange: (enabled: boolean) => void;
  onBoostingTableIdChange: (value: string) => void;
  /** 是否绘制「标点预测」。HarmonyOS 手机在它的「识别」组里以「自动添加标点」显示同一个开关，所以这里不再重复。 */
  punctuation?: boolean;
}

/** 豆包识别的几个开关和热词表，不带组；语音页把它们接在「识别服务配置」组里豆包的设置后面。 */
export function DoubaoOptionsRows({
  linux,
  enableItn,
  enablePunc,
  enableDdc,
  boostingTableId,
  onEnableItnChange,
  onEnablePuncChange,
  onEnableDdcChange,
  onBoostingTableIdChange,
  punctuation = true,
}: DoubaoOptionsSectionProps) {
  const text = useSettingsText();
  const numberFormatting = text("数字格式化", "Format numbers");
  const punctuationPrediction = text("标点预测", "Predict punctuation");
  const semanticSmoothing = text("语义顺滑", "Improve fluency");
  const hotwordTable = text("热词表 ID", "Hotword table ID");
  return (
    <>
      <SettingsGroupNote>
        {linux
          ? text(
              "以下豆包识别选项由语音服务应用",
              "The voice service applies these Doubao options.",
            )
          : text(
              "以下豆包识别选项随识别请求发送给豆包",
              "These options are sent to Doubao with each recognition request.",
            )}
      </SettingsGroupNote>
      <SwitchRow
        title={numberFormatting}
        aria-label={numberFormatting}
        checked={enableItn}
        onChange={onEnableItnChange}
      />
      {punctuation && (
        <SwitchRow
          title={punctuationPrediction}
          aria-label={punctuationPrediction}
          checked={enablePunc}
          onChange={onEnablePuncChange}
        />
      )}
      <SwitchRow
        title={semanticSmoothing}
        aria-label={semanticSmoothing}
        checked={enableDdc}
        onChange={onEnableDdcChange}
      />
      <TextInputRow
        title={hotwordTable}
        label={hotwordTable}
        value={boostingTableId}
        onChange={onBoostingTableIdChange}
      />
    </>
  );
}
