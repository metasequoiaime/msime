#pragma once

// 原生设置页录键控件的文字和系统热键检查（#11677）。写法的语法、归一化和与水杉自己快捷键的冲突由共享 Rust 判断（msime_client_check_toggle_hotkey），这里只把它的结论换成提示，并补上共享层看不到的那一种冲突：别的程序已经用 RegisterHotKey 占走、或 Windows 自己保留的全局快捷键。

#include "../src/input/ToggleHotkeyChord.h"

#include <iterator>
#include <string>
#include <string_view>

#ifdef _WIN32
#ifndef NOMINMAX
#define NOMINMAX
#endif
#include <windows.h>
#endif

namespace msime::settings::hotkey_recorder {

// 规范写法（"Ctrl+Alt+KeyV"）拆成 RegisterHotKey 要的虚拟键和修饰键位。写法已经由 Rust 归一，这里只认规范名；认不出时 vk 为 0。
struct SystemChord {
  unsigned vk = 0;
  unsigned modifiers = 0; // MOD_ALT 1、MOD_CONTROL 2、MOD_SHIFT 4、MOD_WIN 8
};

inline SystemChord system_chord(std::string_view chord) {
  SystemChord result;
  while (!chord.empty()) {
    const auto plus = chord.find('+');
    const auto part = chord.substr(0, plus);
    if (plus == std::string_view::npos) {
      result.vk = msime::windows::toggle_key_code(part);
      break;
    }
    if (part == "Ctrl") result.modifiers |= 0x0002u;
    else if (part == "Alt") result.modifiers |= 0x0001u;
    else if (part == "Shift") result.modifiers |= 0x0004u;
    else if (part == "Meta") result.modifiers |= 0x0008u;
    else return {};
    chord.remove_prefix(plus + 1);
  }
  return result;
}

// 占用者的稳定标识（ToggleChordOwner::id）换成设置页上那一项的名字；不认识的标识给空串，提示退回不点名的说法。
inline std::wstring owner_name(std::wstring_view owner) {
  struct Name { std::wstring_view id; std::wstring_view name; };
  static constexpr Name names[] = {
      {L"toggle_english_candidates", L"英文候选模式"},
      {L"toggle_full_width", L"全角／半角切换"},
      {L"toggle_punctuation", L"中英文标点切换"},
      {L"toggle_voice_input", L"语音输入开始／结束"},
      {L"enter_quick_phrase", L"快捷短语"},
      {L"add_selected_word", L"选中文字造词"},
      {L"open_cloud_clipboard", L"打开云剪贴板"},
      {L"switch_language_shift", L"Shift 切换中英文"},
      {L"switch_language_ctrl_space", L"Ctrl+空格切换中英文"},
      {L"switch_language_ctrl_alt_space", L"Ctrl+Alt+空格切换中英文"},
      {L"toggle_character_set_ctrl_shift_f", L"Ctrl+Shift+F 繁简切换"},
      {L"toggle_japanese_ctrl_shift_j", L"Ctrl+Shift+J 中日切换"},
      {L"toggle_fullwidth_option_shift_h", L"Alt+Shift+H 全半角切换"},
      {L"macos_screen_keyboard", L"屏幕键盘"},
      {L"voice_hotkey", L"Ctrl+F9 切换语音"},
      {L"macos_maintenance", L"输入法维护快捷键"},
      {L"macos_candidate_deletion", L"Ctrl+Alt+Shift+数字删除候选"},
  };
  for (const auto &entry : names)
    if (entry.id == owner) return std::wstring(entry.name);
  return {};
}

// 共享层拒绝时的提示：冲突点名占用它的那一项。
inline std::wstring rejection_message(std::wstring_view kind, std::wstring_view owner) {
  if (kind != L"conflict") return L"无法识别的组合键";
  if (owner == L"editing_shortcut") return L"这是复制、粘贴、剪切、撤销或全选的快捷键，请换一个组合键";
  const auto name = owner_name(owner);
  return name.empty() ? std::wstring(L"与现有快捷键冲突，请换一个组合键")
                      : L"与「" + name + L"」冲突，请换一个组合键";
}

inline constexpr std::wstring_view system_conflict_message =
    L"这个组合键已被系统或其他程序占用，请换一个组合键";

inline constexpr std::wstring_view altgr_character_message =
    L"在已安装的键盘布局里，这个组合键是 AltGr 打字，请换一个组合键";

// 要不要问布局：只有 Ctrl+Alt、不带 Win 的组合键可能是 AltGr（Windows 把 AltGr 报成 Ctrl+Alt）。
inline bool may_be_altgr(const SystemChord &chord) {
  return chord.vk != 0 && (chord.modifiers & 0x0003u) == 0x0003u && (chord.modifiers & 0x0008u) == 0;
}

#ifdef _WIN32
// 试着把组合键注册成本进程的全局热键：注册不上说明已被别的程序占用，或是 Windows 保留的组合键；注册上了立刻注销。这只是保存前的检查，输入法本身不注册全局热键，快捷键仍只在水杉是当前输入法时由输入法的按键路径认。认不出的写法不算冲突，交给共享层的结论。
inline bool system_hotkey_taken(std::string_view chord) {
  const auto parsed = system_chord(chord);
  if (!parsed.vk) return false;
  constexpr int probe = 0xBFFE; // 应用可用的热键 id 是 0x0000-0xBFFF
  if (RegisterHotKey(nullptr, probe, parsed.modifiers | MOD_NOREPEAT, parsed.vk)) {
    UnregisterHotKey(nullptr, probe);
    return false;
  }
  return true;
}

// 这个组合键在已安装的某个键盘布局上是不是 AltGr 打字：Ctrl+Alt（加上组合里的 Shift）按出可打印字符或死键。输入法按当时的布局认（tsf/Global/CloudClipboardHotkeyPolicy.h），布局随时可能切换，所以录键时每个已安装的布局都问一遍，只要有一个会按出字符就不让保存，免得匈牙利布局的 AltGr+V（@）、波兰布局的 AltGr+A（ą）被吃掉。ToUnicodeEx 的 0x4 标志不改动死键状态；不认这个标志的旧系统上问一次可能吃掉设置窗口自己的一个死键，这里是录键，不影响打字。
inline bool altgr_types_character(std::string_view chord) {
  const auto parsed = system_chord(chord);
  if (!may_be_altgr(parsed)) return false;
  BYTE state[256]{};
  state[VK_CONTROL] = state[VK_LCONTROL] = 0x80;
  state[VK_MENU] = state[VK_RMENU] = 0x80;
  if (parsed.modifiers & 0x0004u) state[VK_SHIFT] = state[VK_LSHIFT] = 0x80;
  HKL layouts[64]{};
  const int count = GetKeyboardLayoutList(static_cast<int>(std::size(layouts)), layouts);
  for (int index = 0; index < count; ++index) {
    const UINT scan = MapVirtualKeyExW(parsed.vk, MAPVK_VK_TO_VSC, layouts[index]);
    wchar_t buffer[4]{};
    const int produced = ToUnicodeEx(parsed.vk, scan, state, buffer, static_cast<int>(std::size(buffer)), 0x4,
                                     layouts[index]);
    if (produced < 0 || (produced > 0 && buffer[0] > 0x20 && buffer[0] != 0x7F)) return true;
  }
  return false;
}
#endif

} // namespace msime::settings::hotkey_recorder
