import { Row } from "../core/platform-controls";
import { ControlledInput } from "../core/controlled-input";
import { ActionButton } from "./action-button";
import { useSettingsText } from "./settings-language";

export interface VoiceModelPathSectionProps {
  path: string;
  pickPath?: () => Promise<string | null>;
  onChange: (path: string) => void;
}

/** Manual model directory input shared by voice hosts with and without a model store. */
export function VoiceModelPathSection({ path, pickPath, onChange }: VoiceModelPathSectionProps) {
  const text = useSettingsText();
  const title = text("本地模型目录", "On-device model directory");
  const description = text(
    "已安装模型所在文件夹的绝对路径（包含 msime-model.json）",
    "Absolute path to the installed model folder containing msime-model.json.",
  );
  const editor = (
    <span className="flex items-center gap-2 [&>input]:min-w-0 [&>input]:flex-1">
      <ControlledInput
        aria-label={title}
        value={path}
        placeholder="/path/to/voice-models/<model>"
        onChange={onChange}
      />
      {pickPath && (
        <ActionButton
          action={async () => {
            // Cancelling resolves to null and must leave the field as it was, rather than
            // clearing a path that already worked.
            const chosen = await pickPath();
            if (chosen) onChange(chosen);
          }}
          label={text("选择…", "Choose…")}
        />
      )}
    </span>
  );
  return (
    <Row title={title} description={description}>
      {editor}
    </Row>
  );
}
