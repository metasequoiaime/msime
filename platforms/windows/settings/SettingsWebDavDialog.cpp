#include "SettingsWebDavDialog.h"
#include "SettingsWebDavPageModel.h"
#include "../../common/HostApiString.h"
#include "msime_client.h"

#include <memory>
#include <optional>
#include <stdexcept>
#include <utility>
#include <winrt/Microsoft.UI.Dispatching.h>
#include <winrt/Microsoft.UI.Xaml.Automation.h>
#include <winrt/Microsoft.UI.Xaml.Automation.Peers.h>
#include <winrt/Microsoft.UI.Xaml.Controls.Primitives.h>
#include <winrt/Microsoft.UI.Xaml.h>
#include <winrt/Windows.Foundation.Collections.h>
#include <winrt/Windows.Foundation.h>
#include <winrt/Windows.UI.Text.h>

namespace msime::settings {
namespace {
using namespace winrt;
using namespace winrt::Microsoft::UI::Xaml;
using namespace winrt::Microsoft::UI::Xaml::Controls;
using winrt::Microsoft::UI::Dispatching::DispatcherQueue;
using Automation::AutomationProperties;
using webdav::Json;

class SyncError final : public std::runtime_error {
public:
  using std::runtime_error::runtime_error;
};

Json call(const Json &request) {
  const auto bytes = request.dump();
  auto response = msime::host_api::own_string(msime_client_settings_sync(
      reinterpret_cast<const uint8_t *>(bytes.data()), bytes.size()));
  if (!response)
    throw SyncError("invalid_response");
  const auto envelope = Json::parse(response.get());
  if (!envelope.at("ok").get<bool>())
    throw SyncError(envelope.at("error").get<std::string>());
  return envelope.at("value");
}

TextBlock label(std::wstring_view value = {}) {
  TextBlock text;
  text.Text(hstring(value));
  text.TextWrapping(TextWrapping::Wrap);
  return text;
}

Button button(std::wstring_view title, std::wstring_view id) {
  Button control;
  control.Content(box_value(hstring(title)));
  AutomationProperties::SetAutomationId(control, hstring(id));
  return control;
}

StackPanel actions() {
  StackPanel panel;
  panel.Orientation(Orientation::Horizontal);
  panel.Spacing(8);
  return panel;
}

StackPanel heading(std::wstring_view title, std::wstring_view help, std::wstring_view id) {
  auto row = actions();
  auto text = label(title);
  text.FontSize(16);
  text.FontWeight(Windows::UI::Text::FontWeight{600});
  text.VerticalAlignment(VerticalAlignment::Center);
  auto info = button(L"?", id);
  ToolTipService::SetToolTip(info, box_value(hstring(std::wstring(help))));
  AutomationProperties::SetHelpText(info, hstring(std::wstring(help)));
  AutomationProperties::SetName(info, hstring(std::wstring(title) + L"说明"));
  Flyout flyout;
  auto note = label(help);
  note.MaxWidth(280);
  flyout.Content(note);
  info.Flyout(flyout);
  row.Children().Append(text);
  row.Children().Append(info);
  return row;
}

struct Result {
  std::optional<webdav::Configuration> configuration;
  Json device;
  Json schedule;
  std::optional<std::vector<webdav::Device>> devices;
  std::wstring notice;
  std::string error;
  bool reload = false;
  bool reset_form = false;
};

class Page final : public std::enable_shared_from_this<Page> {
public:
  Page(std::string directory, std::function<void()> reload_preferences)
      : directory_(std::move(directory)), reload_preferences_(std::move(reload_preferences)),
        save_(button(L"保存连接", L"settings-webdav-save")), stop_(button(L"停止同步…", L"settings-webdav-stop")),
        register_(button(L"登记此设备", L"settings-webdav-register")),
        refresh_(button(L"刷新设备", L"settings-webdav-refresh")),
        sync_(button(L"立即同步", L"settings-webdav-sync")), retry_(button(L"重试", L"settings-webdav-retry")) {}

  void build(const ContentDialog &dialog) {
    auto weak = weak_from_this();
    StackPanel content;
    content.Spacing(10);
    content.Children().Append(heading(L"连接", L"使用网盘提供的 WebDAV 地址。应用密码只保存在本机。", L"settings-webdav-help-connection"));
    url_.Header(box_value(L"服务器地址"));
    url_.PlaceholderText(L"https://dav.example.test/dav");
    username_.Header(box_value(L"账号"));
    password_.Header(box_value(L"应用密码"));
    AutomationProperties::SetAutomationId(url_, L"settings-webdav-url");
    AutomationProperties::SetAutomationId(username_, L"settings-webdav-username");
    AutomationProperties::SetAutomationId(password_, L"settings-webdav-password");
    auto changed = [weak](auto const &, auto const &) {
      if (auto self = weak.lock(); self && !self->updating_fields_)
        self->update_save();
    };
    url_.TextChanged(changed);
    username_.TextChanged(changed);
    password_.PasswordChanged(changed);
    content.Children().Append(url_);
    content.Children().Append(username_);
    content.Children().Append(password_);
    auto connection_actions = actions();
    connection_actions.Children().Append(save_);
    connection_actions.Children().Append(stop_);
    connection_actions.Children().Append(retry_);
    content.Children().Append(connection_actions);
    content.Children().Append(confirmation_);
    auto device_heading = heading(L"设备", L"核对另一台设备上显示的核对码，再允许它加入。", L"settings-webdav-help-devices");
    device_section_.Spacing(8);
    device_section_.Children().Append(device_heading);
    device_status_.TextWrapping(TextWrapping::Wrap);
    AutomationProperties::SetAutomationId(device_status_, L"settings-webdav-device-status");
    device_section_.Children().Append(device_status_);
    auto device_actions = actions();
    device_actions.Children().Append(register_);
    device_actions.Children().Append(refresh_);
    device_section_.Children().Append(device_actions);
    devices_view_.Spacing(8);
    device_section_.Children().Append(devices_view_);
    content.Children().Append(device_section_);
    sync_section_.Spacing(8);
    sync_section_.Children().Append(heading(L"同步", L"输入法正在运行时会在后台同步共享设置和可移植主题。", L"settings-webdav-help-sync"));
    sync_status_.TextWrapping(TextWrapping::Wrap);
    AutomationProperties::SetAutomationId(sync_status_, L"settings-webdav-sync-status");
    sync_section_.Children().Append(sync_status_);
    sync_section_.Children().Append(sync_);
    content.Children().Append(sync_section_);
    notice_.TextWrapping(TextWrapping::Wrap);
    AutomationProperties::SetAutomationId(notice_, L"settings-webdav-notice");
    AutomationProperties::SetLiveSetting(notice_, Automation::Peers::AutomationLiveSetting::Polite);
    content.Children().Append(notice_);

    save_.Click([weak](auto const &, auto const &) { if (auto self = weak.lock()) self->save(false); });
    stop_.Click([weak](auto const &, auto const &) {
      if (auto self = weak.lock()) self->ask(L"停止后此设备不再同步，网盘上的设置保留。", L"确认停止",
                                             [weak] { if (auto page = weak.lock()) page->save(true); });
    });
    register_.Click([weak](auto const &, auto const &) {
      if (auto self = weak.lock()) self->device_request(webdav::devices_request(self->directory_, true));
    });
    refresh_.Click([weak](auto const &, auto const &) {
      if (auto self = weak.lock()) self->refresh_devices();
    });
    sync_.Click([weak](auto const &, auto const &) { if (auto self = weak.lock()) self->sync_now(); });
    retry_.Click([weak](auto const &, auto const &) { if (auto self = weak.lock()) self->load(); });

    ScrollViewer scroll;
    scroll.MaxHeight(470);
    scroll.HorizontalScrollMode(ScrollMode::Disabled);
    scroll.VerticalScrollBarVisibility(ScrollBarVisibility::Auto);
    scroll.Content(content);
    dialog.Content(scroll);
    auto self = shared_from_this();
    dialog.Opened([self](auto const &, auto const &) { self->load(); });
    dialog.Closed([self](auto const &, auto const &) { self->active_ = false; });
    update_controls();
  }

private:
  static void read_status(const std::string &directory, Result &result) {
    result.device = call(webdav::request(directory, {{"operation", "status"}}));
    result.schedule = call(webdav::request(directory, {{"operation", "schedule_status"}}));
  }

  void load() {
    work([directory = directory_](Result &result) {
      result.configuration = webdav::Configuration::read(call(webdav::request(directory, {{"operation", "configuration"}})));
      result.reset_form = true;
      if (result.configuration->configured)
        read_status(directory, result);
    });
  }

  webdav::Connection draft() const {
    return {to_string(url_.Text()), to_string(username_.Text()), to_string(password_.Password())};
  }

  void save(bool stop) {
    const auto connection = stop ? webdav::Connection{} : draft();
    if (!saved_ || (!stop && !connection.can_save(*saved_)))
      return;
    auto body = webdav::configure(directory_, *saved_, connection);
    work([directory = directory_, body = std::move(body), stop](Result &result) {
      result.configuration = webdav::Configuration::read(call(body));
      result.reset_form = true;
      result.reload = true;
      result.devices.emplace();
      result.notice = stop ? L"已停止同步。" : L"连接已保存。";
      if (result.configuration->configured)
        read_status(directory, result);
    });
  }

  void refresh_devices() {
    if (registered(device_)) {
      device_request(webdav::devices_request(directory_, false));
      return;
    }
    work([directory = directory_](Result &result) { read_status(directory, result); });
  }

  void device_request(Json body) {
    work([directory = directory_, body = std::move(body)](Result &result) {
      result.devices = webdav::pending_devices(call(body));
      read_status(directory, result);
    });
  }

  void sync_now() {
    work([directory = directory_](Result &result) {
      result.reload = true;
      const auto value = call(webdav::request(directory, {{"operation", "scheduled"}, {"trigger", "manual"}}));
      result.schedule = value.at("status");
      const auto &report = value.at("report");
      if (report.is_null()) {
        result.notice = L"本次同步尚未执行。";
      } else if (report.contains("Err")) {
        const auto &error = report.at("Err");
        const auto &previous = result.schedule.at("last_error");
        // 避免 `json != json` 与 `using namespace winrt` 引入的 guid 比较重载竞争，导致 MSVC 检查不完整的 _GUID。
        if (!(error.is_string() && previous.is_string() &&
              error.get<std::string>() == previous.get<std::string>()))
          result.error = error.get<std::string>();
      } else if (!report.at("Ok").at("conflicts").empty()) {
        result.notice = webdav::error_message("settings_conflict");
      }
      result.device = call(webdav::request(directory, {{"operation", "status"}}));
    });
  }

  fire_and_forget work(std::function<void(Result &)> operation) {
    if (!active_ || busy_)
      co_return;
    busy_ = true;
    confirmation_.Children().Clear();
    notice_.Text(L"正在处理…");
    update_controls();
    auto self = shared_from_this();
    auto queue = DispatcherQueue::GetForCurrentThread();
    co_await resume_background();
    Result result;
    try {
      operation(result);
    } catch (const SyncError &error) {
      result.error = error.what();
      if (result.error == "conflict") {
        try {
          result.configuration = webdav::Configuration::read(call(webdav::request(directory_, {{"operation", "configuration"}})));
          if (result.configuration->configured)
            read_status(directory_, result);
        } catch (...) {
        }
      }
    } catch (...) {
      result.error = "invalid_response";
    }
    queue.TryEnqueue([self, result = std::move(result)] {
      try {
        self->finish(result);
      } catch (...) {
        self->busy_ = false;
        if (self->active_) {
          self->notice_.Text(hstring(std::wstring(webdav::error_message("invalid_response"))));
          self->notice_.Visibility(Visibility::Visible);
        }
      }
    });
  }

  void finish(const Result &result) {
    if (result.reload)
      reload_preferences_();
    if (!active_)
      return;
    if (result.configuration) {
      const auto &configuration = *result.configuration;
      if (!saved_ || configuration.url != saved_->url || configuration.username != saved_->username || !configuration.configured) {
        device_ = nullptr;
        schedule_ = nullptr;
        devices_.clear();
      }
      saved_ = configuration;
      if (result.reset_form) {
        updating_fields_ = true;
        url_.Text(to_hstring(saved_->url));
        username_.Text(to_hstring(saved_->username));
        password_.Password(L"");
        updating_fields_ = false;
      }
    }
    if (!result.device.is_null())
      device_ = result.device;
    if (!result.schedule.is_null())
      schedule_ = result.schedule;
    if (result.devices)
      devices_ = *result.devices;
    busy_ = false;
    notice_.Text(result.error.empty() ? hstring(result.notice) : hstring(std::wstring(webdav::error_message(result.error))));
    update_controls();
  }

  void update_save() {
    const auto connection = draft();
    save_.IsEnabled(!busy_ && saved_ && connection.can_save(*saved_));
    const bool keep = saved_ && connection.keeps_password(*saved_);
    password_.PlaceholderText(keep ? L"留空沿用已存密码" : L"输入应用密码");
  }

  static bool registered(const Json &device) {
    return device.is_object() && device.contains("device_id") && device["device_id"].is_string();
  }

  static std::wstring status(const Json &schedule) {
    if (!schedule.is_object()) return L"同步状态尚未读取";
    if (const auto &code = schedule.at("last_error"); code.is_string())
      return std::wstring(webdav::error_message(code.get<std::string>()));
    if (!schedule.at("budget_wait_until").is_null()) return L"等待网盘请求额度恢复";
    if (schedule.at("pending_changes").get<bool>()) return L"有待同步的改动";
    return schedule.at("last_success_ms").is_null() ? L"尚未同步" : L"已同步";
  }

  void update_controls() {
    const bool editable = !busy_ && saved_.has_value();
    url_.IsEnabled(editable);
    username_.IsEnabled(editable);
    password_.IsEnabled(editable);
    update_save();
    const bool configured = saved_ && saved_->configured;
    retry_.Visibility(saved_ ? Visibility::Collapsed : Visibility::Visible);
    retry_.IsEnabled(!busy_);
    stop_.Visibility(configured ? Visibility::Visible : Visibility::Collapsed);
    stop_.IsEnabled(!busy_);
    device_section_.Visibility(configured ? Visibility::Visible : Visibility::Collapsed);
    sync_section_.Visibility(configured ? Visibility::Visible : Visibility::Collapsed);
    const bool has_device = registered(device_);
    const bool approved = has_device && device_.value("approved", false);
    register_.Visibility(has_device ? Visibility::Collapsed : Visibility::Visible);
    refresh_.Visibility(has_device || (configured && !device_.is_object()) ? Visibility::Visible : Visibility::Collapsed);
    register_.IsEnabled(configured && !busy_ && device_.is_object());
    refresh_.IsEnabled(configured && !busy_);
    sync_.IsEnabled(configured && approved && !busy_);
    if (!has_device) {
      device_status_.Text(device_.is_object() ? L"尚未登记此设备" : L"设备状态尚未读取");
    } else {
      auto text = approved ? std::wstring(L"此设备已获准") : std::wstring(L"等待其他设备批准");
      if (device_.at("code").is_string())
        text += L" · 核对码 " + std::wstring(to_hstring(device_.at("code").get<std::string>()));
      device_status_.Text(hstring(text));
    }
    sync_status_.Text(hstring(status(schedule_)));
    notice_.Visibility(notice_.Text().empty() ? Visibility::Collapsed : Visibility::Visible);
    show_devices(approved);
  }

  void ask(std::wstring message, std::wstring_view verb, std::function<void()> confirm) {
    if (busy_)
      return;
    confirmation_.Children().Clear();
    confirmation_.Spacing(6);
    confirmation_.Children().Append(label(message));
    auto row = actions();
    auto yes = button(verb, L"settings-webdav-confirm");
    auto no = button(L"取消", L"settings-webdav-cancel");
    yes.Click([confirm = std::move(confirm)](auto const &, auto const &) { confirm(); });
    no.Click([weak = weak_from_this()](auto const &, auto const &) {
      if (auto self = weak.lock()) self->confirmation_.Children().Clear();
    });
    row.Children().Append(yes);
    row.Children().Append(no);
    confirmation_.Children().Append(row);
    yes.StartBringIntoView();
    yes.Focus(FocusState::Programmatic);
  }

  void decide(const webdav::Device &device, bool allow) {
    const auto message = (allow ? L"确认允许设备「" : L"确认拒绝设备「") +
        std::wstring(to_hstring(device.name)) + L"」，核对码 " + std::wstring(to_hstring(device.code)) + L"。";
    ask(message, allow ? L"已核对，允许" : L"确认拒绝", [weak = weak_from_this(), id = device.id, allow] {
      if (auto self = weak.lock()) {
        self->device_request(webdav::request(self->directory_, {{"operation", allow ? "approve" : "reject"},
                                                               {"device_id", id}}));
      }
    });
  }

  void show_devices(bool approved) {
    devices_view_.Children().Clear();
    if (!approved)
      return;
    for (const auto &device : devices_) {
      auto name = std::wstring(to_hstring(device.name)) + L" · 核对码 " + std::wstring(to_hstring(device.code));
      devices_view_.Children().Append(label(name));
      auto row = actions();
      for (const bool allow : {true, false}) {
        auto control = button(allow ? L"允许…" : L"拒绝…", allow ? L"settings-webdav-approve" : L"settings-webdav-reject");
        AutomationProperties::SetName(control, hstring((allow ? L"允许 " : L"拒绝 ") + name));
        control.IsEnabled(!busy_);
        control.Click([weak = weak_from_this(), device, allow](auto const &, auto const &) {
          if (auto self = weak.lock()) self->decide(device, allow);
        });
        row.Children().Append(control);
      }
      devices_view_.Children().Append(row);
    }
  }

  std::string directory_;
  std::function<void()> reload_preferences_;
  std::optional<webdav::Configuration> saved_;
  Json device_;
  Json schedule_;
  std::vector<webdav::Device> devices_;
  bool active_ = true;
  bool busy_ = false;
  bool updating_fields_ = false;
  TextBox url_, username_;
  PasswordBox password_;
  TextBlock device_status_, sync_status_, notice_;
  StackPanel confirmation_, device_section_, sync_section_, devices_view_;
  Button save_, stop_, register_, refresh_, sync_, retry_;
};
} // 命名空间

void populate_settings_webdav_dialog(const ContentDialog &dialog, std::string directory,
                                     std::function<void()> reload_preferences) {
  auto page = std::make_shared<Page>(std::move(directory), std::move(reload_preferences));
  page->build(dialog);
}
} // 命名空间 msime::settings
