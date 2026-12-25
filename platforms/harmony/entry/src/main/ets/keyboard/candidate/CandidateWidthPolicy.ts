import { CandidateTranslationStyle } from "./CandidateTranslationStyle";

/**
 * Estimates the width a desktop candidate panel needs before ArkUI has laid out its Text nodes.
 *
 * Harmony cannot synchronously measure a candidate row from the input-method ability, while the
 * ability must resize and place the panel before it is shown. The estimate intentionally favours
 * stable bounds over font-specific precision: wide code points use one em, Latin text uses a
 * half-em, and the result is clamped so a long provider annotation cannot cover the whole desktop.
 */
export interface CandidateWidthEntry {
  readonly text: string;
  readonly badge: string;
  readonly hint: string;
  readonly annotation: string;
  /** A Korean Hanja row's 훈음, which the vertical list draws beside the word; see CandidateGlossPolicy.hunEum. */
  readonly hunEum?: string;
  /** 「显示读音」打开时的读音（英文 `/…/` 音标，日文和韩文罗马字，法、西、俄、德语的 IPA），横排画在释义下面、竖排接在旁边；格子至少要放得下它。 */
  readonly pronunciation?: string;
}

export class CandidateWidthPolicy {
  static readonly MIN_WIDTH_VP: number = 280;
  static readonly MAX_WIDTH_VP: number = 720;
  private static readonly LATIN_EM: number = 0.58;
  private static readonly WIDE_EM: number = 1.0;
  /** 窗口自身围绕内容的内边距和边框，加上卡片两侧各 8vp 的内边距（`KeyboardMetrics.CANDIDATE_CARD_PADDING_VP`）。 */
  static readonly EXTRA_WIDTH_VP: number = 64;
  /** The right padding the view puts after a desktop ordinal. */
  static readonly ORDINAL_GAP_VP: number = 4;
  /** Room for the bar the view draws in front of the highlighted candidate, kept in every chip so the highlight moving never changes a width. */
  static readonly SELECTION_BAR_VP: number = 3;

  /** Approximate text extent without leaking platform font or layout dependencies into the host. */
  static textWidthVp(text: string, fontSize: number): number {
    if (fontSize <= 0) {
      throw new Error("Invalid candidate font size");
    }
    let ems: number = 0;
    for (const character of text) {
      const codePoint: number = character.codePointAt(0) ?? 0;
      ems += CandidateWidthPolicy.isWide(codePoint)
        ? CandidateWidthPolicy.WIDE_EM
        : CandidateWidthPolicy.LATIN_EM;
    }
    return ems * fontSize;
  }

  /** Return the clamped panel width for the current preedit and candidate page. */
  static widthVp(
    entries: CandidateWidthEntry[],
    editing: string,
    candidateFontSize: number,
    preeditFontSize: number,
    minWidthVp: number = CandidateWidthPolicy.MIN_WIDTH_VP,
    maxWidthVp: number = CandidateWidthPolicy.MAX_WIDTH_VP,
  ): number {
    if (
      candidateFontSize <= 0 ||
      preeditFontSize <= 0 ||
      minWidthVp < 0 ||
      maxWidthVp < minWidthVp
    ) {
      throw new Error("Invalid candidate width dimensions");
    }
    let contentWidth: number = CandidateWidthPolicy.textWidthVp(editing, preeditFontSize);
    for (const entry of entries) {
      const suffix = entry.badge + entry.hint + (entry.hunEum ?? "") + entry.annotation;
      const pronunciation: string = entry.pronunciation ?? "";
      // 竖排把音标接在词和释义后面，所以加上它的宽度，而不是和释义取较宽的那个。
      const candidateWidth =
        CandidateWidthPolicy.textWidthVp(entry.text, candidateFontSize) +
        CandidateWidthPolicy.textWidthVp(suffix, Math.max(12, candidateFontSize - 8)) +
        (pronunciation.length > 0
          ? CandidateTranslationStyle.gap(candidateFontSize) +
            CandidateWidthPolicy.textWidthVp(
              pronunciation,
              CandidateTranslationStyle.fontSize(candidateFontSize),
            )
          : 0);
      contentWidth = Math.max(contentWidth, candidateWidth);
    }
    return CandidateWidthPolicy.clampWidth(contentWidth, minWidthVp, maxWidthVp);
  }

  /**
   * The width a horizontal candidate window needs to show the whole page side by side.
   *
   * The Windows candidate window measures the preedit and every candidate on the page laid out in a row and sizes itself to that, clamped to half the monitor (`candidate_presenter.cpp`), so all of the page is visible and no candidate a number key selects is off-screen. `widthVp` takes the widest single entry, which is right for a vertical list and leaves most of a row scrolled away.
   */
  static rowWidthVp(
    entries: CandidateWidthEntry[],
    editing: string,
    candidateFontSize: number,
    preeditFontSize: number,
    chipPaddingVp: number,
    ordinalFontSize: number,
    minWidthVp: number = CandidateWidthPolicy.MIN_WIDTH_VP,
    maxWidthVp: number = CandidateWidthPolicy.MAX_WIDTH_VP,
  ): number {
    if (
      candidateFontSize <= 0 ||
      preeditFontSize <= 0 ||
      chipPaddingVp < 0 ||
      ordinalFontSize < 0 ||
      minWidthVp < 0 ||
      maxWidthVp < minWidthVp
    ) {
      throw new Error("Invalid candidate width dimensions");
    }
    let row: number = 0;
    entries.forEach((entry: CandidateWidthEntry, index: number): void => {
      row += Math.ceil(
        CandidateWidthPolicy.chipContentVp(entry, index, candidateFontSize, ordinalFontSize) +
          chipPaddingVp * 2,
      );
    });
    const contentWidth: number = Math.max(
      row,
      CandidateWidthPolicy.textWidthVp(editing, preeditFontSize),
    );
    return CandidateWidthPolicy.clampWidth(contentWidth, minWidthVp, maxWidthVp);
  }

  /** What one desktop chip holds between its paddings: the selection bar's room, the ordinal and its gap when `ordinalFontSize` is above zero, the word, and the badge, hint and annotation after it. The view sizes its chips with this too, so the window and the chips in it agree. */
  static chipContentVp(
    entry: CandidateWidthEntry,
    index: number,
    candidateFontSize: number,
    ordinalFontSize: number,
  ): number {
    const suffix: string = entry.badge + entry.hint + entry.annotation;
    const ordinal: number =
      ordinalFontSize > 0
        ? CandidateWidthPolicy.textWidthVp(`${index + 1}`, ordinalFontSize) +
          CandidateWidthPolicy.ORDINAL_GAP_VP
        : 0;
    const detailFont: number = Math.max(12, candidateFontSize - 8);
    const pronunciation: string = entry.pronunciation ?? "";
    return (
      CandidateWidthPolicy.SELECTION_BAR_VP +
      ordinal +
      CandidateWidthPolicy.textWidthVp(entry.text, candidateFontSize) +
      Math.max(
        suffix.length > 0 ? CandidateWidthPolicy.textWidthVp(suffix, detailFont) : 0,
        pronunciation.length > 0 ? CandidateWidthPolicy.textWidthVp(pronunciation, detailFont) : 0,
      )
    );
  }

  /** 「仅当前高亮」时候选词翻译只画在高亮行，高亮在同一页上移动，译文从一行换到另一行，按内容量出的窗口宽度会一缩一放。`reserved` 为真（视图里有候选标了 `translation_reserved`）且还是同一页时，宽度不比这一页已经用过的 `previousVp` 窄；更长的译文照常撑宽。 */
  static steadyWidthVp(
    widthVp: number,
    reserved: boolean,
    samePage: boolean,
    previousVp: number,
  ): number {
    return reserved && samePage ? Math.max(widthVp, previousVp) : widthVp;
  }

  /** 认出「同一页」用的键：页号和这一页每个候选的文字。高亮移动不改变它，翻页或候选变了就是另一页。 */
  static pageKey(entries: CandidateWidthEntry[], page: number): string {
    return `${page}\n${entries.map((entry: CandidateWidthEntry): string => entry.text).join("\n")}`;
  }

  private static clampWidth(contentWidth: number, minWidthVp: number, maxWidthVp: number): number {
    const boundedMinimum: number = Math.max(
      CandidateWidthPolicy.MIN_WIDTH_VP,
      Math.min(maxWidthVp, minWidthVp),
    );
    return Math.min(
      maxWidthVp,
      Math.max(boundedMinimum, Math.ceil(contentWidth + CandidateWidthPolicy.EXTRA_WIDTH_VP)),
    );
  }

  /** 占一个字宽的字符：汉字（含扩展 B 之后各区，如「𠮷」「𰻞」）、假名、谚文、全角符号（含 `￥` 一段）和表情（含 `🀄` `🆗` 所在的牌面与方框字母区）。 */
  private static isWide(codePoint: number): boolean {
    return (
      (codePoint >= 0x1100 && codePoint <= 0x115f) ||
      (codePoint >= 0x2e80 && codePoint <= 0xa4cf) ||
      (codePoint >= 0xac00 && codePoint <= 0xd7ff) ||
      (codePoint >= 0xf900 && codePoint <= 0xfaff) ||
      (codePoint >= 0xfe10 && codePoint <= 0xfe6f) ||
      (codePoint >= 0xff01 && codePoint <= 0xff60) ||
      (codePoint >= 0xffe0 && codePoint <= 0xffe6) ||
      (codePoint >= 0x1f000 && codePoint <= 0x1faff) ||
      (codePoint >= 0x20000 && codePoint <= 0x3ffff)
    );
  }
}
