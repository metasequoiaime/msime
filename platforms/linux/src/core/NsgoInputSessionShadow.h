#pragma once

#include <cstdint>
#include <memory>
#include <optional>
#include <string>
#include <nlohmann/json.hpp>

namespace msime::linux_host {

// Linux 宿主在显式开启影子接线时，为同一次聚焦建立一个 NSGo 输入会话。
// Rust 仍负责当前上屏和候选结果，影子会话只验证 Go owner 能否接住宿主生命周期。
class NsgoInputSessionShadow final {
public:
  static bool primary_enabled();
  static bool shadow_enabled();
  static std::unique_ptr<NsgoInputSessionShadow> open(const std::string &host_json);
  ~NsgoInputSessionShadow();

  NsgoInputSessionShadow(const NsgoInputSessionShadow &) = delete;
  NsgoInputSessionShadow &operator=(const NsgoInputSessionShadow &) = delete;

  std::optional<nlohmann::json> key(std::uint32_t kind, std::uint32_t codepoint,
                                    std::uint32_t modifiers, std::uint32_t press,
                                    bool caps_lock);
  std::optional<nlohmann::json> command(std::uint32_t command);
  std::optional<std::uint32_t> typing_effect(std::uint32_t event);
  bool set_mode(std::uint32_t mode, std::int64_t value);
  std::optional<nlohmann::json> focus(std::uint32_t traits = 0);
  std::optional<nlohmann::json> blur();
  std::optional<nlohmann::json> select(std::uint64_t generation,
                                       std::uint32_t index);
  std::optional<nlohmann::json> view();

private:
  struct State;
  explicit NsgoInputSessionShadow(std::unique_ptr<State> state);
  std::unique_ptr<State> state_;
};

} // namespace msime::linux_host
