#pragma once

#include <nlohmann/json.hpp>
#include <string>
#include <utility>

namespace msime::windows {

// 与设置页共用账号目录里的设备身份；偏好目录只决定同步方式和修订。
inline nlohmann::json cloud_clipboard_request(const std::string &preferences, const std::string &account,
                                              nlohmann::json action, const nlohmann::json &binding) {
  nlohmann::json request{{"directory", account}, {"preferences_directory", preferences}};
  if (binding.at("source") == "relay")
    request["expected_revision"] = binding.at("revision");
  else
    action["expected_login"] = binding.at("login");
  request["action"] = std::move(action);
  return request;
}

} // namespace msime::windows
