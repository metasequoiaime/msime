#pragma once

#include "AltGrKeyPolicy.h"

namespace Global
{
// 打开云剪贴板面板的快捷键（共享偏好 `keybindings.open_cloud_clipboard`，#11677）在 TIP 一侧的认键规则。写法只在 Rust 里解析（msime_client_toggle_hotkey_chords），这里只拿解码后的虚拟键和四个修饰键。缺省不绑定（vk 为 0）。
struct CloudClipboardChord
{
    unsigned vk = 0;
    bool ctrl = false;
    bool alt = false;
    bool shift = false;
    bool win = false;
};

// 每次按下都会走到这里，先用修饰键挡掉打字：共享层要求这个快捷键至少带 Ctrl、Alt 或 Win，没有这几个键时不必去读偏好。
constexpr bool MayBeCloudClipboardChord(bool ctrl, bool alt, bool win)
{
    return ctrl || alt || win;
}

// 主键和四个修饰键都要相同才算命中，多按或少按一个修饰键都交给应用。
constexpr bool CloudClipboardChordMatches(const CloudClipboardChord &chord, unsigned vk, bool ctrl, bool alt, bool shift,
                                          bool win)
{
    return chord.vk != 0 && chord.vk == vk && chord.ctrl == ctrl && chord.alt == alt && chord.shift == shift &&
           chord.win == win;
}

// 命中的组合键在当前键盘布局上是不是 AltGr 打字。AltGr 报成 Ctrl+Alt，按 AltGrKeyPolicy.h 的规则，Ctrl+Alt（不带 Win）按出可打印字符就是打字：匈牙利布局的 AltGr+V 打 @，波兰布局的 AltGr+A、AltGr+E 打 ą、ę。`produced` 是布局查询的返回值（1 一个字符，负数是死键，0 没有字符），`character` 是按出的字符。死键也是打字：它等着和下一个键合成字符。这时组合键交给应用，不打开面板。
inline bool CloudClipboardChordTypesCharacter(bool ctrl, bool alt, bool win, int produced, wchar_t character)
{
    if (!ctrl || !alt || win)
        return false;
    return produced < 0 || (produced == 1 && IsAltGrCharacter(0b110u, character));
}

// TIP 吃下这个组合键的全部前提：Server 协商到了 CloudClipboardShortcut（旧 Server 不认这个事件，组合键交给应用），键盘没停用（密码框和没有可编辑焦点时停用），也不在安全桌面上。
constexpr bool CloudClipboardHotkeyAllowed(bool negotiated, bool keyboardDisabled, bool secureMode)
{
    return negotiated && !keyboardDisabled && !secureMode;
}
} // namespace Global
