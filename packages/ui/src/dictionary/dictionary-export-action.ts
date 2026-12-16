import { downloadBlob } from "../core/download-blob";
import { formatZhNumber } from "../core/format-number";
import type { SettingsText } from "../settings/settings-language";
import type { DictionaryClient } from "./dictionary-contracts";
import {
  dictionaryExportName,
  dictionaryExportPayload,
  loadDictionaryExportText,
} from "./dictionary-export";

/** 「导出词库」：分页读出自己加过的拼音词条（`kind` 为 `cantonese` 时是粤语词条），交给宿主的保存对话框；返回要提示的话，用户取消时返回空串。 */
export async function exportPersonalPinyinDictionary(
  dictionary: Pick<DictionaryClient, "export">,
  saveExport?: (name: string, contents: string) => Promise<string | null>,
  kind: "pinyin" | "cantonese" = "pinyin",
  text: SettingsText = (chinese) => chinese,
): Promise<string> {
  if (!dictionary.export) return "";
  try {
    const entries = await loadDictionaryExportText(dictionary, kind, "standard");
    const payload = dictionaryExportPayload(kind, "standard", entries);
    const cantonese = kind === "cantonese";
    if (!payload.rows) {
      return cantonese
        ? text("还没有自己加过的粤语词条。", "No personal Cantonese entries to export.")
        : text("还没有自己加过的拼音词条。", "No personal Pinyin entries to export.");
    }
    const name = text(
      dictionaryExportName(kind),
      cantonese
        ? "Metasequoia IME - Personal Cantonese dictionary.txt"
        : "Metasequoia IME - Personal Pinyin dictionary.txt",
    );
    if (saveExport) {
      const path = await saveExport(name, payload.body);
      if (path === null) return "";
    } else {
      downloadBlob(new Blob([payload.body], { type: "text/plain;charset=utf-8" }), name);
    }
    const count = formatZhNumber(payload.rows);
    return text(
      `已导出 ${count} 条`,
      payload.rows === 1 ? "Exported 1 entry." : `Exported ${count} entries.`,
    );
  } catch (error) {
    const message =
      error instanceof Error && error.message && !error.message.startsWith("dictionary_")
        ? error.message
        : "词库导出失败，请稍后重试。";
    return text(message, "Could not export the dictionary. Try again.");
  }
}
