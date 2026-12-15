#pragma once

namespace msime::windows {
enum class CandidateCorrectionDisplay : unsigned { Full = 0, Marker = 1, Hidden = 2 };

// 按纠错标注显示选项过滤一帧可见候选：只裁掉纠错原始拼写与星号，保留候选身份、上屏文字和非纠错辅助码。
template <class Presentation>
void apply_correction_display(Presentation &presentation, CandidateCorrectionDisplay display) {
  if (!presentation.visible || display == CandidateCorrectionDisplay::Full)
    return;
  for (auto &candidate : presentation.candidates) {
    if (!candidate.corrected)
      continue;
    if (!candidate.correction_annotation.empty() &&
        candidate.annotation == candidate.correction_annotation)
      candidate.annotation.clear();
    if (display == CandidateCorrectionDisplay::Hidden)
      candidate.corrected = false;
  }
}
} // namespace msime::windows
