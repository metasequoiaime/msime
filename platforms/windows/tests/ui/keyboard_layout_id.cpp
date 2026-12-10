#include "keyboard_layout_id.h"

#include <cstdlib>
#include <cstdio>

namespace {

void require(bool value, const char* reason) {
  if (!value) {
    std::fprintf(stderr, "%s\n", reason);
    std::abort();
  }
}

}

int main() {
  require(msime::windows_test::keyboard_layout_id(0x0804) == L"00000804",
          "简体中文 LANGID must become its eight-digit keyboard layout ID");
  require(msime::windows_test::keyboard_layout_id(0x0411) == L"00000411",
          "日语 LANGID must become its eight-digit keyboard layout ID");
  require(msime::windows_test::keyboard_layout_id(0x042A) == L"0000042A",
          "越南语 LANGID must become its eight-digit keyboard layout ID");
  require(msime::windows_test::keyboard_layout_id(0x0451) == L"00000451",
          "藏语 LANGID must become its eight-digit keyboard layout ID");
  return 0;
}
