#pragma once
#include "windows_ipc.h"
#include <optional>

namespace FanyImeUiLessSelection {
// 页号只引用 Server 已发布的快照；行号在这张快照内解释。
// 请求仍使用固定 Main 帧，焦点令牌由四个 UTF-16 单元按低位在前保存。
struct Request {
  uint64_t page;
  uint32_t row;
  uint64_t focus;
};
inline FanyImeNamedpipeData Encode(const Request &request) {
  FanyImeNamedpipeData packet{};
  packet.event_type = FanyImePipeEventType::UiLessSelect;
  packet.request_id = request.page;
  packet.keycode = request.row;
  packet.pinyin_length = 4;
  for (unsigned i = 0; i < 4; ++i)
    packet.pinyin_string[i] = static_cast<FanyImeWireChar>(request.focus >> (i * 16u));
  return packet;
}
inline std::optional<Request> Decode(const FanyImeNamedpipeData &packet) {
  if (packet.event_type != FanyImePipeEventType::UiLessSelect ||
      !packet.request_id || packet.pinyin_length != 4 || packet.pinyin_string[4] ||
      packet.wch != 0 || packet.modifiers_down != 0)
    return std::nullopt;
  uint64_t focus = 0;
  for (unsigned i = 0; i < 4; ++i)
    focus |= static_cast<uint64_t>(packet.pinyin_string[i]) << (i * 16u);
  if (!focus)
    return std::nullopt;
  return Request{packet.request_id, packet.keycode, focus};
}
}
