import { exceptionMessage } from "../core/exception-message";
import {
  binaryCollectionFormat,
  collectionFailureMessage,
  collectionFormatForFile,
  collectionImportMessage,
  collectionNameFromFile,
  type CollectionImportSource,
  type DictionaryCollectionsClient,
  type DictionaryCollectionsView,
} from "./dictionary-collections";
import { MAX_SCEL_FILE_BYTES, readDictionaryFile, readScelFile } from "./dictionary-file";
import { SCEL_PERSONAL_USE_NOTICE } from "./dictionary-messages";
import { dictionaryFileSizeLabel } from "./dictionary-size";
import type { SettingsText } from "../settings/settings-language";

/** 命名词库一次导入的文本上限，与 client-services 的 `MAX_IMPORT_TEXT_BYTES` 相同。 */
const MAX_COLLECTION_IMPORT_BYTES = 16 * 1024 * 1024;

export interface DictionaryCollectionImportOptions {
  collections: Pick<DictionaryCollectionsClient, "importFile" | "importBytes">;
  source: Pick<CollectionImportSource, "format">;
  file: File;
  text?: SettingsText;
  /** 由调用方在文件准备开始前捕获，读取期间失效时不再提交或返回提示。 */
  isCurrent: () => boolean;
  /** 沿用调用方的修改忙碌、错误提示、刷新及结果归属。 */
  run: (
    action: () => Promise<DictionaryCollectionsView>,
  ) => Promise<DictionaryCollectionsView | undefined>;
}

function readFailure(error: unknown, file: File, maxBytes: number, text: SettingsText): string {
  return text(
    exceptionMessage(error, "读取文件失败，请重新选择。"),
    file.size > maxBytes
      ? `This file exceeds the ${dictionaryFileSizeLabel(maxBytes)} limit.`
      : "Could not read the file. Choose it again.",
  );
}

/** 读取并导入一个命名词库文件，返回当前操作的提示；不依赖设置表单或提示容器。 */
export async function importDictionaryCollectionFile({
  collections,
  source,
  file,
  text = (chinese) => chinese,
  isCurrent,
  run,
}: DictionaryCollectionImportOptions): Promise<string> {
  if (!isCurrent()) return "";
  const name = collectionNameFromFile(file.name);
  const format = collectionFormatForFile(file.name, source.format);
  if (binaryCollectionFormat(format)) {
    const importBytes = collections.importBytes;
    if (!importBytes) return collectionFailureMessage({ code: "unsupported_format" }, text);
    let encoded: string;
    try {
      encoded = await readScelFile(file, MAX_SCEL_FILE_BYTES);
    } catch (error) {
      return isCurrent() ? readFailure(error, file, MAX_SCEL_FILE_BYTES, text) : "";
    }
    if (!isCurrent()) return "";
    const next = await run(() => importBytes.call(collections, name, format, encoded));
    if (!next || !isCurrent()) return "";
    return (
      collectionImportMessage(name, next.import, text) +
      text(
        `。${SCEL_PERSONAL_USE_NOTICE}`,
        " The Sogou dictionary belongs to its original authors. Imported entries are for personal use on this device and cannot be published to the community.",
      )
    );
  }
  let entries: string;
  try {
    entries = await readDictionaryFile(file, MAX_COLLECTION_IMPORT_BYTES);
  } catch (error) {
    return isCurrent() ? readFailure(error, file, MAX_COLLECTION_IMPORT_BYTES, text) : "";
  }
  if (!isCurrent()) return "";
  const next = await run(() => collections.importFile(name, format, entries));
  return next && isCurrent() ? collectionImportMessage(name, next.import, text) : "";
}
