import { useEffect, useRef, useState, type Dispatch, type SetStateAction } from "react";
import type { Preferences } from "../core/preferences-model";
import type { HelpcodeKey } from "./helpcode-preferences";
import type { PluginClient } from "./plugin-types";
import { pluginPreferences } from "./plugin-preferences";
import { pluginErrorCode, pluginErrorMessage } from "./plugin-catalog-helpers";
import { useSettingsText } from "./settings-language";
import { useAsyncGeneration } from "./use-async-generation";

function englishImportError(error: unknown): string {
  switch (pluginErrorCode(error)) {
    case "plugin_invalid":
      return "Choose a UTF-8 text file up to 1 MiB, with one character=code entry per line.";
    case "plugin_exists":
      return "A plugin with the same ID is already installed.";
    case "plugin_reserved":
      return "This ID belongs to a built-in plugin.";
    case "plugin_storage":
    case "storage":
      return "Could not read or save the auxiliary code table. Check the file and folder permissions.";
    default:
      return "Could not import the auxiliary code table. Try again.";
  }
}

/** 导入绑定发起时的方案族；等待系统选择器期间只在最新草稿上修改该族的包选择。 */
export function useHelpcodeImport(
  plugins: PluginClient | undefined,
  setDraft: Dispatch<SetStateAction<Preferences | undefined>>,
  refresh: () => void,
) {
  const text = useSettingsText();
  const generation = useAsyncGeneration(plugins);
  const pending = useRef<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState<{ chinese: string; english: string } | null>(null);
  useEffect(() => {
    pending.current = null;
    setBusy(false);
    setStatus(null);
  }, [plugins]);

  const importTable = plugins?.importHelpcodeTable
    ? async (family: HelpcodeKey) => {
        const current = generation.current;
        if (pending.current === current) return;
        pending.current = current;
        setBusy(true);
        setStatus(null);
        try {
          const pack = await plugins.importHelpcodeTable!();
          if (generation.current !== current || !pack) return;
          if (pack.kind !== "helpcode") throw { code: "plugin_invalid" };
          const shuangpin = family === "shuangpin_helpcode";
          const key = shuangpin ? "helpcode_pack_shuangpin" : "helpcode_pack_quanpin";
          setDraft((previous) =>
            previous
              ? { ...previous, plugins: { ...pluginPreferences(previous), [key]: pack.id } }
              : previous,
          );
          refresh();
          setStatus({
            chinese: `已导入「${pack.name}」，已选为${shuangpin ? "双拼" : "全拼"}辅助码。`,
            english: `Imported “${pack.name}” and selected it for ${shuangpin ? "Double Pinyin" : "Full Pinyin"}.`,
          });
        } catch (error) {
          if (generation.current === current) {
            setStatus({
              chinese: pluginErrorMessage(error, "辅助码表导入失败，请重试。"),
              english: englishImportError(error),
            });
          }
        } finally {
          if (generation.current === current) {
            pending.current = null;
            setBusy(false);
          }
        }
      }
    : undefined;
  return { importTable, busy, status: status ? text(status.chinese, status.english) : "" };
}
