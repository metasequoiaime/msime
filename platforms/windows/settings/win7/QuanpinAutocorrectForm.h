#pragma once

#include "PreferencesStore.h"
#include "SettingsWindow.h"
#include "../QuanpinAutocorrectModel.h"
#include <array>
#include <functional>

namespace msime::settings::win7 {

class QuanpinAutocorrectForm {
public:
  using Row = std::function<HWND(const wchar_t*, const wchar_t*, DWORD, int, int, int)>;
  using Help = std::function<void(int, const wchar_t*, const wchar_t*)>;

  int create(const Row& add, const Help& help, int top) {
    add(L"STATIC", L"全拼纠错", SS_LEFT, -1, top, 28);
    top += 42;
    for (size_t index = 0; index < controls_.size(); ++index) {
      const auto& row = quanpin_autocorrect::rows[index];
      controls_[index] = add(L"BUTTON", row.title, WS_TABSTOP | BS_AUTOCHECKBOX | BS_NOTIFY,
          quanpin_autocorrect_first + static_cast<int>(index), top, 28);
      help(quanpin_autocorrect_help_first + static_cast<int>(index), row.title, row.help);
      top += 42;
    }
    return top + 18;
  }

  void refresh(const Json& preferences) {
    if (!controls_.front()) return;
    current_ = preferences.value("quanpin", Json::object());
    const auto view = query({{"quanpin", current_}});
    const bool readable = view.is_object() && view.contains("effective");
    for (size_t index = 0; index < controls_.size(); ++index) {
      const auto field = quanpin_autocorrect::rows[index].key;
      const bool checked = readable && view.at("effective").value(field, false);
      SendMessageW(controls_[index], BM_SETCHECK, checked ? BST_CHECKED : BST_UNCHECKED, 0);
    }
    readable_ = readable;
  }

  void enable(bool enabled) const {
    for (const auto control : controls_)
      if (control) EnableWindow(control, enabled && readable_);
  }

  std::optional<std::vector<Change>> command(WPARAM event) const {
    const int index = LOWORD(event) - quanpin_autocorrect_first;
    if (index < 0 || static_cast<size_t>(index) >= controls_.size()) return std::nullopt;
    const auto control = controls_[static_cast<size_t>(index)];
    if (HIWORD(event) != BN_CLICKED || !control || !IsWindowEnabled(control))
      return std::vector<Change>{};
    const auto key = quanpin_autocorrect::rows[static_cast<size_t>(index)].key;
    const auto enabled = SendMessageW(control, BM_GETCHECK, 0, 0) == BST_CHECKED;
    const auto view = query({{"quanpin", current_}, {"edit", {{"key", key}, {"enabled", enabled}}}});
    std::vector<Change> changes;
    if (view.is_object() && view.contains("patch"))
      for (const auto& field : view.at("patch").items())
        changes.push_back({{"quanpin", field.key()}, field.value()});
    if (changes.empty()) SendMessageW(control, BM_SETCHECK, enabled ? BST_UNCHECKED : BST_CHECKED, 0);
    return changes;
  }

private:
  static Json query(const Json& input) {
    auto raw = quanpin_autocorrect::request(input.dump());
    if (!raw) return nullptr;
    const auto response = Json::parse(raw.get(), nullptr, false);
    if (!response.is_object() || !response.value("ok", false)) return nullptr;
    return response.value("value", Json{});
  }

  std::array<HWND, quanpin_autocorrect::rows.size()> controls_{};
  Json current_ = Json::object();
  bool readable_ = false;
};

} // namespace msime::settings::win7
