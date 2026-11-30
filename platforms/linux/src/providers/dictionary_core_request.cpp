#include "dictionary_core_request.h"
#include "UnixCoreClient.h"
#include "../core/BoundedCliInput.h"

#include <array>

namespace msime::linux_host {
int dictionary_core_request(const std::string &socket, std::istream &input, std::ostream &output) {
  std::array<char, 65537> buffer;
  const auto length = read_bounded_cli_input(input, buffer);
  if (!length) return 2;
  try {
    core_ipc::Error error;
    auto client = core_ipc::UnixCoreClient::connect(socket, error);
    if (!client) return 1;
    const auto result = client->call_raw("dictionary", std::string(buffer.data(), *length));
    if (!result) return 1;
    output << result.value.dump() << '\n';
    return output && result.value.at("ok").get<bool>() ? 0 : 1;
  } catch (...) {
    // 异常可能含请求或路径，不向日志回显。
    return 1;
  }
}
} // 命名空间 msime::linux_host
