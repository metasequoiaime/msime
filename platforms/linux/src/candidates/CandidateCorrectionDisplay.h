#pragma once

#include <nlohmann/json.hpp>

#include <string>
#include <string_view>

namespace msime::linux_host {

// 纠错候选的标注档位，共享偏好 `candidate_correction_display`：full 画「*」和原始拼写（默认），marker 只画「*」，hidden 两样都不画。与 Windows 的 apply_correction_display、macOS 的 MSIMECandidateForCorrectionDisplay 同义，IBus 和 Fcitx5 共用。
enum class CandidateCorrectionDisplay { Full, Marker, Hidden };

// 缺字段、值不认得时按 full，和其他平台一样不改变老用户看到的候选。
inline CandidateCorrectionDisplay candidate_correction_display(const nlohmann::json &preferences) {
  if (!preferences.is_object()) return CandidateCorrectionDisplay::Full;
  const auto value = preferences.find("candidate_correction_display");
  if (value == preferences.end() || !value->is_string()) return CandidateCorrectionDisplay::Full;
  const auto &name = value->get_ref<const std::string &>();
  if (name == "marker") return CandidateCorrectionDisplay::Marker;
  if (name == "hidden") return CandidateCorrectionDisplay::Hidden;
  return CandidateCorrectionDisplay::Full;
}

// 注释是不是纠错前的原始拼写：引擎写入时按 fold_reading 去掉隔音符「'」、ASCII 大写转小写，这里按同一规则和 editing_text、preedit 比较，辅助码等别的注释不受影响。
inline bool correction_annotation_matches(std::string_view annotation, std::string_view spelling) {
  if (annotation == spelling) return true;
  std::size_t matched = 0;
  for (char character : spelling) {
    if (character == '\'') continue;
    if (character >= 'A' && character <= 'Z') character = static_cast<char>(character - 'A' + 'a');
    if (matched == annotation.size() || annotation[matched] != character) return false;
    ++matched;
  }
  return matched == annotation.size();
}

// 按档位得到这一行用来显示的候选：只去掉纠错原始拼写和纠错标记，身份、上屏文字和其余注释原样保留，选词仍按候选身份。
inline nlohmann::json candidate_for_correction_display(const nlohmann::json &candidate,
                                                       const nlohmann::json &view,
                                                       CandidateCorrectionDisplay display) {
  if (display == CandidateCorrectionDisplay::Full || !candidate.is_object() ||
      !candidate.value("corrected", false))
    return candidate;
  auto row = candidate;
  const auto annotation = candidate.find("annotation");
  if (annotation != candidate.end() && annotation->is_string() &&
      !annotation->get_ref<const std::string &>().empty() && view.is_object()) {
    const auto &text = annotation->get_ref<const std::string &>();
    for (const char *key : {"editing_text", "preedit"}) {
      const auto spelling = view.find(key);
      if (spelling != view.end() && spelling->is_string() &&
          correction_annotation_matches(text, spelling->get_ref<const std::string &>())) {
        row["annotation"] = "";
        break;
      }
    }
  }
  if (display == CandidateCorrectionDisplay::Hidden) row["corrected"] = false;
  return row;
}

}  // namespace msime::linux_host
