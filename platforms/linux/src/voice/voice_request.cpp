#include "../core/AuxiliaryCrashCapture.h"
#include "msime_client.h"
#include "../../../common/HostApiString.h"
#include "../core/BoundedCliInput.h"
#include "../providers/provider_response_cli.h"
#include "../providers/provider_socket_cli.h"
#include "../providers/provider_core_request.h"

#include <array>
#include <iostream>
#include <nlohmann/json.hpp>
#include <string>
#include <cstdlib>

namespace {
void print_stream_update(const uint8_t *text, size_t length, bool final,
                         void *) {
  nlohmann::json update{{"text", std::string(reinterpret_cast<const char *>(text), length)},
                        {"type", final ? "final" : "partial"}};
  std::cout << update.dump() << '\n';
  std::cout.flush();
}
}

int main(int argc, char **argv) {
  if (argc == 2 && std::string(argv[1]) == "--help") {
    std::cout << "Usage: msime-linux-voice [--stream] [provider-socket]\n"
                 "Defaults to MSIME_VOICE_PROVIDER_SOCKET, then "
                 "$XDG_RUNTIME_DIR/" MSIME_EDITION_CLIENT_DIRECTORY "/voice.sock.\n";
    return 0;
  }
  const bool stream = argc >= 2 && std::string(argv[1]) == "--stream";
  const auto socket_path = msime_cli_provider_socket(
      argc - (stream ? 1 : 0), argv + (stream ? 1 : 0),
      "MSIME_VOICE_PROVIDER_SOCKET", "voice.sock");
  if (socket_path.empty())
    return 2;
  if (!stream) {
    if (const auto *core_socket = std::getenv("MSIME_CORE_SOCKET");
        core_socket && *core_socket) {
      return msime::linux_host::provider_core_request(
          core_socket, "voice_provider_request", socket_path,
          std::cin, std::cout, 16384);
    }
  }
  msime::linux_host::AuxiliaryCrashCapture crash_capture("voice");
  std::array<char, 16385> buffer;
  const auto request_length = msime::linux_host::read_bounded_cli_input(std::cin, buffer);
  if (!request_length)
    return 2;
  const size_t length = *request_length;
  if (stream) {
    auto result = msime::host_api::own_string(
        msime_client_voice_provider_stream(
            reinterpret_cast<const uint8_t *>(buffer.data()), length,
            reinterpret_cast<const uint8_t *>(socket_path.data()),
            socket_path.size(), print_stream_update, nullptr));
    if (!result)
      return 1;
    try {
      auto document = nlohmann::json::parse(result.get());
      return document.value("ok", false) ? 0 : 1;
    } catch (...) {
      return 1;
    }
  }
  auto result = msime::host_api::own_string(
      msime_client_voice_provider_request(
          reinterpret_cast<const uint8_t *>(buffer.data()), length,
          reinterpret_cast<const uint8_t *>(socket_path.data()),
          socket_path.size()));
  return msime_cli_write_provider_response(result.get(), std::cout);
}
