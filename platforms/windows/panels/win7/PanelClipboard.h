#pragma once

#include <windows.h>
#include <algorithm>
#include <string_view>

namespace msime::windows::win7 {
inline bool copy_panel_text(HWND owner, std::wstring_view text) {
  const auto memory = GlobalAlloc(GMEM_MOVEABLE, (text.size() + 1) * sizeof(wchar_t));
  if (!memory) return false;
  const auto bytes = static_cast<wchar_t*>(GlobalLock(memory));
  if (!bytes) { GlobalFree(memory); return false; }
  std::copy(text.begin(), text.end(), bytes); bytes[text.size()] = L'\0'; GlobalUnlock(memory);
  if (!OpenClipboard(owner)) { GlobalFree(memory); return false; }
  const bool copied = EmptyClipboard() && SetClipboardData(CF_UNICODETEXT, memory); CloseClipboard();
  if (!copied) GlobalFree(memory);
  return copied;
}
} // namespace msime::windows::win7
