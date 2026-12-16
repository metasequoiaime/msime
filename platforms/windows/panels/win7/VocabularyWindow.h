#pragma once

#include "../../settings/win7/SettingsWindow.h"

namespace msime::windows::win7 {
enum VocabularyPanelControl { vocabulary_panel_body = 500, vocabulary_panel_notice };
class VocabularyWindow final {
public:
  using FilePicker = msime::settings::win7::SettingsWindow::FilePicker;
  using Confirmation = msime::settings::win7::SettingsWindow::Confirmation;
  using Speak = std::function<std::optional<std::wstring>(const std::string&)>;
  enum class Surface { Management, Review };
  enum class OpenResult { Created, Reused, Failed };
  explicit VocabularyWindow(Surface surface, FilePicker file_picker = {},
                            Confirmation confirmation = {}, Speak speak = {});
  ~VocabularyWindow();
  VocabularyWindow(const VocabularyWindow&) = delete;
  VocabularyWindow& operator=(const VocabularyWindow&) = delete;
  OpenResult create(HINSTANCE instance);
  int run(int show);
  HWND handle() const;
private:
  struct State;
  std::unique_ptr<State> state_;
};
} // namespace msime::windows::win7
