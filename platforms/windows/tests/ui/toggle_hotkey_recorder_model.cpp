// 原生设置页录键控件的提示文字与系统热键检查（#11677）。
#include "../../settings/ToggleHotkeyRecorderModel.h"
#include <cstdio>
#include <stdexcept>
#include <string>

using namespace msime::settings::hotkey_recorder;
void require_at(bool value, int line) {
  if (!value)
    throw std::runtime_error("Toggle hotkey recorder test failed at line " + std::to_string(line));
}
#define require(...) require_at((__VA_ARGS__), __LINE__)

int main() {
  try {
    // 规范写法拆成 RegisterHotKey 的修饰键位和虚拟键。
    const auto chord = system_chord("Ctrl+Alt+KeyV");
    require(chord.vk == 'V' && chord.modifiers == (0x0002u | 0x0001u));
    const auto meta = system_chord("Shift+Meta+F7");
    require(meta.vk == 0x76 && meta.modifiers == (0x0004u | 0x0008u));
    require(system_chord("Ctrl+Period").vk == 0xBE);
    require(system_chord("").vk == 0);
    require(system_chord("Ctrl+Banana").vk == 0);
    require(system_chord("Hyper+KeyV").vk == 0);

    // 共享层的冲突点名占用者；认不出的占用者和写法错误各有自己的说法。
    require(rejection_message(L"conflict", L"toggle_punctuation") == L"与「中英文标点切换」冲突，请换一个组合键");
    require(rejection_message(L"conflict", L"enter_quick_phrase") == L"与「快捷短语」冲突，请换一个组合键");
    require(rejection_message(L"conflict", L"someday_new_owner") == L"与现有快捷键冲突，请换一个组合键");
    require(rejection_message(L"invalid", L"") == L"无法识别的组合键");
    require(owner_name(L"open_cloud_clipboard") == L"打开云剪贴板");
    require(owner_name(L"add_selected_word") == L"选中文字造词");
    require(rejection_message(L"conflict", L"editing_shortcut") == L"这是复制、粘贴、剪切、撤销或全选的快捷键，请换一个组合键");
    require(rejection_message(L"conflict", L"macos_candidate_deletion") == L"与「Ctrl+Alt+Shift+数字删除候选」冲突，请换一个组合键");

    // 只有 Ctrl+Alt、不带 Win 的组合键可能是 AltGr。
    require(may_be_altgr(system_chord("Ctrl+Alt+KeyV")));
    require(may_be_altgr(system_chord("Ctrl+Alt+Shift+KeyV")));
    require(!may_be_altgr(system_chord("Ctrl+Shift+KeyV")));
    require(!may_be_altgr(system_chord("Ctrl+Alt+Meta+KeyV")));
    require(!may_be_altgr(system_chord("Ctrl+Alt+Banana")));

#ifdef _WIN32
    // 本进程先占住一个组合键，再检查同一个组合键就算被占用；放开之后不再算。
    constexpr int held = 0x1234;
    if (RegisterHotKey(nullptr, held, MOD_CONTROL | MOD_ALT | MOD_SHIFT | MOD_NOREPEAT, VK_F11)) {
      require(system_hotkey_taken("Ctrl+Alt+Shift+F11"));
      UnregisterHotKey(nullptr, held);
      require(!system_hotkey_taken("Ctrl+Alt+Shift+F11"));
    }
    require(!system_hotkey_taken("Ctrl+Banana"));
    // 不是 Ctrl+Alt 的组合键不问布局；美式布局上 Ctrl+Alt+F7 不按出字符。
    require(!altgr_types_character("Ctrl+Shift+KeyV"));
    require(!altgr_types_character("Ctrl+Alt+F7"));
#endif
    std::puts("toggle hotkey recorder: owner names, system hotkey probe");
    return 0;
  } catch (const std::exception &error) {
    std::fprintf(stderr, "%s\n", error.what());
    return 1;
  }
}
