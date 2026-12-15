#pragma once

#include "../../../common/HostApiString.h"
#include <atomic>
#include <filesystem>
#include <nlohmann/json.hpp>

namespace msime::windows {

// 仅由生产 Server 持有。线程、账号状态和同步轮次由共享层管理。
class AccountDictionarySyncWorker {
public:
  AccountDictionarySyncWorker() = default;
  AccountDictionarySyncWorker(const AccountDictionarySyncWorker &) = delete;
  AccountDictionarySyncWorker &operator=(const AccountDictionarySyncWorker &) = delete;
  ~AccountDictionarySyncWorker() { stop(); }

  void start(const std::filesystem::path &account, const nlohmann::json &options) noexcept {
    if (account.empty() || started_)
      return;
    try {
      account_ = account.u8string();
      started_ = call("windows_dictionary_start", options);
    } catch (...) {
      started_ = false;
    }
  }

  void note_dictionary_change() const noexcept {
    if (!started_)
      return;
    try {
      request({{"operation", "mark_dirty"}, {"section", "dictionary"}});
    } catch (...) {
    }
  }

  void stop() noexcept {
    if (!started_)
      return;
    try {
      call("windows_dictionary_stop");
    } catch (...) {
    }
    started_ = false;
  }

private:
  bool call(const char *operation, const nlohmann::json &options = {}) const {
    return request({{"operation", operation}}, options);
  }

  bool request(const nlohmann::json &action, const nlohmann::json &options = {}) const {
    nlohmann::json payload{
        {"directory", account_}, {"state_directory", account_}, {"action", action}};
    if (options.is_object() && options.contains("preferences_directory")) {
      payload["preferences_directory"] = options["preferences_directory"];
      payload["options"] = options;
    }
    const auto body = payload.dump();
    const auto response = host_api::own_string(msime_client_cloud_sync(
        reinterpret_cast<const uint8_t *>(body.data()), body.size()));
    if (!response)
      return false;
    const auto envelope = nlohmann::json::parse(response.get(), nullptr, false);
    return envelope.is_object() && envelope.value("ok", false);
  }

  std::string account_;
  std::atomic_bool started_{false};
};

} // namespace msime::windows
