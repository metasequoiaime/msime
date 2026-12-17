#include "../src/candidates/CandidateCorrectionDisplay.h"

#include <cassert>

int main() {
  namespace host = msime::linux_host;
  using Json = nlohmann::json;
  using Display = host::CandidateCorrectionDisplay;

  // 缺字段、类型不对或值不认得都按 full，老用户看到的候选不变。
  assert(host::candidate_correction_display(Json::object()) == Display::Full);
  assert(host::candidate_correction_display(Json{{"candidate_correction_display", nullptr}}) == Display::Full);
  assert(host::candidate_correction_display(Json{{"candidate_correction_display", 1}}) == Display::Full);
  assert(host::candidate_correction_display(Json{{"candidate_correction_display", "full"}}) == Display::Full);
  assert(host::candidate_correction_display(Json{{"candidate_correction_display", "other"}}) == Display::Full);
  assert(host::candidate_correction_display(Json{{"candidate_correction_display", "marker"}}) == Display::Marker);
  assert(host::candidate_correction_display(Json{{"candidate_correction_display", "hidden"}}) == Display::Hidden);
  assert(host::candidate_correction_display(Json::array()) == Display::Full);

  // 原始拼写按引擎的 fold_reading 比较：去掉隔音符，ASCII 大写转小写。
  assert(host::correction_annotation_matches("siton", "siton"));
  assert(host::correction_annotation_matches("siton", "si'ton"));
  assert(host::correction_annotation_matches("siton", "SiTon"));
  assert(!host::correction_annotation_matches("sito", "siton"));
  assert(!host::correction_annotation_matches("sitonx", "siton"));
  assert(!host::correction_annotation_matches("wqvb", "siton"));

  const Json view = {{"editing_text", "si'ton"}, {"preedit", "si ton"}};
  const Json corrected = {{"text", "丝通"},
                          {"annotation", "siton"},
                          {"corrected", true},
                          {"source", 0},
                          {"id", {{"session", 1}, {"generation", 2}, {"index", 0}}}};

  // full 原样返回。
  assert(host::candidate_for_correction_display(corrected, view, Display::Full) == corrected);

  // marker 只去掉原始拼写，保留星号。
  const auto marker = host::candidate_for_correction_display(corrected, view, Display::Marker);
  assert(marker.at("annotation") == "");
  assert(marker.at("corrected") == true);
  assert(marker.at("text") == corrected.at("text") && marker.at("id") == corrected.at("id") &&
         marker.at("source") == corrected.at("source"));

  // hidden 两样都去掉，身份和上屏文字不动。
  const auto hidden = host::candidate_for_correction_display(corrected, view, Display::Hidden);
  assert(hidden.at("annotation") == "");
  assert(hidden.at("corrected") == false);
  assert(hidden.at("text") == corrected.at("text") && hidden.at("id") == corrected.at("id"));

  // 和 preedit 对上也算原始拼写。
  const Json preedit_view = {{"editing_text", "xyz"}, {"preedit", "SITON"}};
  assert(host::candidate_for_correction_display(corrected, preedit_view, Display::Marker).at("annotation") == "");

  // 辅助码等别的注释保留；hidden 仍去掉星号。
  auto helpcode = corrected;
  helpcode["annotation"] = "wqvb";
  assert(host::candidate_for_correction_display(helpcode, view, Display::Marker) == helpcode);
  const auto helpcode_hidden = host::candidate_for_correction_display(helpcode, view, Display::Hidden);
  assert(helpcode_hidden.at("annotation") == "wqvb" && helpcode_hidden.at("corrected") == false);

  // 没有纠错的候选在任何档位都不变。
  auto plain = corrected;
  plain["corrected"] = false;
  assert(host::candidate_for_correction_display(plain, view, Display::Hidden) == plain);
  plain.erase("corrected");
  assert(host::candidate_for_correction_display(plain, view, Display::Hidden) == plain);

  // 视图缺字段或不是对象时不去掉注释，只按档位处理星号。
  const auto no_view = host::candidate_for_correction_display(corrected, Json(), Display::Hidden);
  assert(no_view.at("annotation") == "siton" && no_view.at("corrected") == false);
  return 0;
}
