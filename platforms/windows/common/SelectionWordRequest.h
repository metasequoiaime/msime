#pragma once

#include <windows.h>

#include <cstdint>
#include <filesystem>
#include <fstream>
#include <iterator>
#include <optional>
#include <string>
#include <string_view>

#include <nlohmann/json.hpp>

// 选中文字造词（#11949）在 Windows 上的三段交接：TSF 在没有组字时按下快捷键，读应用选区，经 Aux 管道发 `AddSelectedWord|<方案>|<文字>` 给 Server；Server 把它写进状态目录的 `selection-word.json`，再以 `--route=settings:add-word` 打开设置窗口；设置窗口取走这份文件，预填「新增词条」。路由参数只收 64 个小写字符，带不了文字，所以文字走状态目录里的文件，读过就删；窗口没能拉起时 Server 当场删掉。Win7 包的原生设置只打开「词库」页、不预填，Server 在那里不写这份文件。
namespace msime::windows::selection_word {

inline constexpr std::wstring_view aux_verb = L"AddSelectedWord";
// 设置窗口认的页内路由；共享路由词汇表里没有它，只在本窗口里落到「词库」页。
inline constexpr std::string_view route_page = "add-word";
inline constexpr std::wstring_view file_name = L"selection-word.json";
// TSF 最多读这么多 UTF-16 单元。共享层只收 32 个字以内的词，32 个扩展区汉字是 64 个单元；再长的选区不送原文，设置窗口打开空白的新增词条。
inline constexpr std::size_t max_text_units = 64;
// 方案 id（quanpin、wubi 等）的上限，与 InputSchemeTraits 的名字一样只有小写字母。
inline constexpr std::size_t max_scheme_units = 16;
// 设置窗口只认这么新的请求：Server 写完就拉起窗口，旧文件只可能是上一次没能打开窗口时留下的。
inline constexpr std::int64_t max_request_age_ms = 60 * 1000;

struct Request {
  std::wstring scheme;
  std::wstring text;
};

// 现在的 Unix 毫秒数；Server 和设置窗口用同一个钟比请求的新旧。
inline std::int64_t now_ms() {
  FILETIME file{};
  GetSystemTimeAsFileTime(&file);
  const auto ticks = (static_cast<std::uint64_t>(file.dwHighDateTime) << 32) | file.dwLowDateTime;
  return static_cast<std::int64_t>(ticks / 10000) - 11644473600000LL;
}

inline bool is_space(wchar_t unit) {
  return unit == L' ' || unit == L'\t' || unit == L'\r' || unit == L'\n' || unit == 0x3000 || unit == 0x00A0;
}

// TSF 读到的选区收成能放进 Aux 消息的文字：去掉两端空白（连同三击选中常带的换行）；剩下的含控制字符、过长或带半个代理对时不送原文。
inline std::wstring selection_text(std::wstring_view raw) {
  std::size_t begin = 0, end = raw.size();
  while (begin < end && is_space(raw[begin])) ++begin;
  while (end > begin && is_space(raw[end - 1])) --end;
  const auto text = raw.substr(begin, end - begin);
  if (text.size() > max_text_units) return {};
  for (std::size_t index = 0; index < text.size(); ++index) {
    const wchar_t unit = text[index];
    if (unit < 0x20 || unit == 0x7f) return {};
    const bool high = unit >= 0xD800 && unit <= 0xDBFF;
    const bool low = unit >= 0xDC00 && unit <= 0xDFFF;
    if (low) return {};
    if (high) {
      if (index + 1 >= text.size() || text[index + 1] < 0xDC00 || text[index + 1] > 0xDFFF) return {};
      ++index;
    }
  }
  return std::wstring(text);
}

inline bool valid_scheme(std::wstring_view scheme) {
  if (scheme.empty() || scheme.size() > max_scheme_units) return false;
  for (const wchar_t unit : scheme)
    if (unit < L'a' || unit > L'z') return false;
  return true;
}

inline std::wstring aux_message(std::wstring_view scheme, std::wstring_view text) {
  std::wstring message(aux_verb);
  message += L'|';
  message += scheme;
  message += L'|';
  message += selection_text(text);
  return message;
}

// Aux 管道来的是不可信输入：动词、方案和文字都重新核对，文字可以为空（没选中时也打开新增词条）。
inline std::optional<Request> parse_aux_message(std::wstring_view message) {
  if (message.size() <= aux_verb.size() || message.compare(0, aux_verb.size(), aux_verb) != 0 ||
      message[aux_verb.size()] != L'|')
    return std::nullopt;
  auto rest = message.substr(aux_verb.size() + 1);
  const auto separator = rest.find(L'|');
  if (separator == std::wstring_view::npos) return std::nullopt;
  const auto scheme = rest.substr(0, separator);
  const auto text = rest.substr(separator + 1);
  if (!valid_scheme(scheme) || selection_text(text) != text) return std::nullopt;
  return Request{std::wstring(scheme), std::wstring(text)};
}

inline std::string utf8(std::wstring_view text) {
  if (text.empty()) return {};
  const int size = WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, text.data(), static_cast<int>(text.size()),
                                       nullptr, 0, nullptr, nullptr);
  if (size <= 0) return {};
  std::string result(static_cast<std::size_t>(size), '\0');
  WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, text.data(), static_cast<int>(text.size()), result.data(), size,
                      nullptr, nullptr);
  return result;
}

inline std::wstring wide(std::string_view text) {
  if (text.empty()) return {};
  const int size =
      MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, text.data(), static_cast<int>(text.size()), nullptr, 0);
  if (size <= 0) return {};
  std::wstring result(static_cast<std::size_t>(size), L'\0');
  MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, text.data(), static_cast<int>(text.size()), result.data(), size);
  return result;
}

// Server 一侧：先写临时文件再整个换上，设置窗口不会读到写了一半的文件。
inline bool write_request(const std::filesystem::path &directory, const Request &request, std::int64_t now_ms) {
  if (directory.empty() || !valid_scheme(request.scheme) || selection_text(request.text) != request.text) return false;
  const auto target = directory / std::wstring(file_name);
  auto temporary = target;
  temporary += L".tmp";
  const nlohmann::json document{{"scheme", utf8(request.scheme)}, {"text", utf8(request.text)}, {"created_ms", now_ms}};
  {
    std::ofstream stream(temporary, std::ios::binary | std::ios::trunc);
    if (!stream) return false;
    stream << document.dump();
    if (!stream) return false;
  }
  if (!MoveFileExW(temporary.c_str(), target.c_str(), MOVEFILE_REPLACE_EXISTING)) {
    DeleteFileW(temporary.c_str());
    return false;
  }
  return true;
}

// Server 一侧：写好了请求却没能拉起设置窗口时删掉它，选中的原文不留在状态目录里。
inline void discard_request(const std::filesystem::path &directory) {
  if (directory.empty()) return;
  DeleteFileW((directory / std::wstring(file_name)).c_str());
}

// 设置窗口一侧：取走就删，不论内容能不能用；太旧或来自将来的请求不算数。
inline std::optional<Request> take_request(const std::filesystem::path &directory, std::int64_t now_ms) {
  if (directory.empty()) return std::nullopt;
  const auto target = directory / std::wstring(file_name);
  std::string bytes;
  {
    std::ifstream stream(target, std::ios::binary);
    if (!stream) return std::nullopt;
    bytes.assign(std::istreambuf_iterator<char>(stream), std::istreambuf_iterator<char>());
  }
  DeleteFileW(target.c_str());
  if (bytes.size() > 4096) return std::nullopt;
  const auto document = nlohmann::json::parse(bytes, nullptr, false);
  if (document.is_discarded() || !document.is_object()) return std::nullopt;
  const auto scheme = document.find("scheme");
  const auto text = document.find("text");
  const auto created = document.find("created_ms");
  if (scheme == document.end() || !scheme->is_string() || text == document.end() || !text->is_string() ||
      created == document.end() || !created->is_number_integer())
    return std::nullopt;
  const auto age = now_ms - created->get<std::int64_t>();
  if (age < -5000 || age > max_request_age_ms) return std::nullopt;
  Request request{wide(scheme->get<std::string>()), wide(text->get<std::string>())};
  if (!valid_scheme(request.scheme) || selection_text(request.text) != request.text) return std::nullopt;
  return request;
}

} // namespace msime::windows::selection_word
