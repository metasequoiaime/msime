#include "../core/AuxiliaryCrashCapture.h"
#include "msime_client.h"
#include "../../../common/HostApiString.h"
#include "../core/BoundedCliInput.h"
#include "UnixCoreClient.h"
#include <array>
#include <cstdlib>
#include <iostream>
#include <nlohmann/json.hpp>
#include <string>

int main(int argc, char **argv) {
  if (argc != 2 || argv[1][0] != '/') return 2;
  msime::linux_host::AuxiliaryCrashCapture crash_capture("clipboard-capture", argv[1]);
  std::array<char, 12001> input;
  const auto input_size = msime::linux_host::read_bounded_cli_input(std::cin, input);
  if (!input_size) return 2;
  const size_t size = *input_size;
  try {
    const auto request = nlohmann::json{
        {"directory", argv[1]}, {"text", std::string(input.data(), size)}};
    if (const auto *core_socket = std::getenv("MSIME_CORE_SOCKET");
        core_socket && *core_socket) {
      msime::core_ipc::Error error;
      auto client = msime::core_ipc::UnixCoreClient::connect(core_socket, error);
      if (!client) return 1;
      const auto result = client->call("capture_clipboard_history", request);
      if (!result || !result.value.value("ok", false)) return 1;
      return result.value.at("value").value("captured", false) ? 0 : 3;
    }
    const auto encoded = request.dump();
    auto result = msime::host_api::own_string(
        msime_client_capture_clipboard_history(
            reinterpret_cast<const uint8_t *>(encoded.data()), encoded.size()));
    if (!result) return 1;
    const auto document = nlohmann::json::parse(result.get());
    if (!document.value("ok", false)) return 1;
    return document.at("value").value("captured", false) ? 0 : 3;
  } catch (...) { return 1; }
}
