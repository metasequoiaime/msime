/** 决定横向候选条要不要回到开头的那几项会话状态。 */
export interface CandidateStripState {
  readonly editing: string;
  readonly editingCaret: number;
  readonly page: number;
  readonly scheme: number;
  readonly localMode: string;
  readonly nineKeySingleCharacter: boolean;
  readonly nineKeyStrokes: string;
  readonly prediction: boolean;
}

/**
 * 横向候选条什么时候回到开头。
 *
 * 打字、退格、选词、翻页和改筛选换来的是另一份列表，要从第一个候选看起。组字没变时到的更新（在线候选、释义、停顿重解）不是用户要的换列表，正在往后找词时不能被拉回去，与 Android 的 `CandidateScrollAnchor` 用意相同。
 */
export class CandidateStripScrollPolicy {
  /** 同一个返回值表示同一份列表。`list` 是会话和候选代次：联想没有拼写可比，只能看代次。 */
  static identity(state: CandidateStripState, list: string): string {
    if (state.prediction || state.editing.length === 0) return `list:${list}`;
    return JSON.stringify([
      state.editing,
      state.editingCaret,
      state.page,
      state.scheme,
      state.localMode,
      state.nineKeySingleCharacter,
      state.nineKeyStrokes,
    ]);
  }
}
