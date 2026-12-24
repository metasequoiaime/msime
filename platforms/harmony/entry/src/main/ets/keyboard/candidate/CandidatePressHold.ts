/**
 * 手指按着候选时，把会换掉候选的异步结果留到松手之后，与 Android 的 `CandidateHoldGate` 相同。
 *
 * 候选条的 `ForEach` 键里有候选身份的代次。按着时换代，按下的那一格被销毁，松手的点击什么也选不中；点击就算送到，也带着过期的代次。
 */
export class CandidatePressHold {
  static readonly RECHECK_MS: number = 16;
  /** 抬起和点击是同一次触摸里先后送到的两件事，抬起后再留一小会儿，让点击先执行。 */
  static readonly RELEASE_MS: number = 50;
  /** 按下的节点被别的更新换掉时可能收不到抬起。按得再久也只等这么长，结果不会一直压着。 */
  static readonly MAX_HOLD_MS: number = 2000;

  private pressedAt: number = -1;
  private releasedAt: number = -1;
  private waiting: number = 0;

  press(now: number): void {
    this.pressedAt = now;
    this.releasedAt = -1;
  }

  release(now: number): void {
    if (this.pressedAt >= 0 && this.releasedAt < 0) this.releasedAt = now;
  }

  held(now: number): boolean {
    if (this.pressedAt < 0) return false;
    return this.releasedAt < 0
      ? now - this.pressedAt < CandidatePressHold.MAX_HOLD_MS
      : now - this.releasedAt < CandidatePressHold.RELEASE_MS;
  }

  /** 停顿重解要不要再等：按着候选，或者还有更早到的在线结果没应用。让在线结果先走，它带的代次才不会被重解推过期。 */
  defersRerank(now: number): boolean {
    return this.waiting > 0 || this.held(now);
  }

  /** 没按着时马上返回；按着时等到松手。返回后调用方要重新核对会话和请求是否仍然有效。 */
  async whenFree(
    now: () => number,
    schedule: (callback: () => void, delay: number) => void,
  ): Promise<void> {
    if (!this.held(now())) return;
    this.waiting++;
    try {
      while (this.held(now())) {
        await new Promise<void>((resolve: () => void): void => {
          schedule(resolve, CandidatePressHold.RECHECK_MS);
        });
      }
    } finally {
      this.waiting--;
    }
  }
}
