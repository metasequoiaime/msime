import type { CommunityResource } from "../community/community-resource-model";
import { formatZhNumber } from "../core/format-number";
import type { SettingsText } from "../settings/settings-language";

/**
 * 命名词库（`msime_client_dictionary_collections`）在界面上的形状，与 client-services `dictionary/collections.rs` 的 `DictionaryCollectionsView` 一致。
 *
 * Engine 只有一个用户词库；命名词库是它上面的一层元数据，词条经个人词库队列分批送进 Engine，所以启用、停用、删除只增删「不属于别的已启用词库、也不是用户自己加的」那些词。内置拼音词库不是集合，任何修改都会得到 `builtin_locked`。
 */
export type DictionaryCollectionKind = "pinyin" | "wubi" | "quickPhrase" | "english";

export type DictionaryCollectionSource =
  | { type: "user" }
  | { type: "import"; format: string }
  | { type: "community"; resource_id: string; revision: number };

export interface DictionaryCollection {
  id: string;
  name: string;
  kind: DictionaryCollectionKind;
  source: DictionaryCollectionSource;
  enabled: boolean;
  entry_count: number;
  /** 还没交给个人词库队列的增删条数。 */
  pending: number;
}

export interface DictionaryCollectionWord {
  kind: DictionaryCollectionKind;
  key: string;
  value: string;
  weight: number;
}

export interface DictionaryCollectionImportReport {
  imported: number;
  duplicates: number;
  failed: number;
  truncated: boolean;
  swapped: boolean;
}

export interface DictionaryCollectionsView {
  collections: DictionaryCollection[];
  /** client-services 接受的导入格式。 */
  formats: string[];
  import?: DictionaryCollectionImportReport;
  sent?: number;
  /** 只在 `thirdPartyMatches` 时给出：候选词里出现在搜狗细胞词库导入的词库中的那些的下标。 */
  third_party_matches?: number[];
}

/** 宿主提供的命名词库操作；每个操作都返回整份视图，失败时抛出带 `code` 的记录。 */
export interface DictionaryCollectionsClient {
  load(): Promise<DictionaryCollectionsView>;
  /** 把还没送出的增删再送一批，「刷新词库」用。 */
  flush(): Promise<DictionaryCollectionsView>;
  create(name: string): Promise<DictionaryCollectionsView>;
  delete(id: string): Promise<DictionaryCollectionsView>;
  setEnabled(id: string, enabled: boolean): Promise<DictionaryCollectionsView>;
  addWords(id: string, entries: DictionaryCollectionWord[]): Promise<DictionaryCollectionsView>;
  /** 导入成一个新词库。 */
  importFile(name: string, format: string, text: string): Promise<DictionaryCollectionsView>;
  /** 把二进制词库文件（目前只有搜狗细胞词库 `scel`）按 base64 导入成一个新词库。宿主没有它时，「添加词库」里不列细胞词库。 */
  importBytes?(
    name: string,
    format: string,
    bytesBase64: string,
  ): Promise<DictionaryCollectionsView>;
  /** 把社区词库装成一个词库；再装同一个词库会更新它，而不是再建一个。 */
  installCommunity(resource: CommunityResource): Promise<DictionaryCollectionsView>;
  /** 发布社区词库前的核对：`entries` 里哪些来自搜狗细胞词库导入的词库（视图的 `third_party_matches`，最多 128 个词）。只读。 */
  thirdPartyMatches?(entries: DictionaryCollectionWord[]): Promise<DictionaryCollectionsView>;
}

export const MAX_COLLECTION_NAME_CHARS = 32;

/** 词库名能否使用：1–32 个字，首尾没有空白，没有控制字符。与 client-services 的校验相同，提交前先在界面上挡住。 */
export function validCollectionName(name: string): boolean {
  if (name.length === 0 || name !== name.trim()) return false;
  if (Array.from(name).length > MAX_COLLECTION_NAME_CHARS) return false;
  return !/\p{Cc}/u.test(name);
}

/** 拼音编码能否作为新词的编码：小写字母，音节之间可以用撇号分隔，不以撇号开头或结尾。 */
export function validPinyinCode(code: string): boolean {
  return code.length > 0 && code.length <= 64 && /^[a-z]+(?:'[a-z]+)*$/.test(code);
}

/** 把用户输入的拼音收成编码：去掉首尾空白、转小写，空格和中文撇号都当作音节分隔。 */
export function normalizePinyinCode(input: string): string {
  return input.trim().toLowerCase().replace(/[‘’]/g, "'").replace(/\s+/g, "'");
}

/** 新加的粤语词的权重。粤语词库的权重按语料词频算，多字词大多在几万以下：手动加的词默认排在同一编码的多数发布词前面，单字的高频读音仍在它前面。 */
export const CANTONESE_NEW_WORD_WEIGHT = 100_000;

/** 粤语编码能否作为新词的编码：每个音节是小写字母，末尾可以带声调数字 1–6，音节之间一个空格。Engine 存之前去掉声调。 */
export function validCantoneseCode(code: string): boolean {
  return code.length > 0 && code.length <= 512 && /^[a-z]+[1-6]?(?: [a-z]+[1-6]?)*$/.test(code);
}

/** 把用户输入的粤拼收成编码：去掉首尾空白、转小写，空白和撇号（含中文撇号）都当作一个音节分隔。 */
export function normalizeCantoneseCode(input: string): string {
  return input
    .trim()
    .toLowerCase()
    .replace(/[‘’'\s]+/g, " ")
    .trim();
}

/** 编码的展示写法：音节之间用排版撇号（`pin’yin`）。 */
export function displayPinyinCode(code: string): string {
  return code.replace(/'/g, "’");
}

/** 从文件名得到新词库的名字：去掉扩展名（`.dict.yaml` 算一个）和控制字符，截到 32 个字，收不出来时用「导入的词库」。 */
export function collectionNameFromFile(fileName: string): string {
  let name = fileName.trim();
  if (name.toLowerCase().endsWith(".dict.yaml")) {
    name = name.slice(0, -".dict.yaml".length);
  } else {
    const dot = name.lastIndexOf(".");
    if (dot >= 0) name = name.slice(0, dot);
  }
  const kept = Array.from(name.replace(/\p{Cc}/gu, ""))
    .slice(0, MAX_COLLECTION_NAME_CHARS)
    .join("")
    .trim();
  return validCollectionName(kept) ? kept : "导入的词库";
}

/** 按文件名推断格式：`.scel` 是搜狗细胞词库，`.yaml`、`.yml` 是 Rime 词典，其余用来源列表里选的格式。与 Android 的 `formatForFile` 相同。 */
export function collectionFormatForFile(fileName: string, chosen: string): string {
  const lower = fileName.toLowerCase();
  if (lower.endsWith(".scel")) return "scel";
  return lower.endsWith(".yaml") || lower.endsWith(".yml") ? "rime" : chosen;
}

/** 按 base64 传给宿主的二进制格式。 */
export function binaryCollectionFormat(format: string): boolean {
  return format === "scel";
}

export interface CollectionImportSource {
  format: string;
  title: string;
  accept: string;
}

/** 「导入词库」的来源：只列 client-services 接受的格式，按「文本、搜狗、Rime、纯汉字」排。`standard` 和 `windows` 是文本文件的两种列顺序，client-services 在 `txt` 里自动识别，不单独列出。与 Android 的 `importSources` 相同。 */
export function collectionImportSources(
  formats: readonly string[],
  text: SettingsText = (chinese) => chinese,
): CollectionImportSource[] {
  const sources: CollectionImportSource[] = [];
  if (formats.includes("txt")) {
    sources.push({
      format: "txt",
      title: text("导入文本文件", "Import text file"),
      accept: ".txt,text/plain",
    });
  }
  if (formats.includes("scel")) {
    sources.push({
      format: "scel",
      title: text("导入搜狗细胞词库", "Import Sogou .scel dictionary"),
      accept: ".scel,application/octet-stream",
    });
  }
  if (formats.includes("rime")) {
    sources.push({
      format: "rime",
      title: text("导入 Rime 词典", "Import Rime dictionary"),
      accept: ".yaml,.yml,text/plain",
    });
  }
  if (formats.includes("hans")) {
    sources.push({
      format: "hans",
      title: text("导入纯汉字词表", "Import Chinese word list"),
      accept: ".txt,text/plain",
    });
  }
  return sources;
}

/** 导入完成后的提示，与 Android 的写法一致。 */
export function collectionImportMessage(
  name: string,
  report: DictionaryCollectionImportReport | undefined,
  text: SettingsText = (chinese) => chinese,
): string {
  const imported = text(`已导入「${name}」`, `Imported “${name}”`);
  const end = text("", ".");
  if (!report) return imported + end;
  const parts = [imported, text(`${report.imported} 条`, `Entries imported: ${report.imported}`)];
  if (report.duplicates > 0) {
    parts.push(
      text(`跳过重复 ${report.duplicates} 条`, `Duplicates skipped: ${report.duplicates}`),
    );
  }
  if (report.failed > 0) {
    parts.push(text(`${report.failed} 行无法识别`, `Unreadable lines: ${report.failed}`));
  }
  if (report.truncated) parts.push(text("词库已满", "The dictionary is full"));
  return parts.join(text("，", ". ")) + end;
}

/** 将 client-services 的错误码用于显示。简体中文文案沿用 Android 的 `failureMessage`。 */
export function collectionFailureMessage(
  error: unknown,
  text: SettingsText = (chinese) => chinese,
): string {
  const code =
    typeof error === "object" && error !== null && "code" in error
      ? String((error as { code: unknown }).code)
      : "";
  switch (code) {
    case "collections_name_invalid":
      return text(
        "词库名需要 1–32 个字，首尾不能有空格。",
        "Use 1–32 characters without spaces at the start or end.",
      );
    case "collections_limit":
      return text("词库数量已达上限。", "The dictionary limit has been reached.");
    case "collections_not_found":
      return text(
        "这个词库已经不在了，列表已刷新。",
        "This dictionary is no longer available. The list has been refreshed.",
      );
    case "builtin_locked":
      return text(
        "内置词库始终启用，不能停用或改名。",
        "Built-in dictionaries stay enabled and keep their original names.",
      );
    case "unsupported_format":
      return text("暂不支持这种文件格式。", "This file format is unsupported.");
    case "import_empty":
      return text("文件是空的。", "The file is empty.");
    case "collections_too_large":
      return text("文件太大，词库存不下。", "The file is too large for the dictionary.");
    case "import_control_characters":
      return text(
        "文件里有无法识别的字符，请确认是文本格式。",
        "The file contains unreadable characters. Check that it is a text file.",
      );
    case "import_no_usable_rows":
      return text(
        "没有读到可用的词条，请检查文件格式。",
        "No usable entries were found. Check the file format.",
      );
    case "import_malformed":
      return text(
        "文件不完整或已损坏，请重新下载。",
        "The file is incomplete or damaged. Download it again.",
      );
    case "collections_corrupt":
      return text(
        "词库文件已损坏，为避免丢失没有改动它。",
        "The dictionary file is damaged. The original file was preserved.",
      );
    case "personal_dictionary_busy":
      return text(
        "键盘正在整理词库，请稍后再试。",
        "The keyboard is updating the dictionary. Try again in a moment.",
      );
    default:
      return text("词库操作失败，请稍后重试。", "The dictionary operation failed. Try again.");
  }
}

/** 已安装列表里一个词库的副标题：「1,234 条」，社区来的加「 · 社区」，搜狗细胞词库导入的加「 · 搜狗细胞词库 · 仅本机」（它的词不能发布到社区），还有没送出的增删时加「 · n 条待同步」。 */
export function collectionSubtitle(
  collection: DictionaryCollection,
  text: SettingsText = (chinese) => chinese,
): string {
  const count = formatZhNumber(collection.entry_count);
  const pending = formatZhNumber(collection.pending);
  const parts = [text(`${count} 条`, `Entries: ${count}`)];
  if (collection.source.type === "community") parts.push(text("社区", "Community"));
  if (collection.source.type === "import" && binaryCollectionFormat(collection.source.format))
    parts.push(text("搜狗细胞词库 · 仅本机", "Sogou .scel · On this device"));
  if (collection.pending > 0) parts.push(text(`${pending} 条待同步`, `Pending sync: ${pending}`));
  return parts.join(" · ");
}
