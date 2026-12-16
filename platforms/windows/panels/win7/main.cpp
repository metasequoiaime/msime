#include "HandwritingWindow.h"
#include "PanelContext.h"
#include "../../../common/Telemetry.h"
#include <exception>
#include <cstdlib>
#include "ClipboardWindow.h"
#include "CloudClipboardWindow.h"
#include "VocabularyWindow.h"
#include "CloudDictionaryWindow.h"
#include "DictionarySyncWindow.h"
#include "EmojiWindow.h"
#include "KeyboardWindow.h"
#include "VoiceWindow.h"
#include "PanelRoutes.h"
#include "../../compat/WindowsDpi.h"
#include "../../common/CloudClipboardPanelLaunch.h"
#include "../../common/SurfaceRouteArgument.h"

namespace {
// 上报里区分两种产品的面板宿主：现代包的 msime-client-panels.exe 和 Win7 包的 msime-client-panels-win7.exe 是同一份源码（CMakeLists.txt 的 MSIME_PANELS_MODERN_WINDOWS）。
#if defined(MSIME_PANELS_MODERN_WINDOWS) && MSIME_PANELS_MODERN_WINDOWS
constexpr char panels_telemetry_component[] = "panels";
#else
constexpr char panels_telemetry_component[] = "panels-win7";
#endif
} // namespace

int WINAPI wWinMain(HINSTANCE instance, HINSTANCE, PWSTR, int show) {
  const auto requested = msime::windows::requested_surface_route(msime::windows::win7::default_panel_route);
  if (!requested) return 2;
  const auto& route = *requested;
  if (!msime::windows::win7::panel_route(route)) return 2;
  auto reporting_directory = msime::telemetry::default_directory();
  if (!reporting_directory.empty()) reporting_directory = reporting_directory.parent_path() / MSIME_EDITION_USER_DATA_DIRECTORY;
  msime::telemetry::install_crash_handlers();
  // 没有绝对偏好目录就读不到持续授权，此时不启动采集，免得落入旧协议的默认开启；带上包内版本，首次读取授权时不会把非 full 版本的偏好按 full 初始化。
  if (auto preferences = msime::windows::win7::panel_context().directory; preferences.is_absolute())
    msime::telemetry::begin({"windows", MSIME_WINDOWS_VERSION, reporting_directory, std::nullopt,
        std::move(preferences), panels_telemetry_component, true, MSIME_EDITION_ID});
  msime::telemetry::ConsentObserver reporting_observer;
  std::set_terminate([] { msime::telemetry::record_terminate(); std::abort(); });
  msime::telemetry::start_flushing();
  msime::windows::compat::process_context(DPI_AWARENESS_CONTEXT_SYSTEM_AWARE);
  if (route == "voice") {
#if defined(MSIME_PANELS_MODERN_WINDOWS) && MSIME_PANELS_MODERN_WINDOWS
    return msime::windows::win7::VoiceWindow::run_modern(instance, show);
#else
    msime::windows::win7::VoiceWindow window;
    if (!window.create(instance)) return 1;
    return window.run(show);
#endif
  }
  if (route == "keyboard") {
#if defined(MSIME_PANELS_MODERN_WINDOWS) && MSIME_PANELS_MODERN_WINDOWS
    return msime::windows::win7::KeyboardWindow::run_modern(instance, show);
#else
    msime::windows::win7::KeyboardWindow window;
    if (!window.create(instance)) return 1;
    return window.run(show);
#endif
  }
  if (route == "emoji") {
#if defined(MSIME_PANELS_MODERN_WINDOWS) && MSIME_PANELS_MODERN_WINDOWS
    return msime::windows::win7::EmojiWindow::run_modern(instance, show);
#else
    msime::windows::win7::EmojiWindow window;
    if (!window.create(instance)) return 1;
    return window.run(show);
#endif
  }
  if (route == "cloud-dictionary") {
    msime::windows::win7::CloudDictionaryWindow window;
    using Open = msime::windows::win7::CloudDictionaryWindow::OpenResult;
    const auto opened = window.create(instance);
    if (opened == Open::Reused) return 0;
    if (opened == Open::Failed) return 1;
    return window.run(show);
  }
  if (route == "dictionary-sync") {
    msime::windows::win7::DictionarySyncWindow window;
    if (!window.create(instance)) return 1;
    return window.run(show);
  }
  if (route == "vocabulary") {
    using Window = msime::windows::win7::VocabularyWindow;
#if defined(MSIME_PANELS_MODERN_WINDOWS) && MSIME_PANELS_MODERN_WINDOWS
    Window window(Window::Surface::Review);
#else
    Window window(Window::Surface::Management);
#endif
    const auto opened = window.create(instance);
    if (opened == Window::OpenResult::Reused) return 0;
    if (opened == Window::OpenResult::Failed) return 1;
    return window.run(show);
  }
  if (route == msime::windows::cloud_clipboard_panel_route) {
    msime::windows::win7::CloudClipboardWindow window;
    if (!window.create(instance)) return 1;
    return window.run(show);
  }
  if (route == "clipboard") {
    using Window = msime::windows::win7::ClipboardWindow;
#if defined(MSIME_PANELS_MODERN_WINDOWS) && MSIME_PANELS_MODERN_WINDOWS
    Window window({}, {}, {}, Window::Surface::Modern);
#else
    Window window;
#endif
    if (!window.create(instance)) return 1;
    return window.run(show);
  }
#if defined(MSIME_PANELS_MODERN_WINDOWS) && MSIME_PANELS_MODERN_WINDOWS
  return msime::windows::win7::HandwritingWindow::run_modern(instance, show);
#else
  msime::windows::win7::HandwritingWindow window;
  if (!window.create(instance)) return 1;
  return window.run(show);
#endif
}
