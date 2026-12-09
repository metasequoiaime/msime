#include "provider_core_request.h"

#include "UnixCoreClient.h"

#include <nlohmann/json.hpp>
#include <vector>

namespace msime::linux_host {
int provider_core_request(const std::string &core_socket,
                          const std::string &method,
                          const std::string &provider_socket,
                          std::istream &input, std::ostream &output,
                          std::size_t maximum_bytes) {
  std::vector<char> buffer(maximum_bytes + 1);
  input.read(buffer.data(), static_cast<std::streamsize>(buffer.size()));
  const auto length = static_cast<std::size_t>(input.gcount());
  if (input.bad() || length == 0 || length > maximum_bytes) return 2;
  try {
    const auto request = nlohmann::json::parse(
        std::string(buffer.data(), length), nullptr, false);
    if (request.is_discarded()) return 2;
    const auto params = nlohmann::json{
        {"request", request}, {"socket_path", provider_socket}};
    core_ipc::Error error;
    auto client = core_ipc::UnixCoreClient::connect(core_socket, error);
    if (!client) return 1;
    const auto result = client->call(method, params);
    if (!result) return 1;
    output << result.value.dump() << '\n';
    return output && result.value.at("ok").get<bool>() ? 0 : 1;
  } catch (...) {
    return 1;
  }
}
} // 命名空间 msime::linux_host
