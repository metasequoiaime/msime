#pragma once

#include <cstdint>

namespace msime::windows {

// RDP 切换后系统可能残留远程会话释放的修饰键状态；这些位在本地再次观察到
// 对应按键前不能参与单按判定，否则单按 Shift 会被永久判成组合键。
constexpr std::uint32_t kModifierHotkeyShift = 1u << 0;
constexpr std::uint32_t kModifierHotkeyControl = 1u << 1;
constexpr std::uint32_t kModifierHotkeyAlt = 1u << 2;
constexpr std::uint32_t kModifierHotkeyWin = 1u << 3;

// VK_MEDIA_* 与 VK_LAUNCH_* 占用连续的 0xB0–0xB7。它们由耳机 AVRCP
// 连接事件注入，异常缺少 KEYUP 时不应阻断 Shift 单按判定。
constexpr bool is_media_virtual_key(std::uint32_t code) {
  return code >= 0xB0u && code <= 0xB7u;
}

constexpr bool modifier_hotkey_allows_bare(
    std::uint32_t physical_down, std::uint32_t stale_after_focus_loss,
    std::uint32_t kept_modifier) {
  const auto relevant = physical_down & ~stale_after_focus_loss;
  return (relevant & kept_modifier) != 0 &&
         (relevant & ~kept_modifier) == 0;
}

}  // 命名空间 msime::windows
