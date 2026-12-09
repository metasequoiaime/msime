#include "../core/AuxiliaryCrashCapture.h"
#include "msime_client.h"
#include "../../../common/HostApiString.h"
#include "../core/BoundedCliInput.h"
#include "provider_response_cli.h"
#include "../core/LocalResourcePaths.h"
#include "provider_socket_cli.h"
#include "provider_core_request.h"

#include <array>
#include <iostream>
#include <string>
#include <cstdlib>

std::string local_resources(int argc, char **argv, bool *local) {
  *local = argc >= 2 && std::string(argv[1]) == "--local";
  if (!*local)
    return msime_cli_provider_socket(argc, argv, "MSIME_EMOJI_PROVIDER_SOCKET", "emoji.sock");
  if (argc == 3)
    return argv[2];
  if (argc != 2)
    return {};
  return msime_linux::local_resource(
      "MSIME_EMOJI_RESOURCES", MSIME_EDITION_CLIENT_DIRECTORY "/emoji/msime-others.db", true);
}

int main(int argc, char **argv) {
  if (argc == 2 && std::string(argv[1]) == "--help") {
    std::cout << "Usage: msime-linux-emoji [provider-socket] | --local [resources]\n";
    return 0;
  }
  msime::linux_host::AuxiliaryCrashCapture crash_capture("emoji");
  bool local = false;
  const auto target = local_resources(argc, argv, &local);
  if (target.empty() || target[0] != '/')
    return 2;
  if (!local) {
    if (const auto *core_socket = std::getenv("MSIME_CORE_SOCKET");
        core_socket && *core_socket) {
      return msime::linux_host::provider_core_request(
          core_socket, "emoji_provider_request", target,
          std::cin, std::cout, 16384);
    }
  }
  std::array<char, 16385> buffer;
  const auto request_length = msime::linux_host::read_bounded_cli_input(std::cin, buffer);
  if (!request_length)
    return 2;
  const size_t length = *request_length;
  auto result = msime::host_api::own_string(
      local ? msime_client_emoji_catalog_request(
                  reinterpret_cast<const uint8_t *>(buffer.data()), length,
                  reinterpret_cast<const uint8_t *>(target.data()), target.size())
            : msime_client_emoji_provider_request(
                  reinterpret_cast<const uint8_t *>(buffer.data()), length,
                  reinterpret_cast<const uint8_t *>(target.data()), target.size()));
  return msime_cli_write_provider_response(result.get(), std::cout);
}
