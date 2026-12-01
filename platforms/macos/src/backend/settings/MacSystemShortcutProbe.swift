import Carbon
import Foundation

/// 录快捷键时查 macOS 能看出来的占用（#11677）：「系统设置 > 键盘 > 键盘快捷键」里开着的系统快捷键，以及别的应用用 `RegisterEventHotKey` 注册的全局快捷键。应用菜单里的快捷键和只在某个应用里监听的按键系统不登记，查不到。
enum MacSystemShortcutProbe {
  /// 空格和功能键按位置认（ANSI keyCode），与 `platforms/macos/src/input/ToggleHotkeys.h` 相同。
  private static let positional: [String: UInt32] = [
    "Space": 49, "F1": 122, "F2": 120, "F3": 99, "F4": 118, "F5": 96, "F6": 97, "F7": 98, "F8": 100, "F9": 101,
    "F10": 109, "F11": 103, "F12": 111,
  ]
  private static let characters: [String: Character] = [
    "Semicolon": ";", "Equal": "=", "Comma": ",", "Minus": "-", "Period": ".", "Slash": "/", "Backquote": "`",
    "BracketLeft": "[", "Backslash": "\\", "BracketRight": "]", "Quote": "'",
  ]
  /// Carbon 修饰键里的四个：cmdKey、shiftKey、optionKey、controlKey。系统快捷键表里功能键还会带 Fn 等位，比较时去掉。
  private static let modifierMask: UInt32 = UInt32(cmdKey | shiftKey | optionKey | controlKey)

  /// `chord` 是 Rust 的规范写法（`Ctrl+Alt+KeyV`）；认不出键位时不算占用。
  static func conflicts(_ chord: String) -> Bool {
    guard let (code, modifiers) = carbonKey(chord) else { return false }
    return symbolicHotKeyTaken(code: code, modifiers: modifiers) || registeredElsewhere(code: code, modifiers: modifiers)
  }

  static func carbonKey(_ chord: String) -> (UInt32, UInt32)? {
    let parts = chord.split(separator: "+").map(String.init)
    guard let key = parts.last else { return nil }
    var modifiers: UInt32 = 0
    for modifier in parts.dropLast() {
      switch modifier {
      case "Ctrl": modifiers |= UInt32(controlKey)
      case "Alt": modifiers |= UInt32(optionKey)
      case "Shift": modifiers |= UInt32(shiftKey)
      case "Meta": modifiers |= UInt32(cmdKey)
      default: return nil
      }
    }
    if let code = positional[key] { return (code, modifiers) }
    let character: Character
    if key.hasPrefix("Key"), key.count == 4, let letter = key.last { character = Character(letter.lowercased()) }
    else if key.hasPrefix("Digit"), key.count == 6, let digit = key.last { character = digit }
    else if let mapped = characters[key] { character = mapped }
    else { return nil }
    guard let code = layoutKeyCode(for: character) else { return nil }
    return (code, modifiers)
  }

  /// 可打印主键按当前键盘布局找键位，与输入法按布局字符认键一致。
  private static func layoutKeyCode(for character: Character) -> UInt32? {
    guard let source = TISCopyCurrentKeyboardLayoutInputSource()?.takeRetainedValue(),
          let pointer = TISGetInputSourceProperty(source, kTISPropertyUnicodeKeyLayoutData) else { return nil }
    let data = Unmanaged<CFData>.fromOpaque(pointer).takeUnretainedValue() as Data
    return data.withUnsafeBytes { raw -> UInt32? in
      guard let layout = raw.baseAddress?.assumingMemoryBound(to: UCKeyboardLayout.self) else { return nil }
      for code in UInt16(0)..<128 {
        var dead: UInt32 = 0
        var length = 0
        var chars = [UniChar](repeating: 0, count: 4)
        let status = UCKeyTranslate(layout, code, UInt16(kUCKeyActionDown), 0, UInt32(LMGetKbdType()),
                                    OptionBits(kUCKeyTranslateNoDeadKeysBit), &dead, chars.count, &length, &chars)
        if status == noErr, length == 1, String(utf16CodeUnits: chars, count: 1) == String(character) { return UInt32(code) }
      }
      return nil
    }
  }

  private static func symbolicHotKeyTaken(code: UInt32, modifiers: UInt32) -> Bool {
    var keys: Unmanaged<CFArray>?
    guard CopySymbolicHotKeys(&keys) == noErr, let array = keys?.takeRetainedValue() as? [[String: Any]] else { return false }
    return array.contains { entry in
      (entry[kHISymbolicHotKeyEnabled as String] as? Bool) == true &&
        (entry[kHISymbolicHotKeyCode as String] as? NSNumber)?.uint32Value == code &&
        ((entry[kHISymbolicHotKeyModifiers as String] as? NSNumber)?.uint32Value ?? 0) & modifierMask == modifiers
    }
  }

  /// 独占注册一次：别的应用已经注册过同一个组合键时系统拒绝（eventHotKeyExistsErr），成功就立刻注销。
  private static func registeredElsewhere(code: UInt32, modifiers: UInt32) -> Bool {
    var reference: EventHotKeyRef?
    let status = RegisterEventHotKey(code, modifiers, EventHotKeyID(signature: 0x4D53_434B, id: 1),
                                     GetApplicationEventTarget(), OptionBits(kEventHotKeyExclusive), &reference)
    if let reference { UnregisterEventHotKey(reference) }
    return status == OSStatus(eventHotKeyExistsErr)
  }
}
