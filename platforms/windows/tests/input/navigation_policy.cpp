#include "../../src/input/NavigationPolicy.h"
#include <cassert>
int main() {
  FanyImeNamedpipeData packet{};
  packet.event_type = FanyImePipeEventType::KeyEvent;
  packet.keycode = 0xBD;
  msime::windows::NavigationBindings bindings{true, false, false, false, false, false, false};
  assert(msime::windows::navigation_action(packet, bindings, false).has_value());
  using namespace msime::windows;
  assert(!navigation_action(packet, bindings, false, scheme::Japanese));
  packet.keycode = 0xBB;
  packet.wch = '=';
  const auto equal = navigation_action(packet, bindings, false, scheme::Japanese);
  assert(equal && equal->command == static_cast<uint32_t>(MSIME_NEXT_PAGE) && equal->reply == NavigationReply::NextPage);
  for (int other : {scheme::Korean, scheme::Zhuyin, scheme::Vietnamese, scheme::Tibetan})
    assert(!navigation_action(packet, bindings, false, other));
  packet.modifiers_down = 1;
  packet.wch = '+';
  assert(!navigation_action(packet, bindings, false, scheme::Japanese));

  msime::windows::NavigationBindings tab_bindings{};
  tab_bindings.tab = true;
  packet.keycode = 0x09;
  packet.modifiers_down = 0;
  const auto next = msime::windows::navigation_action(packet, tab_bindings, false);
  assert(next && next->reply == msime::windows::NavigationReply::NextPage);
  packet.modifiers_down = 1;
  const auto previous = msime::windows::navigation_action(packet, tab_bindings, false);
  assert(previous && previous->reply == msime::windows::NavigationReply::PreviousPage);
  packet.modifiers_down = 2;
  assert(!msime::windows::navigation_action(packet, tab_bindings, false));
  packet.modifiers_down = 4;
  assert(!msime::windows::navigation_action(packet, tab_bindings, false));

  // 共享偏好里存着关的 Tab 和 PageUp/PageDown 不起作用，两组固定开启；其余键组照文档。
  const auto stored = msime::windows::preference_navigation(nlohmann::json{
      {"navigation",
       {{"minus_equal", false},
        {"comma_period", true},
        {"brackets", false},
        {"tab", false},
        {"page_up_down", false},
        {"arrows", false}}}});
  assert(stored.tab && stored.page_up_down && !stored.tab_moves_candidate);
  assert(!stored.minus_equal && stored.comma_period && !stored.brackets && !stored.arrows);
  packet.modifiers_down = 0;
  packet.keycode = 0x21;
  assert(msime::windows::navigation_action(packet, stored, false)->reply ==
         msime::windows::NavigationReply::PreviousPage);
  packet.keycode = 0x09;
  assert(msime::windows::navigation_action(packet, stored, false)->reply ==
         msime::windows::NavigationReply::NextPage);

  auto moving = stored;
  moving.tab_moves_candidate = true;
  assert(navigation_action(packet, moving, false)->reply == NavigationReply::NextPage);
  packet.modifiers_down = PipeMetadata::CandidateActive;
  const auto next_candidate = navigation_action(packet, moving, false);
  assert(next_candidate && next_candidate->command == static_cast<uint32_t>(MSIME_NEXT_CANDIDATE) &&
         next_candidate->reply == NavigationReply::NextCandidate);
  packet.modifiers_down |= 1u;
  const auto previous_candidate = navigation_action(packet, moving, false);
  assert(previous_candidate && previous_candidate->command == static_cast<uint32_t>(MSIME_PREVIOUS_CANDIDATE) &&
         previous_candidate->reply == NavigationReply::PreviousCandidate);
  packet.modifiers_down |= 2u;
  assert(!navigation_action(packet, moving, false));
}
