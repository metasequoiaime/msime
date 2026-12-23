#include <cassert>
#include "../../src/core/PairedPunctuation.h"

int main() {
  msime::mac::PairedPunctuationTracker tracker;
  tracker.push("）");
  tracker.push("】");
  assert(tracker.size() == 2);
  assert(!msime::mac::paired_closing_should_skip(tracker, "】", "】", true, 1, 1, 2, 4));
  assert(tracker.size() == 2);
  assert(msime::mac::paired_closing_should_skip(tracker, "】", "】", true, 0, 1, 2, 4));
  assert(tracker.size() == 1);
  assert(!msime::mac::paired_closing_should_skip(tracker, "）", "", false, 0, 1, 2, 4));
  assert(tracker.empty());

  // 引号和方头括号的两组字：栈顶是哪一组的后半个，这个键就跨过哪一个。
  assert(msime::mac::paired_closing_for_key('"', false, tracker) == "”");
  assert(msime::mac::paired_closing_for_key('\'', false, tracker) == "’");
  assert(msime::mac::paired_closing_for_key(']', false, tracker) == "】");
  assert(msime::mac::paired_closing_for_key('}', true, tracker) == "｝");
  assert(!msime::mac::paired_closing_for_key(',', false, tracker));
  tracker.push("」");
  assert(msime::mac::paired_closing_for_key('\'', false, tracker) == "」");
  assert(msime::mac::paired_closing_for_key('"', false, tracker) == "”");
  tracker.push("〗");
  assert(msime::mac::paired_closing_for_key(']', false, tracker) == "〗");
  assert(msime::mac::paired_closing_should_skip(tracker, "〗", "〗", true, 0, 1, 2, 4));
  tracker.push("』");
  assert(msime::mac::paired_closing_for_key('"', false, tracker) == "』");
  assert(msime::mac::paired_closing_should_skip(tracker, "』", "』", true, 0, 1, 2, 4));
  assert(msime::mac::paired_closing_should_skip(tracker, "」", "」", true, 0, 1, 2, 4));
  assert(tracker.empty());

  // 待补的后半个标点还是标记文字时，编辑键、换行和导航键先让它收尾，应用不会在标记文字里收到它们（#12545）。
  using Action = msime::mac::PendingClosingKeyAction;
  using msime::mac::pending_closing_key_action;
  assert(pending_closing_key_action(51, 0x7F, false) == Action::Drop);
  assert(pending_closing_key_action(51, 0x7F, true) == Action::Commit);
  assert(pending_closing_key_action(117, 0xF728, false) == Action::DropAndConsume);
  assert(pending_closing_key_action(117, 0xF728, true) == Action::Commit);
  assert(pending_closing_key_action(124, 0xF703, false) == Action::CommitAndConsume);
  assert(pending_closing_key_action(124, 0xF703, true) == Action::Commit);
  for (const char32_t character : {U'\r', U'\t', char32_t{0x03}, char32_t{0x01}, char32_t{0xF700}, char32_t{0xF702}, char32_t{0xF729}, char32_t{0xF72D}})
    assert(pending_closing_key_action(0, character, false) == Action::Commit);
  // 普通字符照旧写在这一对中间；没有字符的死键不动它。
  for (const char32_t character : {U'a', U'1', U' ', U'。', char32_t{0}})
    assert(pending_closing_key_action(0, character, false) == Action::None);
}
