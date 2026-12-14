#include "candidate/InputModeHudTarget.h"
#include <iostream>
#include <stdexcept>

using namespace msime::windows;

namespace {
void require(bool accepted, const char *message) {
  if (!accepted)
    throw std::runtime_error(message);
}

void check_window(const wchar_t *window_class, bool without_anchor) {
  WNDCLASSW type{};
  type.lpfnWndProc = DefWindowProcW;
  type.hInstance = GetModuleHandleW(nullptr);
  type.lpszClassName = window_class;
  require(RegisterClassW(&type) != 0, "Could not register synthetic window class");
  const HWND window = CreateWindowExW(0, type.lpszClassName, L"Synthetic input window",
                                      WS_POPUP, 10, 10, 200, 120, nullptr, nullptr,
                                      type.hInstance, nullptr);
  require(window != nullptr, "Could not create synthetic window");
  const bool fallback = input_language_hud_target(window, false);
  const bool anchored = input_language_hud_target(window, true);
  DestroyWindow(window);
  UnregisterClassW(type.lpszClassName, type.hInstance);
  require(fallback == without_anchor, "Unexpected input language HUD fallback");
  require(anchored, "An anchored language switch was suppressed");
}
} // namespace

int main() {
  try {
    require(!input_language_hud_target(GetDesktopWindow(), false),
            "Desktop accepted a fallback language HUD");
    check_window(L"CabinetWClass", false);
    check_window(L"ExploreWClass", false);
    check_window(L"MSIME.Test.InputLanguageHud", true);
  } catch (const std::exception &error) {
    std::cerr << error.what() << '\n';
    return 1;
  }
  return 0;
}
