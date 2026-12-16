/** 引擎候选的身份：index 是跨页绝对序号，不是当前页上显示的序号。 */
export interface CandidateIdentity {
  session: number;
  generation: number;
  index: number;
}

export interface IdentifiedCandidate {
  id: CandidateIdentity;
}

/** 画出这一行时从引擎取得的身份、原始词面和来源。 */
export interface CandidateSelection extends IdentifiedCandidate {
  readonly text: string;
  readonly source: number;
}

/** Small, host-neutral pieces of the Windows candidate presentation contract. */
export class CandidatePresentationPolicy {
  /** Engine `CandidateSource::CloudPending`，只供宿主内部等待云候选，不能作为候选显示。 */
  static readonly CLOUD_PENDING_SOURCE: number = 15;

  static badge(source: number): string {
    if (source === 2) return " ☁️";
    if (source === 3) return " 🤖";
    return "";
  }

  /** Engine 候选来源 12：AI 占位行（「…」等待中，「—」没有结果），画成次要色，不加标记（#6888）。共享内核已经不再产出这种行（AI 回答到达时直接插在第一页最后一格），这里的处理留着，旧的库或数据里出现时仍按占位行对待。 */
  static aiPlaceholder(source: number): boolean {
    return source === 12;
  }

  static isVisible(source: number): boolean {
    return source !== CandidatePresentationPolicy.CLOUD_PENDING_SOURCE;
  }

  /** 把宿主显示序号映射回 Engine 候选列表的索引。 */
  static visibleIndices(sources: number[]): number[] {
    const indices: number[] = [];
    for (let index: number = 0; index < sources.length; index++) {
      if (CandidatePresentationPolicy.isVisible(sources[index])) {
        indices.push(index);
      }
    }
    return indices;
  }

  /** 将可见候选的位置映射为用户实际看到的候选身份。 */
  static identityAt(candidates: IdentifiedCandidate[], visibleIndices: number[], slot: number,
    session: number): CandidateIdentity | null {
    if (!Number.isSafeInteger(slot) || slot < 0 || slot >= visibleIndices.length) return null;
    return CandidatePresentationPolicy.identityFor(candidates[visibleIndices[slot]], session);
  }

  static identityFor(candidate: IdentifiedCandidate | undefined, session: number): CandidateIdentity | null {
    const id: CandidateIdentity | undefined = candidate?.id;
    if (id === undefined || id === null || id.session !== session
      || !Number.isSafeInteger(id.generation) || id.generation < 0
      || !Number.isSafeInteger(id.index) || id.index < 0) return null;
    return id;
  }
}
