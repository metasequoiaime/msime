#include "../../settings/SettingsWebDavPageModel.h"
#include <cassert>

using namespace msime::settings::webdav;

int main() {
  const std::string directory = "C:\\synthetic\\preferences";
  const uint64_t revision = 9007199254740993;
  const auto saved = Configuration::read({{"revision", revision}, {"configured", true},
      {"url", "https://dav.example.test/synthetic"}, {"username", "synthetic-user"}, {"password_saved", true}});
  const Connection unchanged{saved.url, saved.username, ""};
  assert(unchanged.can_save(saved));
  auto body = configure(directory, saved, unchanged);
  assert(body.at("preferences_directory") == directory);
  assert(body.at("action").at("expected_revision").get<uint64_t>() == revision);
  assert(body.at("action").at("keep_password") == true);
  assert(body.at("config").at("password") == "");
  for (const auto &changed : {Connection{"https://other.example.test", saved.username, ""},
                              Connection{saved.url, "different-user", ""}}) {
    assert(!changed.can_save(saved));
    assert(!changed.keeps_password(saved));
  }
  const Connection replacement{saved.url, saved.username, "new-synthetic-password"};
  assert(replacement.can_save(saved));
  assert(!replacement.keeps_password(saved));
  const auto stop = configure(directory, saved, {});
  assert(stop.at("action").at("keep_password") == false);
  assert(stop.at("config") == Json({{"url", ""}, {"username", ""}, {"password", ""}}));
  assert(!devices_request(directory, false).contains("create_identity"));
  assert(devices_request(directory, true).at("create_identity") == true);
  assert(!request(directory, {{"operation", "scheduled"}, {"trigger", "manual"}}).contains("create_identity"));

  const Json roster = Json::array({
      {{"device_id", "current"}, {"name", "当前设备"}, {"code", "1111"}, {"current", true}, {"approved", true}},
      {{"device_id", "allowed"}, {"name", "已批准"}, {"code", "2222"}, {"current", false}, {"approved", true}},
      {{"device_id", "pending"}, {"name", "新设备"}, {"code", "3333"}, {"current", false}, {"approved", false}},
  });
  const auto pending = pending_devices({{"status", "ready"}, {"devices", roster}});
  assert(pending.size() == 1 && pending.front().id == "pending");
  assert(pending.front().name == "新设备" && pending.front().code == "3333");
  assert(pending_devices({{"status", "pending"}, {"devices", roster}}).empty());
  assert(error_message("settings_conflict") == error_message("settings_sync_recovery_conflict"));
}
