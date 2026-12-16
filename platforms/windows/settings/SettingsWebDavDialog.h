#pragma once

#include <functional>
#include <string>
#include <winrt/Microsoft.UI.Xaml.Controls.h>

namespace msime::settings {
void populate_settings_webdav_dialog(const winrt::Microsoft::UI::Xaml::Controls::ContentDialog &dialog,
                                     std::string directory, std::function<void()> reload_preferences);
}
