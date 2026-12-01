import Foundation

/// 组合键的写法与认键，契约是 client-core 的 `KeyChord`：修饰键按 Ctrl、Alt、Shift、Meta 的顺序，主键用规范名（KeyA–KeyZ、Digit0–Digit9、F1–F12、Space 和十一个标点键）。写法的解析和校验只在 Rust 一侧，这里只负责把按下的键写成规范写法、把存着的写法画成按键符号。
///
/// 主键的认法与输入法认键的 `platforms/macos/src/input/ToggleHotkeys.h` 相同：可打印主键按当前布局去掉修饰后打出的字符认（Dvorak 上 E 位打出句号就是 Period），空格、功能键和打不出 ASCII 字符的布局按 ANSI 键位认。
enum HotkeyChord {
  struct Key {
    let name: String
    /// ANSI 键位的 keyCode。
    let keyCode: UInt16
    /// 美式布局上不带修饰打出的字符；空格和功能键没有。
    let character: Character?
    /// 画在录制框里的样子。
    let label: String
  }

  static let keys: [Key] = {
    var keys: [Key] = []
    let letters: [(Character, UInt16)] = [
      ("a", 0), ("b", 11), ("c", 8), ("d", 2), ("e", 14), ("f", 3), ("g", 5), ("h", 4), ("i", 34), ("j", 38), ("k", 40), ("l", 37), ("m", 46),
      ("n", 45), ("o", 31), ("p", 35), ("q", 12), ("r", 15), ("s", 1), ("t", 17), ("u", 32), ("v", 9), ("w", 13), ("x", 7), ("y", 16), ("z", 6),
    ]
    for (letter, code) in letters {
      let upper = String(letter).uppercased()
      keys.append(Key(name: "Key" + upper, keyCode: code, character: letter, label: upper))
    }
    let digits: [(Character, UInt16)] = [("1", 18), ("2", 19), ("3", 20), ("4", 21), ("5", 23), ("6", 22), ("7", 26), ("8", 28), ("9", 25), ("0", 29)]
    for (digit, code) in digits { keys.append(Key(name: "Digit\(digit)", keyCode: code, character: digit, label: String(digit))) }
    let functions: [UInt16] = [122, 120, 99, 118, 96, 97, 98, 100, 101, 109, 103, 111]
    for (index, code) in functions.enumerated() { keys.append(Key(name: "F\(index + 1)", keyCode: code, character: nil, label: "F\(index + 1)")) }
    keys.append(Key(name: "Space", keyCode: 49, character: nil, label: "Space"))
    let punctuation: [(String, UInt16, Character)] = [
      ("Semicolon", 41, ";"), ("Equal", 24, "="), ("Comma", 43, ","), ("Minus", 27, "-"), ("Period", 47, "."), ("Slash", 44, "/"),
      ("Backquote", 50, "`"), ("BracketLeft", 33, "["), ("Backslash", 42, "\\"), ("BracketRight", 30, "]"), ("Quote", 39, "'"),
    ]
    for (name, code, character) in punctuation { keys.append(Key(name: name, keyCode: code, character: character, label: String(character))) }
    return keys
  }()

  /// 按下的键的规范主键名；不在主键表里的物理键（方向键、小键盘、回车等）和布局打出表外字符时为 nil。`character` 是当前布局去掉全部修饰后打出的字符。
  static func keyName(keyCode: UInt16, character: String?) -> String? {
    guard let physical = keys.first(where: { $0.keyCode == keyCode }) else { return nil }
    guard physical.character != nil else { return physical.name }
    guard let scalar = character?.unicodeScalars.first, character?.unicodeScalars.count == 1 else { return physical.name }
    let lowered = Character(String(scalar).lowercased())
    if scalar.value > 0x20 && scalar.value < 0x7f {
      return keys.first { $0.character == lowered }?.name
    }
    return physical.name
  }

  /// 规范写法，例如 `Ctrl+Alt+KeyW`。
  static func text(key: String, control: Bool, option: Bool, shift: Bool, command: Bool) -> String {
    var parts: [String] = []
    if control { parts.append("Ctrl") }
    if option { parts.append("Alt") }
    if shift { parts.append("Shift") }
    if command { parts.append("Meta") }
    parts.append(key)
    return parts.joined(separator: "+")
  }

  /// 存着的写法画成 macOS 的按键符号，例如 `Ctrl+Alt+KeyW` 画成 `⌃⌥W`；认不出的部分原样保留。
  static func display(_ chord: String) -> String {
    let symbols = ["Ctrl": "⌃", "Alt": "⌥", "Shift": "⇧", "Meta": "⌘"]
    let parts = chord.split(separator: "+").map(String.init)
    guard let main = parts.last else { return chord }
    let modifiers = parts.dropLast().map { symbols[$0] ?? $0 + "+" }.joined()
    return modifiers + (keys.first { $0.name == main }?.label ?? main)
  }
}
