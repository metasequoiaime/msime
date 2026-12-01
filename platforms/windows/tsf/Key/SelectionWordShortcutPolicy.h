#pragma once

#include "../../../common/ToggleHotkeyChord.h"
#include "../../src/input/ToggleHotkeyChord.h"

// 选中文字造词（#11949）的按键规则，与 TSF 的输入状态分开写，便于不起 TSF 直接测。
namespace msime::tsf::selection_word {

struct KeyState {
  // 正在组字、候选列表开着或还有排队没处理完的按键：这时快捷键属于组字，不认。
  bool composing = false;
  // 键盘被禁用（密码框等）：不读选区，组合键原样交给应用。
  bool keyboard_disabled = false;
  bool ctrl = false;
  bool alt = false;
  bool shift = false;
  bool win = false;
};

// 共享层保证这个快捷键带 Ctrl、Alt 或 Win；三个都没按时不必比对，普通打字不走解码和查表。
inline bool may_match(const KeyState &state) {
  return !state.composing && !state.keyboard_disabled && (state.ctrl || state.alt || state.win);
}

inline bool matches(const msime::host_api::ToggleHotkeyChord &chord, unsigned virtual_key, const KeyState &state) {
  return may_match(state) &&
         chord.matches(msime::windows::toggle_key_name(virtual_key), state.ctrl, state.alt, state.shift, state.win);
}

} // namespace msime::tsf::selection_word
