#pragma once

#include <cstdint>
#include <string>

namespace msime::windows {

struct CandidateSelection {
  std::string text;
  uint8_t source = 0;
  bool expanded = false;
};

// 复制简繁转换、注释与徽标生效前的候选身份。
template <typename Candidate>
CandidateSelection candidate_selection(const Candidate &candidate) {
  return {candidate.at("text").template get<std::string>(), candidate.value("source", uint8_t{})};
}

} // namespace msime::windows
