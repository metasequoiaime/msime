import {
  DICTIONARY_PAGE_SIZE,
  type DictionaryEntry,
  type LocalDictionaryFormat,
  type LocalDictionaryKind,
} from "./dictionary-file";
import { utf8ByteLength } from "../core/text";
import type { DictionaryClient } from "./dictionary-contracts";
import type { SettingsText } from "../settings/settings-language";

const chineseText: SettingsText = (chinese) => chinese;

/** Keep the complete export within the size a settings bridge can hold at once. */
export const MAX_DICTIONARY_EXPORT_BYTES = 32 * 1024 * 1024;

/** 分页读取宿主导出文本；调用方按既有策略决定是否限制过滤前的累计字节。 */
export async function loadDictionaryExportText(
  dictionary: Pick<DictionaryClient, "export">,
  kind: LocalDictionaryKind,
  format: Exclude<LocalDictionaryFormat, "rime" | "hans">,
  maxBytes?: number,
): Promise<string> {
  if (!dictionary.export) return "";
  let text = "";
  let offset = 0;
  let hasMore = true;
  while (hasMore && offset <= 1_000_000) {
    const page = await dictionary.export(kind, format, offset, 1000);
    text += page.text;
    if (maxBytes !== undefined && utf8ByteLength(text) > maxBytes) {
      throw new Error("dictionary_export_limit");
    }
    const count = page.text ? page.text.trimEnd().split("\n").length : 0;
    offset += count;
    hasMore = page.has_more && count > 0;
  }
  return text;
}

/** 第四列（「导出全部」是第五列）的标记：这一行的词是转义过的。与 `client-services` 的 `dictionary::export` 同一种写法。 */
const ESCAPED = "escaped";

/** 「导出全部」的一行。快捷短语可以含换行和制表符，转义后仍是一条一行。 */
function personalExportRow(label: string, entry: DictionaryEntry): string {
  if (!/[\n\t]/.test(entry.value)) {
    return `${label}\t${entry.key}\t${entry.value}\t${entry.weight}`;
  }
  const value = entry.value
    .replaceAll("\\", "\\\\")
    .replaceAll("\n", "\\n")
    .replaceAll("\t", "\\t");
  return `${label}\t${entry.key}\t${value}\t${entry.weight}\t${ESCAPED}`;
}

/** 逐行导入时还原带标记的词；没有标记的行按原文读。 */
export function importedDictionaryValue(value: string, marker: string | undefined): string {
  if (marker?.trim() !== ESCAPED) return value;
  return value.replace(/\\([\s\S])/g, (_, character: string) =>
    character === "n" ? "\n" : character === "t" ? "\t" : character,
  );
}

const PERSONAL_EXPORT_HEADER = "# 类别\t编码\t词条\t权重\n";

const personalDictionaryExportKinds: readonly [LocalDictionaryKind, string][] = [
  ["pinyin", "拼音"],
  ["wubi", "86 五笔"],
  ["wubi98", "98 五笔"],
  ["wubixsj", "新世纪五笔"],
  ["quick_phrase", "快捷短语"],
  ["english", "英文"],
  ["cantonese", "粤语"],
];

export function personalDictionaryExportName(text: SettingsText = chineseText): string {
  return text("水杉用户词库.txt", "metasequoia-personal-dictionaries.txt");
}

export function personalDictionaryExportPayload(entries: DictionaryEntry[]): {
  body: string;
  rows: number;
} {
  const rows = personalDictionaryExportKinds.flatMap(([kind, label]) =>
    entries.filter((entry) => entry.kind === kind).map((entry) => personalExportRow(label, entry)),
  );
  const body = `${PERSONAL_EXPORT_HEADER}${rows.length ? `${rows.join("\n")}\n` : ""}`;
  if (utf8ByteLength(body) > MAX_DICTIONARY_EXPORT_BYTES) {
    throw new Error("dictionary_export_limit");
  }
  return {
    body,
    rows: rows.length,
  };
}

export async function loadAllPersonalDictionaryEntries(dictionary: {
  list: (
    offset: number,
    limit: number,
    kind?: LocalDictionaryKind,
    query?: string,
  ) => Promise<{ entries: DictionaryEntry[]; has_more: boolean }>;
}): Promise<DictionaryEntry[]> {
  const entries: DictionaryEntry[] = [];
  let bytes = utf8ByteLength(PERSONAL_EXPORT_HEADER);
  for (const [kind, label] of personalDictionaryExportKinds) {
    let offset = 0;
    let hasMore = true;
    while (hasMore && offset <= 1_000_000) {
      const page = await dictionary.list(offset, DICTIONARY_PAGE_SIZE, kind, "");
      for (const entry of page.entries) {
        if (entry.kind !== kind || entry.source === "bundled") continue;
        const row = personalExportRow(label, entry);
        bytes += utf8ByteLength(row) + 1;
        if (bytes > MAX_DICTIONARY_EXPORT_BYTES) {
          throw new Error("dictionary_export_limit");
        }
        entries.push(entry);
      }
      if (!page.entries.length) {
        hasMore = false;
        break;
      }
      offset += page.entries.length;
      hasMore = page.has_more;
    }
    if (hasMore) throw new Error("dictionary_export_limit");
  }
  return entries;
}

export function dictionaryExportName(
  kind: LocalDictionaryKind,
  text: SettingsText = chineseText,
): string {
  const names: Record<LocalDictionaryKind, string> = {
    pinyin: "水杉IME-拼音用户词库.txt",
    wubi: "水杉IME-五笔用户词库.txt",
    wubi98: "水杉IME-98五笔用户词库.txt",
    wubixsj: "水杉IME-新世纪五笔用户词库.txt",
    english: "水杉IME-英文用户词库.txt",
    quick_phrase: "水杉IME-快捷短语用户词库.txt",
    cantonese: "水杉IME-粤语用户词库.txt",
  };
  const englishName = englishDictionaryKindLabels[kind].toLowerCase().replaceAll(" ", "-");
  return text(names[kind], `metasequoia-${englishName}-personal-dictionary.txt`);
}

const englishDictionaryKindLabels: Record<LocalDictionaryKind, string> = {
  pinyin: "Pinyin",
  wubi: "Wubi 86",
  wubi98: "Wubi 98",
  wubixsj: "New Century Wubi",
  english: "English",
  quick_phrase: "Quick phrases",
  cantonese: "Cantonese",
};

export function dictionaryKindLabel(kind: string, text: SettingsText = chineseText): string {
  return text(
    {
      pinyin: "拼音",
      wubi: "86 五笔",
      wubi98: "98 五笔",
      wubixsj: "新世纪五笔",
      english: "英文",
      quick_phrase: "快捷短语",
      cantonese: "粤语",
    }[kind] ?? "词库",
    englishDictionaryKindLabels[kind as LocalDictionaryKind] ?? "the dictionary",
  );
}

export function dictionaryExportPayload(
  kind: LocalDictionaryKind,
  format: LocalDictionaryFormat,
  text: string,
): { body: string; rows: number } {
  const lines = text.split("\n").filter((line) => line.trim().length > 0);
  const wordColumn = format === "windows" ? 1 : 0;
  const kept =
    kind === "pinyin"
      ? lines.filter((line) => {
          const columns = line.split("\t");
          const word = columns[wordColumn]?.trim() ?? "";
          return Array.from(word).length > 1;
        })
      : lines;
  if (!kept.length) return { body: "", rows: 0 };
  const body = "\ufeff" + kept.join("\n") + "\n";
  if (utf8ByteLength(body) > MAX_DICTIONARY_EXPORT_BYTES) {
    throw new Error("dictionary_export_limit");
  }
  return { body, rows: kept.length };
}
