#pragma once
#include "KeyEvent.h"
#include "NavigationPolicy.h"
#include <string_view>

namespace msime::windows {
// Native routing only, not translation. Resolve input separators, Unicode
// selection and word-to-character priority before calling this predicate.
// 日语组字时，裸减号用于长音；有候选且开启翻页时，裸等号留给导航。
// 韩文从不在标点上翻页，所以那里每个 ASCII 标点键都是标点，包括 '-' '=' '[' ']' ',' '.'，不论汉字列表是否打开：引擎关闭列表，把标点以半角写在当前音节之后，和其他宿主一样。列表用 Page Up/Down 和方向键翻页（KoreanHanjaKey.h）。注音、越南文和藏文也进入相同分支：它们都不在标点上翻页，注音拼写注音符号的键和藏文的威利拼写符号在问到这里之前已经被 `edit_kind` 当作输入。
inline bool candidate_punctuation(const FanyImeNamedpipeData &packet,
                                  const NavigationBindings &bindings,
                                  int input_scheme = scheme::Quanpin,
                                  bool has_candidates = true) {
  if (translate_key(packet).kind != KeyKind::Character)
    return false;
  if (!scheme::UsesChinesePunctuation(input_scheme) || scheme::OpensCandidateList(input_scheme))
    return packet.wch >= 0x21 && packet.wch <= 0x7E &&
           !((packet.wch >= '0' && packet.wch <= '9') ||
             (packet.wch >= 'A' && packet.wch <= 'Z') ||
             (packet.wch >= 'a' && packet.wch <= 'z'));
  switch (packet.keycode) {
  case 0xBD:
  case 0xBB:
    if (input_scheme == scheme::Japanese) {
      if (has_candidates && bindings.minus_equal && PipeMetadata::key_modifiers(packet.modifiers_down) == 0 &&
          scheme::JapaneseEqualKey(packet.keycode, packet.wch))
        return false;
      return packet.wch == '_' || packet.wch == '=' || packet.wch == '+';
    }
    return false;
  case 0x6D:
  case 0x6B:
    return false;
  case 0xBC:
  case 0xBE:
    if (bindings.comma_period)
      return false;
    break;
  case 0xDB:
  case 0xDD:
    if (bindings.brackets)
      return false;
    break;
  }
  constexpr std::string_view characters = "`!@#$%^&*()[]\\;:'\",<>.?";
  return packet.wch <= 127 && characters.find(static_cast<char>(packet.wch)) !=
                                  std::string_view::npos;
}

// The ASCII mark that follows the highlighted candidate literally, or 0 when the key's punctuation is translated as usual. The numpad arithmetic keys and '/' stay literal and the numpad decimal is always '.', so an expression or a path typed right after a candidate does not become Chinese punctuation (reference 1d2431ad). The numpad '+' and '-' are arithmetic, not the paging keys candidate_punctuation excludes. Only meaningful while composing: the caller routes these keys here only then.
inline char literal_candidate_punctuation(const FanyImeNamedpipeData &packet) {
  if (translate_key(packet).kind != KeyKind::Character)
    return 0;
  switch (packet.keycode) {
  case 0x6B:
    return '+';
  case 0x6D:
    return '-';
  case 0x6E:
    return '.';
  case 0x6F:
    return '/';
  }
  return packet.wch == '/' ? '/' : 0;
}
} // namespace msime::windows
