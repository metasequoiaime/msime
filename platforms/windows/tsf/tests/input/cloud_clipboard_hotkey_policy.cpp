// 打开云剪贴板的快捷键（#11677）：TIP 的认键规则、协商位和 Main 事件的契约。
#include "../../Global/CloudClipboardHotkeyPolicy.h"
#include "../../../../../shared/contracts/ipc_negotiation.h"
#include <cstdio>

namespace {
int failures = 0;

void check(bool condition, const char *what) {
    if (!condition) {
        std::fprintf(stderr, "FAIL: %s\n", what);
        ++failures;
    }
}
} // namespace

int main() {
    using namespace Global;
    const CloudClipboardChord unbound{};
    const CloudClipboardChord chord{'V', true, true, false, false};
    check(!CloudClipboardChordMatches(unbound, 0, false, false, false, false), "an unbound shortcut never matches");
    check(!CloudClipboardChordMatches(unbound, 'V', true, true, false, false), "nothing is bound by default");
    check(CloudClipboardChordMatches(chord, 'V', true, true, false, false), "Ctrl+Alt+V opens the panel");
    check(!CloudClipboardChordMatches(chord, 'V', true, true, true, false), "an extra Shift is another shortcut");
    check(!CloudClipboardChordMatches(chord, 'V', true, false, false, false), "Ctrl+V stays the application's paste");
    check(!CloudClipboardChordMatches(chord, 'V', true, true, false, true), "an extra Win is another shortcut");
    check(!CloudClipboardChordMatches(chord, 'C', true, true, false, false), "another key is not the shortcut");

    check(!MayBeCloudClipboardChord(false, false, false), "plain typing never reads the preferences");
    check(MayBeCloudClipboardChord(true, false, false) && MayBeCloudClipboardChord(false, true, false) &&
              MayBeCloudClipboardChord(false, false, true),
          "Ctrl, Alt or Win may start the shortcut");

    check(CloudClipboardChordTypesCharacter(true, true, false, 1, L'@'), "Hungarian AltGr+V types @, not the shortcut");
    check(CloudClipboardChordTypesCharacter(true, true, false, 1, L'\u0105'), "Polish AltGr+A types a with ogonek");
    check(CloudClipboardChordTypesCharacter(true, true, false, -1, L'\0'), "an AltGr dead key waits for the next key");
    check(!CloudClipboardChordTypesCharacter(true, true, false, 0, L'\0'), "Ctrl+Alt+V with no character on US is the shortcut");
    check(!CloudClipboardChordTypesCharacter(true, true, false, 1, L'\x16'), "a control character is not typing");
    check(!CloudClipboardChordTypesCharacter(true, false, false, 1, L'@'), "without Alt it is no AltGr");
    check(!CloudClipboardChordTypesCharacter(false, true, false, 1, L'@'), "without Ctrl it is no AltGr");
    check(!CloudClipboardChordTypesCharacter(true, true, true, 1, L'@'), "with Win it is a shortcut");

    check(CloudClipboardHotkeyAllowed(true, false, false), "a negotiated Server in an editable field takes the key");
    check(!CloudClipboardHotkeyAllowed(false, false, false), "an old Server leaves the chord to the application");
    check(!CloudClipboardHotkeyAllowed(true, true, false), "a password field or disabled keyboard leaves the chord alone");
    check(!CloudClipboardHotkeyAllowed(true, false, true), "the secure desktop leaves the chord alone");

    using namespace FanyImeProtocol;
    check((CloudClipboardShortcut & Capabilities) == 0 && (CloudClipboardShortcut & RequiredCapabilities) == 0,
          "the capability is optional on both sides");
    check((CloudClipboardShortcut & (QuickPhraseCursor | JapaneseToggleShortcut | OrderedPreferences | TrilingualCycle)) == 0,
          "the capability has its own bit");
    const auto hello = Hello(1, 2, Capabilities | CloudClipboardShortcut);
    check((Negotiate(hello, Capabilities | CloudClipboardShortcut).capabilities & CloudClipboardShortcut) != 0,
          "both sides advertising it negotiate it");
    check((Negotiate(hello, Capabilities).capabilities & CloudClipboardShortcut) == 0,
          "an old Server does not negotiate it");
    check(FanyImePipeEventType::OpenCloudClipboard != FanyImePipeEventType::KeyEvent &&
              FanyImePipeEventType::OpenCloudClipboard != FanyImePipeEventType::FieldTraits,
          "the event has its own type");
    if (failures == 0)
        std::puts("cloud clipboard shortcut: exact chord, negotiated, editable fields only");
    return failures == 0 ? 0 : 1;
}
