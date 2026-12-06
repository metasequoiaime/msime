#pragma once

#include <string>

namespace msime::windows_test {

inline std::wstring keyboard_layout_id(unsigned short langid) {
  constexpr wchar_t digits[] = L"0123456789ABCDEF";
  wchar_t result[9]{};
  const auto value = static_cast<unsigned>(langid);
  for (unsigned index = 0; index < 8; ++index) {
    const auto shift = (7 - index) * 4;
    result[index] = digits[(value >> shift) & 0xF];
  }
  return result;
}

}
