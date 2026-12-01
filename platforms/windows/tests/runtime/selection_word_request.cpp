#include "../../common/AuxMessage.h"
#include "../../common/SelectionWordRequest.h"
#include "../../tsf/Key/SelectionWordShortcutPolicy.h"

#include <cstring>
#include <filesystem>
#include <optional>
#include <fstream>
#include <iostream>
#include <stdexcept>
#include <string>
#include <vector>

namespace sw = msime::windows::selection_word;
namespace {
void require_at(bool value, int line) {
  if (!value)
    throw std::runtime_error("Selection word test failed at line " + std::to_string(line));
}
#define require(...) require_at((__VA_ARGS__), __LINE__)

// 与 TSF 写进 Aux 管道的字节一样：原样的 UTF-16 码元，没有结尾 NUL。
std::optional<sw::Request> over_the_wire(const std::wstring &message) {
  std::vector<char> bytes(message.size() * sizeof(wchar_t));
  if (!message.empty()) std::memcpy(bytes.data(), message.data(), bytes.size());
  const auto decoded = msime::windows::aux_text_from_bytes(bytes.data(), bytes.size());
  if (!decoded) return std::nullopt;
  return sw::parse_aux_message(*decoded);
}

std::filesystem::path scratch_directory() {
  auto directory = std::filesystem::temp_directory_path() / L"msime-selection-word-test";
  std::filesystem::remove_all(directory);
  std::filesystem::create_directories(directory);
  return directory;
}
} // namespace

int main() {
  try {
    // 三击选中常带换行，两端空白去掉后照样是一个词；中间的换行、控制字符和半个代理对都不送原文。
    require(sw::selection_text(L"  水杉\r\n") == L"水杉");
    require(sw::selection_text(L"\x3000五笔\t") == L"五笔");
    require(sw::selection_text(L"水\n杉").empty());
    require(sw::selection_text(L"水\x7f杉").empty());
    require(sw::selection_text(std::wstring(L"\xD840")).empty());
    require(sw::selection_text(std::wstring(L"\xDC00\x6c34")).empty());
    require(sw::selection_text(std::wstring(L"\xD840\xDC00")) == std::wstring(L"\xD840\xDC00"));
    const std::wstring longest(sw::max_text_units, L'字');
    require(sw::selection_text(longest) == longest);
    require(sw::selection_text(longest + L"字").empty());

    // 一条最长的消息也装得进 Aux 管道的一帧。
    const auto message = sw::aux_message(L"wubi", L" 水杉 ");
    require(message == L"AddSelectedWord|wubi|水杉");
    const auto biggest = sw::aux_message(std::wstring(sw::max_scheme_units, L'z'), longest);
    require(biggest.size() * sizeof(wchar_t) <= msime::windows::max_aux_message_bytes);
    const auto parsed = over_the_wire(message);
    require(parsed && parsed->scheme == L"wubi" && parsed->text == L"水杉");
    // 没选中也是一次请求，文字可以带 '|'。
    const auto empty = over_the_wire(sw::aux_message(L"quanpin", L""));
    require(empty && empty->text.empty());
    const auto bar = over_the_wire(L"AddSelectedWord|quanpin|a|b");
    require(bar && bar->text == L"a|b");
    for (const auto *bad : {L"AddSelectedWord", L"AddSelectedWord|", L"AddSelectedWord|wubi", L"AddSelectedWord||水杉",
                            L"AddSelectedWord|Wubi|水杉", L"AddSelectedWord|wubi86|水杉", L"AddSelectedWordX|wubi|水杉",
                            L"AddSelectedWord|wubi| 水杉"})
      require(!over_the_wire(bad));
    require(!over_the_wire(L"AddSelectedWord|wubi|" + longest + L"字"));

    // 状态目录里的交接文件：取走就删，太旧、来自将来或内容不对的都不算。
    const auto directory = scratch_directory();
    const auto file = directory / std::wstring(sw::file_name);
    const std::int64_t now = 1'800'000'000'000;
    require(!sw::take_request(directory, now));
    require(sw::write_request(directory, {L"wubi", L"水杉"}, now));
    require(std::filesystem::exists(file));
    const auto taken = sw::take_request(directory, now + 500);
    require(taken && taken->scheme == L"wubi" && taken->text == L"水杉");
    require(!std::filesystem::exists(file));
    require(!sw::take_request(directory, now + 500));
    require(sw::write_request(directory, {L"quanpin", L""}, now));
    require(!sw::take_request(directory, now + sw::max_request_age_ms + 1));
    require(!std::filesystem::exists(file));
    require(sw::write_request(directory, {L"quanpin", L"词"}, now + 10'000));
    require(!sw::take_request(directory, now));
    require(!sw::write_request(directory, {L"Wubi", L"水杉"}, now));
    require(!sw::write_request(directory, {L"wubi", L"水\n杉"}, now));
    {
      std::ofstream broken(file, std::ios::binary);
      broken << R"({"scheme":"wubi","text":"a\nb","created_ms":1800000000000})";
    }
    require(!sw::take_request(directory, now));
    require(!std::filesystem::exists(file));
    std::filesystem::remove_all(directory);

    // TSF 的按键规则：只在没有组字、键盘没被禁用、按着 Ctrl/Alt/Win 时比对，修饰键要完全一致。
    namespace policy = msime::tsf::selection_word;
    const msime::host_api::ToggleHotkeyChord chord{"KeyW", true, true, false, false};
    policy::KeyState state;
    state.ctrl = state.alt = true;
    require(policy::matches(chord, 'W', state));
    require(!policy::matches(chord, 'Q', state));
    auto shifted = state;
    shifted.shift = true;
    require(!policy::matches(chord, 'W', shifted));
    auto composing = state;
    composing.composing = true;
    require(!policy::matches(chord, 'W', composing));
    auto disabled = state;
    disabled.keyboard_disabled = true;
    require(!policy::matches(chord, 'W', disabled));
    require(!policy::may_match(policy::KeyState{}));
    require(!policy::matches(msime::host_api::ToggleHotkeyChord{}, 'W', state));
    std::cout << "selection word request: ok\n";
    return 0;
  } catch (const std::exception &error) {
    std::cerr << error.what() << '\n';
    return 1;
  }
}
