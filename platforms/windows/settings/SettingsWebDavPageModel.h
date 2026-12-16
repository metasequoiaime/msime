#pragma once

#include <cstdint>
#include <nlohmann/json.hpp>
#include <string>
#include <string_view>
#include <utility>
#include <vector>

namespace msime::settings::webdav {
using Json = nlohmann::json;

struct Configuration {
  uint64_t revision;
  bool configured;
  std::string url;
  std::string username;
  bool password_saved;

  static Configuration read(const Json &value) {
    return {value.at("revision").get<uint64_t>(), value.at("configured").get<bool>(),
            value.at("url").get<std::string>(), value.at("username").get<std::string>(),
            value.at("password_saved").get<bool>()};
  }
};

struct Connection {
  std::string url;
  std::string username;
  std::string password;

  bool keeps_password(const Configuration &saved) const {
    return password.empty() && saved.password_saved && url == saved.url && username == saved.username;
  }

  bool can_save(const Configuration &saved) const {
    return !url.empty() && !username.empty() && (!password.empty() || keeps_password(saved));
  }
};

inline Json request(const std::string &directory, Json action) {
  return {{"preferences_directory", directory}, {"device_name", "Windows"}, {"action", std::move(action)}};
}

inline Json configure(const std::string &directory, const Configuration &saved, const Connection &draft) {
  auto body = request(directory, {{"operation", "configure"}, {"expected_revision", saved.revision},
                                  {"keep_password", draft.keeps_password(saved)}});
  body["config"] = {{"url", draft.url}, {"username", draft.username}, {"password", draft.password}};
  return body;
}

inline Json devices_request(const std::string &directory, bool register_device) {
  auto body = request(directory, {{"operation", "devices"}});
  if (register_device)
    body["create_identity"] = true;
  return body;
}

struct Device {
  std::string id;
  std::string name;
  std::string code;
};

inline std::vector<Device> pending_devices(const Json &value) {
  std::vector<Device> result;
  if (value.at("status") != "ready")
    return result;
  for (const auto &device : value.at("devices")) {
    if (!device.at("current").get<bool>() && !device.at("approved").get<bool>()) {
      result.push_back({device.at("device_id").get<std::string>(), device.at("name").get<std::string>(),
                        device.at("code").get<std::string>()});
    }
  }
  return result;
}

inline std::wstring_view error_message(std::string_view code) {
  if (code == "conflict") return L"本机设置已更新，请核对连接后再保存。";
  if (code == "settings_conflict" || code == "settings_sync_recovery_conflict")
    return L"本机与网盘的设置有冲突，已保留双方改动。";
  if (code == "settings_sync_not_configured") return L"请先保存 WebDAV 连接。";
  if (code == "clipboard_identity_missing") return L"请先登记此设备。";
  if (code == "clipboard_device_pending") return L"等待其他设备批准。";
  if (code == "invalid_settings_sync") return L"请检查 WebDAV 地址、账号和应用密码。";
  if (code == "relay_unauthorized") return L"网盘没有接受账号或应用密码。";
  if (code == "webdav_rate_limited") return L"网盘暂时限制了请求次数，请稍后重试。";
  if (code == "webdav_rollback") return L"网盘同步记录有缺失或回退，已暂停同步。";
  if (code == "settings_sync_log_full") return L"网盘设置同步日志已满。";
  return L"设置同步未完成，请检查连接或稍后重试。";
}
} // 命名空间 msime::settings::webdav
