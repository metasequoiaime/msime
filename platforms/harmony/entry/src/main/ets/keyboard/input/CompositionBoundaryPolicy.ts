export enum CompositionBoundaryAction {
  NONE = "none",
  COMMIT_RAW = "commit-raw",
  FINISH_COMPOSITION = "finish-composition",
}

export enum CompositionBoundary {
  MODE_SWITCH = "mode-switch",
  /** 键盘上的语言键，且组字要先完成转换，见 `CompositionBoundaryPolicy.languageKey`。 */
  CONVERTING_LANGUAGE_KEY = "converting-language-key",
  DEACTIVATE = "deactivate",
}

/** How a mode or panel boundary preserves text already entered into the current scheme. */
export class CompositionBoundaryPolicy {
  /**
   * 键盘上的语言键用哪个边界：粤拼和粤语双拼有候选时先把首选汉字上屏再切英文，与 iOS 相同（#11629）；没有候选时和其余方案仍是普通的 `MODE_SWITCH`。实体键盘的 Shift、工具栏按钮和选方案不经这里。
   */
  static languageKey(cantonese: boolean, hasCandidates: boolean): CompositionBoundary {
    return cantonese && hasCandidates
      ? CompositionBoundary.CONVERTING_LANGUAGE_KEY
      : CompositionBoundary.MODE_SWITCH;
  }

  static action(
    composing: boolean,
    japanese: boolean,
    boundary: CompositionBoundary,
    commitsOnBlur: boolean = false,
  ): CompositionBoundaryAction {
    if (!composing) {
      return CompositionBoundaryAction.NONE;
    }
    // A Korean syllable, a Zhuyin conversion or a Vietnamese word is text the user already wrote, like Japanese kana (`commits_on_blur`); the keys behind it are not something to commit instead.
    if (boundary === CompositionBoundary.DEACTIVATE || japanese || commitsOnBlur) {
      return CompositionBoundaryAction.FINISH_COMPOSITION;
    }
    if (boundary === CompositionBoundary.CONVERTING_LANGUAGE_KEY) {
      return CompositionBoundaryAction.FINISH_COMPOSITION;
    }
    return CompositionBoundaryAction.COMMIT_RAW;
  }
}
