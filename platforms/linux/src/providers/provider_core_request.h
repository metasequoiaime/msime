#pragma once

#include <cstddef>
#include <istream>
#include <ostream>
#include <string>

namespace msime::linux_host {
// 通过独立 Go Core 调用 provider 方法，失败时不回放本地 Rust 请求。
int provider_core_request(const std::string &core_socket,
                          const std::string &method,
                          const std::string &provider_socket,
                          std::istream &input, std::ostream &output,
                          std::size_t maximum_bytes);
}
