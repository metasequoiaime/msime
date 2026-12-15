import { validModelMirror } from "../voice/local-models";
import { useSettingsText } from "./settings-language";
import { TextInputRow } from "./text-input-row";

export interface VoiceModelMirrorSectionProps {
  value: string;
  onChange: (value: string) => void;
}

/** 本地模型下载镜像这一行；语音页把它放进「识别服务配置」组的「更多选项」。 */
export function VoiceModelMirrorRow({ value, onChange }: VoiceModelMirrorSectionProps) {
  const text = useSettingsText();
  const title = text("模型下载镜像", "Model download mirror");
  return (
    <TextInputRow
      title={title}
      description={text(
        "可选。以 https:// 开头的加速前缀，下载地址为“镜像/原始地址”；留空时先走本项目镜像 dl.msime.app，再直连 GitHub",
        "Optional HTTPS prefix prepended to the original download URL. When blank, the app tries dl.msime.app, then GitHub.",
      )}
      label={title}
      maxLength={2048}
      value={value}
      placeholder="https://mirror.example.com"
      aria-invalid={!validModelMirror(value.trim())}
      onChange={onChange}
    />
  );
}
