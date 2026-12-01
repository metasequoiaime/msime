#pragma once

#include "../../../common/ToggleHotkeyChord.h"
#include "../../src/input/ToggleHotkeyChord.h"
#include "../Global/AltGrKeyPolicy.h"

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
  // 按着 Ctrl+Alt 时当前键盘布局按出的字符，没查或没有字符时为 0。AltGr 在 Windows 上读作 Ctrl+Alt，它按出可打印字符时是打字（Global::IsAltGrCharacter），不是这个快捷键。
  wchar_t layout_character = 0;
};

// 共享层保证这个快捷键带 Ctrl、Alt 或 Win；三个都没按时不必比对，普通打字不走解码和查表。
inline bool may_match(const KeyState &state) {
  return !state.composing && !state.keyboard_disabled && (state.ctrl || state.alt || state.win);
}

// 布局字符只在 Ctrl+Alt 时才影响结果；调用方先不带字符比对，比上了再查布局，普通的 Ctrl+Alt 组合不必每次都问布局。
inline bool needs_layout_character(const KeyState &state) { return state.ctrl && state.alt; }

inline bool matches(const msime::host_api::ToggleHotkeyChord &chord, unsigned virtual_key, const KeyState &state) {
  const unsigned modifiers = (state.shift ? 0b001u : 0u) | (state.ctrl ? 0b010u : 0u) | (state.alt ? 0b100u : 0u);
  return may_match(state) && !Global::IsAltGrCharacter(modifiers, state.layout_character) &&
         chord.matches(msime::windows::toggle_key_name(virtual_key), state.ctrl, state.alt, state.shift, state.win);
}

} // namespace msime::tsf::selection_word
