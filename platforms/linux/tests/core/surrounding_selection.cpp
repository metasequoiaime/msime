#include "../../src/core/SurroundingSelection.h"
#include "../../src/settings/AddWordLauncher.h"
#include "../../src/settings/AddWordModel.h"

#include <cstdio>
#include <stdexcept>
#include <string>
#include <vector>

namespace {
void require(bool ok, const char *message) {
  if (!ok) throw std::runtime_error(message);
}

using msime::linux_host::SurroundingOffsetUnit;
using msime::linux_host::surrounding_selection;

bool selects(const std::string &text, unsigned cursor, unsigned anchor, SurroundingOffsetUnit unit,
             const std::string &expected) {
  const auto result = surrounding_selection(text, cursor, anchor, unit);
  return result && *result == expected;
}
}  // namespace

int main() {
  try {
    const auto cp = SurroundingOffsetUnit::CodePoint;
    const auto u16 = SurroundingOffsetUnit::Utf16;
    // 合成的样例文字：ASCII、汉字（三字节）与 BMP 外的表情（四字节、两个 UTF-16 码元）混排。
    require(selects("hello world", 6, 11, cp, "world"), "ASCII selection by code points");
    require(selects("hello world", 11, 6, cp, "world"), "anchor before cursor selects the same range");
    require(selects("甲乙丙丁", 1, 3, cp, "乙丙"), "multibyte selection by code points");
    require(selects("甲乙丙丁", 3, 1, cp, "乙丙"), "reversed multibyte selection");
    require(selects("甲乙丙丁", 0, 4, cp, "甲乙丙丁"), "whole document selection");
    require(selects("a😀b水杉", 1, 3, cp, "😀b"), "astral character counts as one code point");
    require(selects("a😀b水杉", 1, 4, u16, "😀b"), "astral character counts as two UTF-16 units");
    require(selects("a😀b水杉", 6, 4, u16, "水杉"), "UTF-16 offsets after an astral character");
    require(!surrounding_selection("a😀b", 2, 4, u16), "offset inside a surrogate pair is unusable");
    // GTK3 客户端没有锚点，光标等于锚点不能证明没有选区，交给窗口读 PRIMARY。
    require(!surrounding_selection("甲乙丙", 2, 2, cp), "collapsed selection leaves the selection to PRIMARY");
    require(!surrounding_selection("甲乙丙", 3, 3, cp), "collapsed selection at the end leaves it to PRIMARY");
    require(!surrounding_selection("甲乙丙", 1, 4, cp), "anchor beyond the text is unusable");
    require(!surrounding_selection("甲乙丙", 9, 9, cp), "cursor beyond the text is unusable");
    require(!surrounding_selection("a😀", 1, 4, u16), "UTF-16 offset beyond the text is unusable");
    require(!surrounding_selection("", 0, 0, cp), "empty document gives no usable selection");
    require(!surrounding_selection(std::string("a\xff" "b", 3), 0, 3, cp), "invalid UTF-8 is unusable");
    require(!surrounding_selection(std::string("a\xe7\x94", 3), 0, 1, cp), "truncated UTF-8 is unusable");
    require(!surrounding_selection(std::string("\xed\xa0\x80", 3), 0, 1, cp), "encoded surrogate is unusable");

    require(msime::linux_host::selection_argument("词") == "词", "short selection is passed unchanged");
    require(msime::linux_host::selection_argument(std::string(msime::linux_host::kSelectionTextLimit + 1, 'a')).empty(),
            "oversized selection is passed as empty");

    // 选区经环境变量传给窗口：继承来的同名变量一律换掉，没有选区时不设置（窗口改读 PRIMARY），超长选区设成空值。
    std::string path = "PATH=/usr/bin", stale = "MSIME_ADD_WORD_TEXT=旧的", similar = "MSIME_ADD_WORD_TEXTS=x";
    char *inherited[] = {path.data(), stale.data(), similar.data(), nullptr};
    using msime::linux_host::add_word_environment;
    require(add_word_environment(inherited, std::nullopt) == std::vector<std::string>{path, similar},
            "unavailable selection leaves the variable unset");
    require(add_word_environment(inherited, std::string("乙丙")) ==
                std::vector<std::string>{path, similar, "MSIME_ADD_WORD_TEXT=乙丙"},
            "selection replaces the inherited variable");
    require(add_word_environment(nullptr, std::string(msime::linux_host::kSelectionTextLimit + 1, 'a')) ==
                std::vector<std::string>{"MSIME_ADD_WORD_TEXT="},
            "oversized selection is passed as empty");

    require(msime::add_word::kind_index("wubi98") == 2, "kind index follows the dropdown order");
    require(msime::add_word::kind_index("unknown") == 0, "unknown kind falls back to pinyin");
    require(msime::add_word::kind_index("cantonese") == 5, "cantonese scheme words go to the cantonese dictionary");
    require(std::string(msime::add_word::error_message("dictionary_invalid_entry", "cantonese")).find("粤拼") !=
                std::string::npos,
            "invalid cantonese code message explains jyutping");
    require(std::string(msime::add_word::error_message("dictionary_invalid_entry", "wubi")).find("五笔") == 0,
            "invalid code message follows the kind");
    require(std::string(msime::add_word::error_message("unexpected", "pinyin")) == "添加失败，请重试。",
            "unknown error has a generic message");
  } catch (const std::exception &error) {
    return (std::fprintf(stderr, "%s\n", error.what()), 1);
  }
  return 0;
}
