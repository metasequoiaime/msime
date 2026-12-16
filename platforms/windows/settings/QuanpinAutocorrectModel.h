#pragma once

#include "msime_client.h"
#include "../../common/HostApiString.h"
#include <array>
#include <string_view>

namespace msime::settings::quanpin_autocorrect {

struct Row {
  const char* key;
  const wchar_t* title;
  const wchar_t* help;
};

inline constexpr std::array<Row, 4> rows{{
    {"autocorrect_neighbor", L"全拼邻键纠错", L"把按偏到相邻键的字母纠回来，例如 shabg → shang、zhr → zhe。全是辅音的输入（qjn、zhr）先列简拼词，纠错候选排在后面。关闭后不再按邻键猜测拼写。"},
    {"autocorrect_transposition", L"全拼乱序纠错", L"把前后颠倒的两个字母纠回来，例如 hsang → shang、gau → gua。关闭后不再按乱序猜测拼写。"},
    {"autocorrect_missing", L"漏打字母", L"补上漏打的字母，包括音节末尾，例如 shng → shang 或 on → ong。"},
    {"autocorrect_extra", L"多打字母", L"去掉多打的字母，例如 shangg → shang。"},
}};

inline auto request(std::string_view bytes) {
  return msime::host_api::own_string(msime_client_quanpin_autocorrect(
      reinterpret_cast<const uint8_t*>(bytes.data()), bytes.size()));
}

} // namespace msime::settings::quanpin_autocorrect
