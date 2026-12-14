#pragma once

#include "FullscreenForeground.h"

namespace msime::windows {
// 桌面和资源管理器的文件列表没有文字输入点时，单按 Shift 不在屏幕中央弹提示。
inline bool input_language_hud_target(HWND foreground, bool has_text_anchor) {
  if (!foreground || has_text_anchor)
    return true;

  HWND root = GetAncestor(foreground, GA_ROOT);
  if (!root)
    root = foreground;
  wchar_t klass[64]{};
  GetClassNameW(root, klass, 64);
  if (!is_shell_desktop_window(root, klass) && lstrcmpiW(klass, L"CabinetWClass") &&
      lstrcmpiW(klass, L"ExploreWClass"))
    return true;

  GUITHREADINFO info{};
  info.cbSize = sizeof(info);
  if (!GetGUIThreadInfo(GetWindowThreadProcessId(root, nullptr), &info))
    return false;
  if (info.hwndCaret && GetAncestor(info.hwndCaret, GA_ROOT) == root)
    return true;

  // 文件重命名与地址输入有时还未产生系统光标，此时由同一窗口的编辑控件确认。
  wchar_t focus_class[64]{};
  return info.hwndFocus && GetAncestor(info.hwndFocus, GA_ROOT) == root &&
         GetClassNameW(info.hwndFocus, focus_class, 64) && !lstrcmpiW(focus_class, L"Edit");
}
} // namespace msime::windows
