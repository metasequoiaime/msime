import type { DictionaryImportResult } from "./dictionary-contracts";
import type { PersonalDictionaryImportEntry } from "./dictionary-file";
import type { SettingsText } from "../settings/settings-language";
import { dictionaryKindLabel } from "./dictionary-export";

const chineseText: SettingsText = (chinese) => chinese;

export type ImportSummary = Omit<DictionaryImportResult, "failed"> & {
  failed?: DictionaryImportResult["failed"];
};

/** 导入完成的提示。`source` 是放在最前面的一句来源说明，例如细胞词库的「已读取搜狗细胞词库「…」的 n 个词条。」。 */
export function describeImportResult(
  kind: string,
  result: ImportSummary,
  source = "",
  text: SettingsText = chineseText,
): string {
  const parts = [
    `${source}${text(`${kind}导入完成，共 ${result.applied} 条。`, `Imported into ${kind}. Entries applied: ${result.applied}.`)}`,
  ];
  if (result.failed) {
    const failures = result.first_failures ?? [];
    const lines = failures.map((failure) => failure.line).join(text("、", ", "));
    parts.push(
      lines
        ? text(
            `跳过 ${result.failed} 行，首先出现在第 ${lines} 行。`,
            `Skipped rows: ${result.failed}. First affected rows: ${lines}.`,
          )
        : text(`跳过 ${result.failed} 行。`, `Skipped rows: ${result.failed}.`),
    );
    if (failures.some((failure) => failure.issue === "rejected")) {
      parts.push(
        text(
          "其中部分行的编码与词不匹配，例如简拼、或音节数与汉字数不一致。",
          "Some codes do not match their entries. Check for abbreviated Pinyin or a mismatch between syllables and characters.",
        ),
      );
    }
  }
  if (result.truncated)
    parts.push(
      text(
        "文件过长，仅导入了前一部分。",
        "The file was too long, so only the beginning was imported.",
      ),
    );
  if (result.swapped)
    parts.push(
      text(
        "该文件的两列与所选格式相反，已按文件本身的顺序读取。",
        "The file reverses the columns in the selected format. The columns were read in the order detected in the file.",
      ),
    );
  return parts.join(text("", " "));
}

/** 细胞词库导入成功后接在提示末尾的一句：导入的词只给用户自己在本机用，社区发布会拦下它们（`thirdPartyMatches`）。原因见 `.agents/notes/implemented/feature/2026-10-17-scel-community-publish-guard.md`。 */
export const SCEL_PERSONAL_USE_NOTICE =
  "搜狗细胞词库的整理成果属于原作者，导入的词只供你在本机使用，不能发布到社区。";
export const SCEL_PERSONAL_USE_NOTICE_EN =
  "The Sogou dictionary belongs to its original authors. Imported entries are for personal use on this device and cannot be published to the community.";

/** 细胞词库导入提示的来源句。 */
export function scelImportSource(
  name: string,
  entries: number,
  text: SettingsText = chineseText,
): string {
  return name
    ? text(
        `已读取搜狗细胞词库「${name}」的 ${entries} 个词条。`,
        `Read ${entries} entries from the Sogou dictionary “${name}”. `,
      )
    : text(
        `已读取搜狗细胞词库的 ${entries} 个词条。`,
        `Read ${entries} entries from the Sogou dictionary. `,
      );
}

export function dictionaryKindKeyHint(kind: string, text: SettingsText = chineseText): string {
  switch (kind) {
    case "wubi":
    case "wubi98":
    case "wubixsj":
      return text("1–4 个字母", "1–4 letters");
    case "quick_phrase":
      return text("1–32 个字母", "1–32 letters");
    case "english":
      return text("1–64 个字母", "1–64 letters");
    case "pinyin":
      return text(
        "完整音节，用 ' 分隔，如 ni'hao",
        "Complete syllables separated by apostrophes, e.g. ni'hao",
      );
    case "cantonese":
      return text(
        "粤拼，每字一个音节，用空格分隔，如 nei hou",
        "One Jyutping syllable per character, separated by spaces, e.g. nei hou",
      );
    default:
      return "";
  }
}

const personalDictionaryKindTitles: Record<PersonalDictionaryImportEntry["kind"], string> = {
  pinyin: "拼音",
  wubi: "86 五笔",
  wubi98: "98 五笔",
  wubixsj: "新世纪五笔",
  quickPhrase: "快捷短语",
  english: "英文",
  cantonese: "粤语",
};

export function personalDictionaryKindTitle(
  kind: PersonalDictionaryImportEntry["kind"],
  text: SettingsText = chineseText,
): string {
  return text(
    personalDictionaryKindTitles[kind],
    dictionaryKindLabel(
      kind === "quickPhrase" ? "quick_phrase" : kind,
      (_chinese, english) => english,
    ),
  );
}
