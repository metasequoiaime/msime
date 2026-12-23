#pragma once

#include <cstddef>
#include <string>
#include <string_view>
#include <vector>
#include <optional>

namespace msime::mac {

// Tracks only closing marks inserted by this host, so a later key can skip
// one without consuming text that belonged to the document already.
class PairedPunctuationTracker {
 public:
  static constexpr std::size_t kMaxDepth = 16;

  void clear() { closings_.clear(); }
  bool empty() const { return closings_.empty(); }
  std::size_t size() const { return closings_.size(); }

  void push(std::string closing) {
    if (closing.empty()) return;
    if (closings_.size() == kMaxDepth) closings_.erase(closings_.begin());
    closings_.push_back(std::move(closing));
  }

  bool matches(std::string_view closing) const {
    return !closings_.empty() && closings_.back() == closing;
  }

  bool consume(std::string_view closing, std::string_view following,
               bool followingKnown, bool modifiersAllowed = true) {
    if (!modifiersAllowed || closings_.empty() || closings_.back() != closing) return false;
    if (!followingKnown || following != closing) { clear(); return false; }
    closings_.pop_back();
    return true;
  }

 private:
  std::vector<std::string> closings_;
};

// 这个键能跨过的后半个。引号和方头括号有两组字（quote_style、bracket_style），样式可能在一对还开着时换掉，所以按 tracker 栈顶挑：栈顶是其中之一就给它，否则给缺省那个。
inline std::optional<std::string> paired_closing_for_key(char key, bool fullwidth,
                                                         const PairedPunctuationTracker &tracker) {
  const auto either = [&tracker](const char *first, const char *second) -> std::string {
    return tracker.matches(second) ? second : first;
  };
  switch (key) {
    case '"': return either("”", "』");
    case '\'': return either("’", "」");
    case ')': return std::string("）");
    case ']': return either("】", "〗");
    case '}': return fullwidth ? std::string("｝") : std::string("}");
    case '>': return std::string("〉");
    default: return std::nullopt;
  }
}

inline bool paired_closing_modifiers_allowed(unsigned long long flags,
                                             unsigned long long control,
                                             unsigned long long option,
                                             unsigned long long command) {
  return (flags & (control | option | command)) == 0;
}

inline bool paired_closing_should_skip(PairedPunctuationTracker &tracker,
                                       std::string_view closing,
                                       std::string_view following,
                                       bool followingKnown,
                                       unsigned long long flags,
                                       unsigned long long control,
                                       unsigned long long option,
                                       unsigned long long command) {
  return tracker.consume(closing, following, followingKnown,
                         paired_closing_modifiers_allowed(flags, control, option, command));
}

// 补出的后半个还以标记文字留在光标后面时，应用自己处理一个键之前先怎么收尾。
enum class PendingClosingKeyAction {
  None,             // 不动：普通字符照旧写在这一对中间
  Drop,             // 去掉后半个，键交给应用（退格接着删掉前半个，空的一对一起消失）
  DropAndConsume,   // 去掉后半个，键到此为止（向前删除删的就是它）
  Commit,           // 后半个上屏，键交给应用
  CommitAndConsume  // 后半个上屏，键到此为止（右方向键跨过它，光标正好落在它后面）
};

// 只有输入法没有接下的按键才来问。应用在标记文字还没结束时收到编辑键、换行或导航键，行为由它自己定：Word 会把退格当成 U+007F 写进正文（#12545）。所以这些键交出去之前标记文字必须已经结束。带修饰键的退格、向前删除和右方向键按词或按行走，不是只针对这一个字，一律先上屏。
inline PendingClosingKeyAction pending_closing_key_action(unsigned short keyCode, char32_t character,
                                                          bool modified) {
  constexpr unsigned short kBackspace = 51, kForwardDelete = 117, kRightArrow = 124;
  if (!modified && keyCode == kBackspace) return PendingClosingKeyAction::Drop;
  if (!modified && keyCode == kForwardDelete) return PendingClosingKeyAction::DropAndConsume;
  if (!modified && keyCode == kRightArrow) return PendingClosingKeyAction::CommitAndConsume;
  // 控制字符，以及 AppKit 给方向键、翻页键和 F 键的私有区字符（NSUpArrowFunctionKey 起）。
  const bool control = character != 0 && (character < 0x20 || character == 0x7F);
  const bool function = character >= 0xF700 && character <= 0xF8FF;
  return control || function ? PendingClosingKeyAction::Commit : PendingClosingKeyAction::None;
}

}  // namespace msime::mac
