import { errorCode } from "../core/error-code";
import { asciiLowercase } from "../core/text";
import type { SettingsText } from "../settings/settings-language";
import type { DictionaryEntry, LocalDictionaryKind } from "./dictionary-file";

const chineseText: SettingsText = (chinese) => chinese;

export function dictionaryErrorMessage(
  error: unknown,
  fallback: string,
  kind?: LocalDictionaryKind,
  text: SettingsText = chineseText,
): string {
  switch (errorCode(error)) {
    case "dictionary_busy":
      return text(
        "词库正在被输入法占用，请关闭正在使用输入法的程序后重试。",
        "The input method is using the dictionary. Close apps using it and try again.",
      );
    case "dictionary_import_rejected":
      return text(
        "词库拒绝了这次写入，请检查编码与词是否匹配。",
        "The dictionary rejected the write. Check that the code matches the entry.",
      );
    case "dictionary_too_large":
      return text(
        "词库文件过大：文件不能超过 32 MB，单行不能超过 60 KB，请拆分后再导入。",
        "The dictionary file is too large. Use files up to 32 MB with lines up to 60 KB.",
      );
    case "dictionary_read_rejected":
      return text(
        "词库拒绝了这次读取，请稍后重试。",
        "The dictionary could not be read. Try again later.",
      );
    case "dictionary_export_limit":
      return text(
        "词库导出文件过大，请分批导出。",
        "The export is too large. Export the dictionary in smaller batches.",
      );
    case "dictionary_bundled_readonly":
      return text(
        "内置词条只能调整权重或删除，不能修改编码和词。",
        "You can adjust the weight of a built-in entry or delete it. Its code and text are fixed.",
      );
    case "dictionary_pinyin_unavailable":
      return text(
        "拼音表不可用，无法校验这条词的读音。",
        "The Pinyin table is unavailable, so the pronunciation could not be checked.",
      );
    case "dictionary_reset_rejected":
      return text(
        "清除学习数据失败，请关闭正在使用输入法的程序后重试。",
        "Could not clear learned data. Close apps using the input method and try again.",
      );
    case "dictionary_unavailable":
      return text(
        "无法打开用户词库，请检查输入法是否正在运行。",
        "Could not open the personal dictionary. Check that the input method is running.",
      );
    case "dictionary_invalid_entry":
      return invalidDictionaryEntryMessage(kind, text);
    case "dictionary_scel_unsupported":
      return text(
        "这个文件不是能识别的搜狗细胞词库（.scel）。",
        "This file is not a supported Sogou .scel dictionary.",
      );
    case "dictionary_scel_malformed":
      return text(
        "细胞词库文件不完整或已损坏，请重新下载后再导入。",
        "The .scel file is incomplete or damaged. Download it again before importing.",
      );
    case "dictionary_scel_empty":
      return text("细胞词库里没有词条。", "The .scel dictionary contains no entries.");
    case "dictionary_scel_invalid":
      return text(
        "细胞词库读取失败，请重新选择文件。",
        "Could not read the .scel dictionary. Select the file again.",
      );
    case "dictionary_invalid_word":
      return text(
        "词条内容为空、过长或含控制字符，或权重超出 1 到 100000000 的范围。",
        "The entry is empty, too long, or contains control characters, or its weight is outside the range 1–100,000,000.",
      );
    default:
      return fallback;
  }
}

function invalidDictionaryEntryMessage(kind: string | undefined, text: SettingsText): string {
  switch (kind) {
    case "pinyin":
      return text(
        "拼音必须由完整音节组成，音节数需与汉字数一致，例如“你好”填 nihao 或 ni'hao。",
        "Use one complete Pinyin syllable per character. For example, enter nihao or ni'hao for 你好.",
      );
    case "wubi":
    case "wubi98":
    case "wubixsj":
      return text("五笔编码须为 1 到 4 个字母。", "Wubi codes must contain 1–4 letters.");
    case "quick_phrase":
      return text(
        "快捷短语编码只能包含英文字母，长度 1 到 32。",
        "Quick phrase codes must contain 1–32 English letters.",
      );
    case "english":
      return text(
        "英文编码只能包含字母、连字符和撇号。",
        "English codes may contain only letters, hyphens, and apostrophes.",
      );
    case "cantonese":
      return text(
        "粤语编码要写成不带声调的粤拼，每个字一个音节、用空格分开，音节数需与字数一致，例如“你好”填 nei hou。",
        "Use one toneless Jyutping syllable per character, separated by spaces. For example, enter nei hou for 你好.",
      );
    default:
      return text(
        "词条不符合词库规则，请检查编码与词条后再保存。",
        "The entry does not meet the dictionary rules. Check its code and text before saving.",
      );
  }
}

export function dictionaryKeyMatches(kind: string, key: string, query: string): boolean {
  if (!query) return true;
  // 拼音和粤语的编码按音节分开存，搜索时不必打出分隔。
  const syllabic = kind === "pinyin" || kind === "cantonese";
  const code = (text: string) =>
    syllabic ? asciiLowercase(text).replace(/[' ]/g, "") : asciiLowercase(text);
  return code(syllabic ? key : key.trim()).startsWith(code(query));
}

/** 兼容旧宿主未筛选的响应；词条查询不再误用编码前缀规则。 */
export function dictionaryEntryMatches(entry: DictionaryEntry, query: string): boolean {
  if (/[^\p{ASCII}]/u.test(query)) {
    const word = query.trim();
    return word.length > 0 && entry.value.includes(word);
  }
  return dictionaryKeyMatches(entry.kind, entry.key, query);
}

export function importFailureMessage(
  kind: string,
  error: unknown,
  text: SettingsText = chineseText,
): string {
  const reason =
    error instanceof Error
      ? error.message
      : typeof error === "string"
        ? error
        : typeof error === "object" && error !== null && "error" in error
          ? String((error as { error: unknown }).error)
          : "";
  const detail = dictionaryErrorMessage(error, reason, undefined, text);
  return detail
    ? text(`${kind}导入失败：${detail}`, `Could not import ${kind}. ${detail}`)
    : text(`${kind}导入失败，请检查文本格式。`, `Could not import ${kind}. Check the file format.`);
}
