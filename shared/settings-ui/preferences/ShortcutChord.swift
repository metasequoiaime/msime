import Foundation

/// 原生设置页录快捷键用到的写法：按下的键 → `crates/client-core/src/key_chord.rs` 的规范主键名，以及规范写法 → 界面上显示的符号。写法的校验、归一和冲突判定只在 Rust 里（`msime_client_check_toggle_hotkey`），这里只负责把事件拼成 Rust 认得的串。
enum ShortcutChord {
  /// 主键盘上能当主键的物理键（ANSI keyCode），与 `platforms/macos/src/input/ToggleHotkeys.h` 的 `kToggleChordKeyCodes` 一致；数字小键盘不在里面，免得小键盘的字符冒充主键盘的绑定。
  private static let physicalKeys: [UInt16: String] = [
    0: "KeyA", 11: "KeyB", 8: "KeyC", 2: "KeyD", 14: "KeyE", 3: "KeyF", 5: "KeyG", 4: "KeyH", 34: "KeyI",
    38: "KeyJ", 40: "KeyK", 37: "KeyL", 46: "KeyM", 45: "KeyN", 31: "KeyO", 35: "KeyP", 12: "KeyQ", 15: "KeyR",
    1: "KeyS", 17: "KeyT", 32: "KeyU", 9: "KeyV", 13: "KeyW", 7: "KeyX", 16: "KeyY", 6: "KeyZ",
    18: "Digit1", 19: "Digit2", 20: "Digit3", 21: "Digit4", 23: "Digit5", 22: "Digit6", 26: "Digit7", 28: "Digit8",
    25: "Digit9", 29: "Digit0",
    122: "F1", 120: "F2", 99: "F3", 118: "F4", 96: "F5", 97: "F6", 98: "F7", 100: "F8", 101: "F9", 109: "F10",
    103: "F11", 111: "F12",
    49: "Space", 41: "Semicolon", 24: "Equal", 43: "Comma", 27: "Minus", 47: "Period", 44: "Slash", 50: "Backquote",
    33: "BracketLeft", 42: "Backslash", 30: "BracketRight", 39: "Quote",
  ]

  /// 可打印主键按当前布局的无修饰字符认，与输入法认键（`ToggleKeyNameForEvent`）相同。
  private static let printable: [Character: String] = [
    ";": "Semicolon", "=": "Equal", ",": "Comma", "-": "Minus", ".": "Period", "/": "Slash", "`": "Backquote",
    "[": "BracketLeft", "\\": "Backslash", "]": "BracketRight", "'": "Quote",
  ]

  /// 一次按键的规范主键名；`character` 是去掉全部修饰键后的布局字符。不能当主键的键（修饰键、方向键、小键盘）为 nil。
  static func keyName(keyCode: UInt16, character: String?) -> String? {
    guard let physical = physicalKeys[keyCode] else { return nil }
    // 空格和功能键不随布局变，按位置认。
    if !physical.hasPrefix("Key") && !physical.hasPrefix("Digit") && !printable.values.contains(physical) {
      return physical
    }
    guard let character = character?.lowercased(), character.count == 1, let first = character.first,
          let scalar = first.unicodeScalars.first, scalar.value > 0x20, scalar.value < 0x7f else { return physical }
    if first >= "a" && first <= "z" { return "Key" + first.uppercased() }
    if first >= "0" && first <= "9" { return "Digit" + String(first) }
    return printable[first]
  }

  /// 修饰键加主键拼成的写法，顺序与 Rust 的规范形相同。
  static func text(key: String, control: Bool, option: Bool, shift: Bool, command: Bool) -> String {
    var parts: [String] = []
    if control { parts.append("Ctrl") }
    if option { parts.append("Alt") }
    if shift { parts.append("Shift") }
    if command { parts.append("Meta") }
    parts.append(key)
    return parts.joined(separator: "+")
  }

  private static let keySymbols: [String: String] = [
    "Space": "空格", "Semicolon": ";", "Equal": "=", "Comma": ",", "Minus": "-", "Period": ".", "Slash": "/",
    "Backquote": "`", "BracketLeft": "[", "Backslash": "\\", "BracketRight": "]", "Quote": "'",
  ]

  /// 规范写法在 macOS 上的显示：`Ctrl+Alt+KeyV` → `⌃⌥V`。空串为 nil。
  static func display(_ chord: String) -> String? {
    let parts = chord.split(separator: "+").map(String.init)
    guard let key = parts.last, !key.isEmpty else { return nil }
    var shown = ""
    for modifier in parts.dropLast() {
      switch modifier {
      case "Ctrl": shown += "⌃"
      case "Alt": shown += "⌥"
      case "Shift": shown += "⇧"
      case "Meta": shown += "⌘"
      default: shown += modifier + "+"
      }
    }
    if key.hasPrefix("Key"), key.count == 4 { return shown + key.dropFirst(3) }
    if key.hasPrefix("Digit"), key.count == 6 { return shown + key.dropFirst(5) }
    return shown + (keySymbols[key] ?? key)
  }

  /// `msime_client_check_toggle_hotkey` 回的占用者标识 → 界面上的名字，与 `packages/ui` 的 `OWNER_LABELS` 用词相同。
  static func ownerName(_ owner: String) -> String {
    switch owner {
    case "toggle_english_candidates": return "中英切换（英文候选模式）"
    case "toggle_full_width": return "全角 / 半角切换"
    case "toggle_punctuation": return "中英文标点切换"
    case "toggle_voice_input": return "语音输入开始／结束"
    case "enter_quick_phrase": return "快捷短语附加快捷键"
    case "add_selected_word": return "选中文字造词"
    case "open_cloud_clipboard": return "打开云剪贴板"
    case "open_local_clipboard": return "打开本地剪贴板"
    case "switch_language_shift": return "Shift+Space 中英文切换"
    case "switch_language_ctrl_space": return "Ctrl+Space 中英文切换"
    case "switch_language_ctrl_alt_space": return "Ctrl+Option+Space 中英文切换"
    case "toggle_character_set_ctrl_shift_f": return "Ctrl+Shift+F 简繁切换"
    case "toggle_japanese_ctrl_shift_j": return "Ctrl+Shift+J 中日切换"
    case "toggle_fullwidth_option_shift_h": return "Option+Shift+H 全角 / 半角切换"
    case "macos_screen_keyboard": return "屏幕键盘快捷键"
    case "voice_hotkey": return "语音输入快捷键"
    case "macos_maintenance": return "macOS 维护快捷键"
    case "macos_candidate_deletion": return "Control+Option+Shift+数字 删除候选"
    default: return owner
    }
  }

  /// 试写不通过时显示的错误。
  static func rejection(_ check: ToggleHotkeyCheck) -> String? {
    switch check {
    case .accepted: return nil
    case .invalid: return "要带上 Control、Option 或 Command"
    case .conflict(owner: "editing_shortcut"): return "这是复制、粘贴、剪切、撤销或全选的快捷键，请换一个组合键"
    case .conflict(let owner): return "与水杉的「\(ownerName(owner))」相同，请换一个组合键"
    case .systemConflict: return "已被系统或其他应用的快捷键占用，请换一个组合键"
    case .failed: return NativeSettingsSaveFailure.message
    }
  }
}
