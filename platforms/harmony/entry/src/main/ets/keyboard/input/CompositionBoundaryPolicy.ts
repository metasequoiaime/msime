export enum CompositionBoundaryAction {
  NONE = "none",
  COMMIT_RAW = "commit-raw",
  FINISH_COMPOSITION = "finish-composition",
}

export enum CompositionBoundary {
  MODE_SWITCH = "mode-switch",
  DEACTIVATE = "deactivate",
}

/** How a mode or panel boundary preserves text already entered into the current scheme. */
export class CompositionBoundaryPolicy {
  static action(
    composing: boolean,
    japanese: boolean,
    boundary: CompositionBoundary,
    commitsOnBlur: boolean = false,
    composesDigits: boolean = false,
  ): CompositionBoundaryAction {
    if (!composing) {
      return CompositionBoundaryAction.NONE;
    }
    // A Korean syllable, a Zhuyin conversion or a Vietnamese word is text the user already wrote, like Japanese kana (`commits_on_blur`); the keys behind it are not something to commit instead.
    // 九键的原文是数字（`94` 是「xi」），不是用户想写的字，切到英文时也上屏转换结果，与 iOS 的 `CompositionBoundaryPolicy` 相同；14 键、18 键的原文上屏由 Engine 自己换成首选。
    if (
      boundary === CompositionBoundary.DEACTIVATE ||
      japanese ||
      commitsOnBlur ||
      composesDigits
    ) {
      return CompositionBoundaryAction.FINISH_COMPOSITION;
    }
    return CompositionBoundaryAction.COMMIT_RAW;
  }

  /** 正在组的是不是九键的数字：九键或九键双拼的网格开着，原文只有数字和分词的 `'`。网格开着时外接键盘打的字母不算，照旧按原文上屏；本地模式的原文带入口字母，也不算。 */
  static composesDigits(nineKeyGrid: boolean, editing: string): boolean {
    return nineKeyGrid && /^[0-9']+$/.test(editing);
  }
}
