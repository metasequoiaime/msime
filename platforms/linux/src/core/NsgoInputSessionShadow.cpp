#include "NsgoInputSessionShadow.h"

#include "../../../../shared/core-ipc/UnixCoreClient.h"

#include <cstdlib>
#include <nlohmann/json.hpp>
#include <spawn.h>
#include <signal.h>
#include <sys/wait.h>
#include <thread>
#include <mutex>
#include <unistd.h>
#include <vector>

extern char **environ;

namespace msime::linux_host {
namespace {
using Json = nlohmann::json;

bool env_enabled(const char *name) {
  const auto *value = std::getenv(name);
  return value && value[0] == '1' && value[1] == '\0';
}

bool successful(const msime::core_ipc::Result &result) {
  return result && result.value.is_object() && result.value.value("ok", false) &&
         result.value.contains("value");
}

void stop_child(pid_t &child) {
  if (child <= 0) return;
  (void)::kill(child, SIGTERM);
  (void)::waitpid(child, nullptr, 0);
  child = -1;
}

std::mutex spawned_core_mutex;
pid_t spawned_core_child = -1;
std::size_t active_sessions = 0;

void retain_session(pid_t child) {
  std::lock_guard lock(spawned_core_mutex);
  ++active_sessions;
  if (child > 0) spawned_core_child = child;
}

void release_session() {
  pid_t child = -1;
  {
    std::lock_guard lock(spawned_core_mutex);
    if (active_sessions > 0) --active_sessions;
    if (active_sessions == 0) {
      child = spawned_core_child;
      spawned_core_child = -1;
    }
  }
  if (child > 0) stop_child(child);
}
} // namespace

struct NsgoInputSessionShadow::State {
  std::unique_ptr<msime::core_ipc::UnixCoreClient> client;
  std::uint64_t session = 0;
};

bool NsgoInputSessionShadow::primary_enabled() {
  return env_enabled("MSIME_LINUX_NSGO_INPUT");
}

bool NsgoInputSessionShadow::shadow_enabled() {
  return env_enabled("MSIME_LINUX_NSGO_INPUT_SHADOW");
}

std::unique_ptr<NsgoInputSessionShadow> NsgoInputSessionShadow::open(
    const std::string &host_json) {
  const auto *socket = std::getenv("MSIME_CORE_SOCKET");
  if (!socket || *socket == '\0') return nullptr;
  Json host;
  try {
    host = Json::parse(host_json);
  } catch (...) {
    return nullptr;
  }
  pid_t child = -1;
  msime::core_ipc::Error error;
  auto client = msime::core_ipc::UnixCoreClient::connect(socket, error,
                                                           std::chrono::milliseconds(150));
  const auto *program = std::getenv("MSIME_CORE_PROGRAM");
  if (!client && program && *program && program[0] == '/') {
    std::vector<std::string> arguments{program, "--socket", socket};
    if (const auto *options = std::getenv("MSIME_CLIENT_HOST_OPTIONS"); options && *options) {
      arguments.push_back("--host-options");
      arguments.emplace_back(options);
    }
    if (const auto *engine = std::getenv("MSIME_ENGINE_LIB"); engine && *engine) {
      arguments.push_back("--engine");
      arguments.emplace_back(engine);
    }
    std::vector<char *> argv;
    argv.reserve(arguments.size() + 1);
    for (auto &argument : arguments) argv.push_back(argument.data());
    argv.push_back(nullptr);
    if (posix_spawn(&child, program, nullptr, nullptr, argv.data(), environ) == 0) {
      for (int attempt = 0; attempt != 20 && !client; ++attempt) {
        std::this_thread::sleep_for(std::chrono::milliseconds(25));
        client = msime::core_ipc::UnixCoreClient::connect(
            socket, error, std::chrono::milliseconds(150));
      }
    }
  }
  if (!client) {
    stop_child(child);
    return nullptr;
  }
  const auto created = client->call("input_session_open", Json{{"host_json", host}},
                                    std::chrono::seconds(1));
  if (!successful(created)) {
    stop_child(child);
    return nullptr;
  }
  const auto &value = created.value.at("value");
  if (!value.is_object() || !value.value("session", std::uint64_t{0})) {
    stop_child(child);
    return nullptr;
  }
  auto state = std::make_unique<State>();
  state->session = value.at("session").get<std::uint64_t>();
  state->client = std::move(client);
  const auto lifecycle = state->client->call(
      "input_session_set_mode",
      Json{{"session", state->session}, {"mode", 12}, {"value", 1}},
      std::chrono::seconds(1));
  if (!successful(lifecycle)) {
    stop_child(child);
    return nullptr;
  }
  retain_session(child);
  return std::unique_ptr<NsgoInputSessionShadow>(
      new NsgoInputSessionShadow(std::move(state)));
}

NsgoInputSessionShadow::NsgoInputSessionShadow(std::unique_ptr<State> state)
    : state_(std::move(state)) {}

NsgoInputSessionShadow::~NsgoInputSessionShadow() {
  if (!state_ || !state_->client) return;
  (void)state_->client->call("input_session_close",
                             Json{{"session", state_->session}},
                             std::chrono::seconds(1));
  state_->client->close();
  release_session();
}

std::optional<Json> NsgoInputSessionShadow::key(
    std::uint32_t kind, std::uint32_t codepoint, std::uint32_t modifiers,
    std::uint32_t press, bool caps_lock) {
  if (!state_ || !state_->client) return std::nullopt;
  const auto result = state_->client->call(
      "input_session_key",
      Json{{"session", state_->session},
           {"event", Json{{"kind", kind},
                           {"codepoint", codepoint},
                           {"modifiers", modifiers},
                           {"press", press},
                           {"caps_lock", caps_lock},
                           {"context_before", 0},
                           {"geometry_id", 0},
                           {"x", 0.0},
                           {"y", 0.0}}}},
      std::chrono::milliseconds(100));
  if (!successful(result)) return std::nullopt;
  return result.value.at("value");
}

std::optional<Json> NsgoInputSessionShadow::command(std::uint32_t command) {
  if (!state_ || !state_->client) return std::nullopt;
  const auto result = state_->client->call(
      "input_session_command",
      Json{{"session", state_->session}, {"command", command}},
      std::chrono::milliseconds(100));
  if (!successful(result)) return std::nullopt;
  return result.value.at("value");
}

std::optional<std::uint32_t> NsgoInputSessionShadow::typing_effect(std::uint32_t event) {
  if (!state_ || !state_->client) return std::nullopt;
  const auto result = state_->client->call(
      "input_session_typing_effect",
      Json{{"session", state_->session}, {"event", event}},
      std::chrono::milliseconds(100));
  if (!successful(result)) return std::nullopt;
  const auto &value = result.value.at("value");
  if (!value.is_object() || !value.contains("answer") || !value.at("answer").is_number_unsigned())
    return std::nullopt;
  return value.at("answer").get<std::uint32_t>();
}

bool NsgoInputSessionShadow::set_mode(std::uint32_t mode, std::int64_t value) {
  if (!state_ || !state_->client) return false;
  const auto result = state_->client->call(
      "input_session_set_mode",
      Json{{"session", state_->session}, {"mode", mode}, {"value", value}},
      std::chrono::milliseconds(500));
  return successful(result);
}

std::optional<Json> NsgoInputSessionShadow::view() {
  if (!state_ || !state_->client) return std::nullopt;
  const auto result = state_->client->call(
      "input_session_view", Json{{"session", state_->session}},
      std::chrono::milliseconds(100));
  if (!successful(result)) return std::nullopt;
  const auto &raw = result.value.at("value");
  if (!raw.is_object()) return std::nullopt;
  Json normalized = raw;
  normalized["session"] = state_->session;
  normalized["generation"] = raw.value("generation", uint64_t{0});
  normalized["scheme"] = raw.value("scheme", 0);
  normalized["focused"] = true;
  normalized["caret_position"] = raw.value("caret_byte", size_t{0});
  if (!normalized.contains("phrase_prefix")) normalized["phrase_prefix"] = "";
  if (!normalized.contains("reading")) normalized["reading"] = "";
  if (!normalized.contains("preedit_caret"))
    normalized["preedit_caret"] = raw.value("caret_byte", size_t{0});
  if (!normalized.contains("page")) normalized["page"] = 0;
  if (!normalized.contains("page_size"))
    normalized["page_size"] = raw.value("candidates", Json::array()).size();
  if (!normalized.contains("page_count")) normalized["page_count"] = 1;
  if (!normalized.contains("candidate_list_open")) normalized["candidate_list_open"] = false;
  if (normalized.value("candidates", Json::array()).is_array())
    for (auto &candidate : normalized["candidates"])
      if (candidate.is_object() && candidate.value("id", Json::object()).is_object())
        candidate["id"]["session"] = state_->session;
  return normalized;
}

std::optional<Json> NsgoInputSessionShadow::focus(std::uint32_t traits) {
  if (!state_ || !state_->client) return std::nullopt;
  const auto result = state_->client->call(
      "input_session_focus",
      Json{{"session", state_->session}, {"op", 0}, {"traits", traits}},
      std::chrono::milliseconds(100));
  if (!successful(result)) return std::nullopt;
  return result.value.at("value");
}

std::optional<Json> NsgoInputSessionShadow::blur() {
  if (!state_ || !state_->client) return std::nullopt;
  const auto result = state_->client->call(
      "input_session_focus",
      Json{{"session", state_->session}, {"op", 1}, {"traits", 0}},
      std::chrono::milliseconds(100));
  if (!successful(result)) return std::nullopt;
  return result.value.at("value");
}

std::optional<Json> NsgoInputSessionShadow::select(std::uint64_t generation,
                                                   std::uint32_t index) {
  if (!state_ || !state_->client) return std::nullopt;
  const auto result = state_->client->call(
      "input_session_select",
      Json{{"session", state_->session},
           {"generation", generation},
           {"index", index},
           {"op", 0}},
      std::chrono::milliseconds(100));
  if (!successful(result)) return std::nullopt;
  return result.value.at("value");
}

} // namespace msime::linux_host
