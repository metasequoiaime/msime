#pragma once

#include <Carbon/Carbon.h>

#include <algorithm>
#include <cstddef>

#include "InputControllerPhysicalKeys.h"

namespace msime::mac
{
enum class ControllerKeyAction
{
    Character,
    MoveCandidateLeft,
    MoveCandidateRight,
    MoveCandidateUp,
    MoveCandidateDown,
    MoveCandidatePageUp,
    MoveCandidatePageDown,
    MoveCandidateHome,
    MoveCandidateEnd,
    Backspace,
    CommitRaw,
    Cancel,
    CommitCandidate,
};

enum class CandidatePageShortcut
{
    MinusEqual = 0,
    Brackets = 1,
    PageKeys = 2,
};

constexpr CandidatePageShortcut NormalizeCandidatePageShortcut(int value)
{
    switch (value)
    {
    case 1:
        return CandidatePageShortcut::Brackets;
    case 2:
        return CandidatePageShortcut::PageKeys;
    default:
        return CandidatePageShortcut::MinusEqual;
    }
}

// 日语长音用减号，日语候选翻页用等号。两种输入入口都保留原来的按键处理。
constexpr bool IsCandidateExpandCollapseShortcut(unsigned short keyCode, bool enabled, bool modified,
                                                  int scheme, bool temporaryJapanese)
{
    return enabled && !modified && (keyCode == kVK_ANSI_Minus || keyCode == kVK_ANSI_Equal) &&
           !IsJapaneseMinusEqualKey(scheme, temporaryJapanese, keyCode, 0);
}

// Candidate paging is a physical-key binding.  The character is still
// checked for the selected ANSI key so a layout cannot make an unrelated key
// with the same glyph trigger the shortcut.
constexpr bool IsPhysicalCandidatePageShortcut(unsigned short keyCode, CandidatePageShortcut shortcut, char character)
{
    switch (shortcut)
    {
    case CandidatePageShortcut::MinusEqual:
        return (keyCode == kVK_ANSI_Minus && character == '-') ||
               (keyCode == kVK_ANSI_Equal && character == '=');
    case CandidatePageShortcut::Brackets:
        return (keyCode == kVK_ANSI_LeftBracket && character == '[') ||
               (keyCode == kVK_ANSI_RightBracket && character == ']');
    case CandidatePageShortcut::PageKeys:
        return false;
    }
    return false;
}

constexpr size_t CandidatePageStart(size_t selectedIndex, size_t candidateCount, size_t pageSize)
{
    if (candidateCount == 0 || pageSize == 0)
    {
        return 0;
    }
    return std::min(selectedIndex, candidateCount - 1) / pageSize * pageSize;
}

constexpr size_t CandidatePageEnd(size_t selectedIndex, size_t candidateCount, size_t pageSize)
{
    if (candidateCount == 0 || pageSize == 0)
    {
        return 0;
    }
    return std::min(CandidatePageStart(selectedIndex, candidateCount, pageSize) + pageSize - 1, candidateCount - 1);
}

constexpr ControllerKeyAction ClassifyControllerKey(
    unsigned short keyCode, bool candidatePanelVisible,
    CandidatePageShortcut pageShortcut = CandidatePageShortcut::MinusEqual, char pageShortcutCharacter = '\0',
    bool pageShortcutModified = false, bool japaneseInput = false)
{
    if (candidatePanelVisible)
    {
        switch (keyCode)
        {
        case kVK_LeftArrow:
            return ControllerKeyAction::MoveCandidateLeft;
        case kVK_RightArrow:
            return ControllerKeyAction::MoveCandidateRight;
        case kVK_UpArrow:
            return ControllerKeyAction::MoveCandidateUp;
        case kVK_DownArrow:
            return ControllerKeyAction::MoveCandidateDown;
        case kVK_PageUp:
            return ControllerKeyAction::MoveCandidatePageUp;
        case kVK_PageDown:
            return ControllerKeyAction::MoveCandidatePageDown;
        case kVK_Home:
            return ControllerKeyAction::MoveCandidateHome;
        case kVK_End:
            return ControllerKeyAction::MoveCandidateEnd;
        default:
            break;
        }

        if (!pageShortcutModified && !(japaneseInput && keyCode == kVK_ANSI_Minus))
        {
            if (IsPhysicalCandidatePageShortcut(keyCode, pageShortcut, pageShortcutCharacter) &&
                (keyCode == kVK_ANSI_Minus || keyCode == kVK_ANSI_LeftBracket))
            {
                return ControllerKeyAction::MoveCandidatePageUp;
            }
            if (IsPhysicalCandidatePageShortcut(keyCode, pageShortcut, pageShortcutCharacter) &&
                (keyCode == kVK_ANSI_Equal || keyCode == kVK_ANSI_RightBracket))
            {
                return ControllerKeyAction::MoveCandidatePageDown;
            }
        }
    }

    switch (keyCode)
    {
    case kVK_Delete:
        return ControllerKeyAction::Backspace;
    case kVK_Return:
    case kVK_ANSI_KeypadEnter:
        return ControllerKeyAction::CommitRaw;
    case kVK_Escape:
        return ControllerKeyAction::Cancel;
    case kVK_Space:
        return ControllerKeyAction::CommitCandidate;
    default:
        return ControllerKeyAction::Character;
    }
}
} // namespace msime::mac
