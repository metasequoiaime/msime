#!/usr/bin/env python3
"""检查候选翻译的布局接线。候选内容和开关由鸿蒙候选适配器行为测试覆盖。"""

from pathlib import Path
import re


def main() -> int:
    root = Path(__file__).resolve().parents[1]
    session = (root / "platforms/harmony/entry/src/main/ets/keyboard/KeyboardSession.ets").read_text()
    view = (root / "platforms/harmony/entry/src/main/ets/keyboard/KeyboardView.ets").read_text()
    ability = (
        root
        / "platforms/harmony/entry/src/main/ets/inputmethodextability/KeyboardExtensionAbility.ets"
    ).read_text()
    metrics = (root / "platforms/harmony/entry/src/main/ets/keyboard/KeyboardMetrics.ts").read_text()

    required = {
        "pre-arrival row decision": "CandidateGlossLayoutPolicy.rows" in session
        and "glossRows(): number" in session,
        "word-sized unglossed chips": re.search(
            r"if\s*\(!CandidateChipWidth\.reservesColumn\(KeyboardSession\.shared\.glossesExpected\(\),\s*"
            r"candidate\.source,\s*candidate\.hunEum\)\)\s*\{\s*"
            r"return CandidateLayoutPolicy\.chipWidth\(this\.candidateGeometry\(\),\s*"
            r"this\.settings\.candidateFontSize,\s*word,\s*padding\);",
            view,
        ) is not None,
        "dedicated horizontal gloss line": "candidateUsesGlossLine()" in view
        and "this.candidateGlossLine(candidate)" in view
        and "CandidateGlossPolicy.glossLine(candidate.hunEum" in view,
        "fixed gloss height": "CANDIDATE_GLOSS_LINE_HEIGHT_VP: number = 14" in metrics
        and "KeyboardMetrics.glossHeightVp" in view,
        "native panel resize": "KeyboardSession.shared.glossRows()" in ability,
    }
    problems = [name for name, present in required.items() if not present]
    if problems:
        for problem in problems:
            print(f"missing candidate translation wiring: {problem}")
        return 1
    print("harmony candidate translation: stable gloss rows are wired")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
