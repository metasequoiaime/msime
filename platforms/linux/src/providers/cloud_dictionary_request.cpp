#include "../core/AuxiliaryCrashCapture.h"
#include "msime_client.h"
#include "../../../common/HostApiString.h"
#include "../core/BoundedCliInput.h"
#include "provider_response_cli.h"
#include "provider_socket_cli.h"
#include "provider_core_request.h"

#include <array>
#include <iostream>
#include <string>
#include <cstdlib>

int main(int argc, char **argv) {
  if (argc == 2 && std::string(argv[1]) == "--help") {
    std::cout << "Usage: msime-linux-cloud-dictionary <provider-socket>\n";
    return 0;
  }
  const auto socket_path = msime_cli_provider_socket(
      argc, argv, "MSIME_CLOUD_DICTIONARY_PROVIDER_SOCKET", "cloud-dictionary.sock");
  if (socket_path.empty()) return 2;
  if (const auto *core_socket = std::getenv("MSIME_CORE_SOCKET");
      core_socket && *core_socket) {
    return msime::linux_host::provider_core_request(
        core_socket, "cloud_dictionary_provider_request", socket_path,
        std::cin, std::cout, 65536);
  }
  msime::linux_host::AuxiliaryCrashCapture crash_capture("cloud-dictionary");
  std::array<char, 65537> buffer;
  const auto request_length = msime::linux_host::read_bounded_cli_input(std::cin, buffer);
  if (!request_length)
    return 2;
  const size_t length = *request_length;
  auto result = msime::host_api::own_string(
      msime_client_cloud_dictionary_provider_request(
          reinterpret_cast<const uint8_t *>(buffer.data()), length,
          reinterpret_cast<const uint8_t *>(socket_path.data()),
          socket_path.size()));
  return msime_cli_write_provider_response(result.get(), std::cout);
}
