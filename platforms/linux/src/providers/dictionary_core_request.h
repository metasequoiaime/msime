#pragma once

#include <istream>
#include <ostream>
#include <string>

namespace msime::linux_host {
// 显式选择 Core 后只使用远端业务；返回失败不能重放本地 Rust 事务。
int dictionary_core_request(const std::string &socket, std::istream &input, std::ostream &output);
}
