import { CorrectionMarkPolicy } from "./CorrectionMarkPolicy";

interface CorrectionCandidate {
  readonly annotation: string;
  readonly corrected?: boolean;
  readonly confident_correction?: boolean;
}

export interface CandidateCorrectionPresentation {
  readonly annotation: string;
  readonly marker: boolean;
  readonly confident: boolean;
}

export class CandidateCorrectionDisplayPolicy {
  static project(
    display: string | undefined,
    candidate: CorrectionCandidate,
    editing: string,
    preedit: string,
  ): CandidateCorrectionPresentation {
    const changed = display === "marker" || display === "hidden";
    const correctionAnnotation =
      changed &&
      candidate.corrected === true &&
      candidate.annotation.length > 0 &&
      (CandidateCorrectionDisplayPolicy.matches(candidate.annotation, editing) ||
        CandidateCorrectionDisplayPolicy.matches(candidate.annotation, preedit));
    return {
      annotation: correctionAnnotation ? "" : candidate.annotation,
      marker: display === "marker" && candidate.corrected === true,
      confident:
        display !== "hidden" && CorrectionMarkPolicy.confident(candidate.confident_correction),
    };
  }

  // 引擎把纠错原串与辅助码放在同一个字段。按引擎折叠规则比对原串，保留其他注释。
  private static matches(annotation: string, input: string): boolean {
    return (
      annotation === input ||
      annotation ===
        input.replace(/'/g, "").replace(/[A-Z]/g, (letter: string): string => letter.toLowerCase())
    );
  }
}
