#pragma once

#include <algorithm>
#include <cstddef>
#include <cstdint>
#include <optional>
#include <string>
#include <string_view>

namespace msime::linux_host {

// 选中文字造词（#11949）从输入框发布的 surrounding text 里取选区。IBus 和 Fcitx5 按 Unicode 码位给光标与锚点，Qt 经 QIBusInputContext 转发的是 QString 的 UTF-16 码元。
enum class SurroundingOffsetUnit { CodePoint, Utf16 };

// 交给添加词条窗口的文字上限（字节），与共享层 selection_entry 接受的上限相同；更长的选区不可能是一个词。
inline constexpr std::size_t kSelectionTextLimit = 4096;

namespace surrounding_selection_detail {
// 严格解码一个 UTF-8 码位，返回它的字节数；不是合法 UTF-8（截断、过长编码、代理区）时返回 0。
inline std::size_t utf8_sequence(std::string_view text, std::size_t at, std::uint32_t &code) {
  const auto byte = [&](std::size_t index) { return static_cast<unsigned char>(text[index]); };
  const unsigned char lead = byte(at);
  std::size_t length = 0;
  if (lead < 0x80) { code = lead; return 1; }
  if (lead >= 0xc2 && lead <= 0xdf) { length = 2; code = lead & 0x1fu; }
  else if (lead >= 0xe0 && lead <= 0xef) { length = 3; code = lead & 0x0fu; }
  else if (lead >= 0xf0 && lead <= 0xf4) { length = 4; code = lead & 0x07u; }
  else return 0;
  if (at + length > text.size()) return 0;
  for (std::size_t index = 1; index < length; ++index) {
    const unsigned char next = byte(at + index);
    if ((next & 0xc0) != 0x80) return 0;
    code = (code << 6) | (next & 0x3fu);
  }
  const std::uint32_t minimum = length == 2 ? 0x80 : length == 3 ? 0x800 : 0x10000;
  if (code < minimum || code > 0x10ffff || (code >= 0xd800 && code <= 0xdfff)) return 0;
  return length;
}
}  // namespace surrounding_selection_detail

// 光标与锚点之间的文字。返回 nullopt 表示这份 surrounding text 不能用来判断选区：空文档（不少客户端不支持时也发一个空串）、不是合法 UTF-8、偏移超出文字或落在 UTF-16 代理对中间；调用方这时改用桌面的 PRIMARY 选区。光标等于锚点时也返回 nullopt：GTK3 的 gtk_im_context_set_surrounding 没有锚点参数，IBus 与 fcitx5-gtk 的 GTK3 客户端（Firefox、gedit、LibreOffice 等）总把锚点报成光标，选中了文字也是这样，所以它不能当作“没有选中文字”的证据，交给窗口去读 PRIMARY（保存前仍由用户确认）。
inline std::optional<std::string> surrounding_selection(std::string_view text, std::uint32_t cursor,
                                                        std::uint32_t anchor, SurroundingOffsetUnit unit) {
  if (text.empty() || cursor == anchor) return std::nullopt;
  const std::uint32_t first = std::min(cursor, anchor);
  const std::uint32_t last = std::max(cursor, anchor);
  std::optional<std::size_t> begin, end;
  std::uint64_t units = 0;
  std::size_t at = 0;
  for (;;) {
    if (!begin && units == first) begin = at;
    if (!end && units == last) end = at;
    if (at == text.size() || units > last) break;
    std::uint32_t code = 0;
    const auto length = surrounding_selection_detail::utf8_sequence(text, at, code);
    if (length == 0) return std::nullopt;
    units += unit == SurroundingOffsetUnit::Utf16 && code > 0xffff ? 2 : 1;
    at += length;
  }
  if (!begin || !end) return std::nullopt;
  return std::string(text.substr(*begin, *end - *begin));
}

// 交给窗口的选区文字：超过上限的整段不传（窗口按没有选中文字打开），免得一个超长的命令行参数让启动失败、把快捷键漏给应用。
inline std::string selection_argument(std::string text) {
  if (text.size() > kSelectionTextLimit) text.clear();
  return text;
}

}  // namespace msime::linux_host
