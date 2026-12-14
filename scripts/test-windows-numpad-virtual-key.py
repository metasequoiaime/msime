#!/usr/bin/env python3
"""编译生产 IsVirtualKeyNeed / IsKeystrokeRange / CCandidateRange::IsRange，验证小键盘与合成键分类边界。"""
from __future__ import annotations

import os
import pathlib
import shutil
import subprocess
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent

HARNESS = r'''
#include <algorithm>
#include <atomic>
#include <cstdint>
#include <cstdio>
#include <string>
#include <vector>
#include "InputSchemeTraits.h"
#include "InputKeyPolicy.h"
#include "WubiCandidateSelectionPolicy.h"
#include "LocalModeKeyPolicy.h"

using std::min;
using BOOL = int;
using UINT = unsigned;
using WCHAR = wchar_t;
using DWORD = unsigned long;
using DWORD_PTR = std::size_t;
using ULONGLONG = std::uint64_t;
#ifndef _In_reads_
#define _In_reads_(n)
#endif
#ifndef _Out_opt_
#define _Out_opt_
#endif
#ifndef _Out_
#define _Out_
#endif
[[maybe_unused]] constexpr BOOL TRUE = 1, FALSE = 0;

@@TYPES@@

constexpr UINT VK_BACK = 0x08;
constexpr UINT VK_TAB = 0x09;
constexpr UINT VK_RETURN = 0x0D;
constexpr UINT VK_SHIFT = 0x10;
constexpr UINT VK_CONTROL = 0x11;
constexpr UINT VK_MENU = 0x12;
constexpr UINT VK_ESCAPE = 0x1B;
constexpr UINT VK_SPACE = 0x20;
constexpr UINT VK_PRIOR = 0x21;
constexpr UINT VK_NEXT = 0x22;
constexpr UINT VK_END = 0x23;
constexpr UINT VK_HOME = 0x24;
constexpr UINT VK_LEFT = 0x25;
constexpr UINT VK_UP = 0x26;
constexpr UINT VK_RIGHT = 0x27;
constexpr UINT VK_DOWN = 0x28;
constexpr UINT VK_DELETE = 0x2E;
constexpr UINT VK_NUMPAD0 = 0x60;
constexpr UINT VK_NUMPAD9 = 0x69;
constexpr UINT VK_OEM_1 = 0xBA;
constexpr UINT VK_OEM_PLUS = 0xBB;
constexpr UINT VK_OEM_COMMA = 0xBC;
constexpr UINT VK_OEM_MINUS = 0xBD;
constexpr UINT VK_OEM_PERIOD = 0xBE;
constexpr UINT VK_OEM_4 = 0xDB;
constexpr UINT VK_OEM_6 = 0xDD;

bool shiftDown = false, ctrlDown = false, altDown = false;
short GetAsyncKeyState(UINT key) {
    if (key == VK_SHIFT && shiftDown) return short(0x8000);
    if (key == VK_CONTROL && ctrlDown) return short(0x8000);
    if (key == VK_MENU && altDown) return short(0x8000);
    return 0;
}
ULONGLONG GetTickCount64() { return 1; }

namespace Global {
std::atomic<int> InputModeScheme{msime::windows::scheme::Quanpin};
std::atomic<int> InputModeIndicator{'0'};
std::atomic<unsigned> WubiCandidateKeys{0};
std::atomic<bool> ExpressionModeEnabled{false};
std::atomic<bool> MicrosoftShuangpinEnabled{false};
bool PureShiftKeyUp = false;
struct {
    bool value = false;
    bool active(ULONGLONG) const { return value; }
} DedicatedEnglish;
} // namespace Global

namespace msime::tsf {
struct KeyCompositionState {
    std::wstring rawInput;
    std::size_t caret = 0;
    bool unicodeMode = false;
    bool urlMode = false;
    bool phraseActive = false;
    bool ordinaryComposition = true;
};
} // namespace msime::tsf

struct CandidateIndexRangeArray {
    std::vector<DWORD> items{1, 2, 3, 4, 5, 6, 7, 8, 9};
    UINT Count() const { return static_cast<UINT>(items.size()); }
    const DWORD *GetAt(UINT index) const { return &items[index]; }
};

class CCandidateRange {
public:
    BOOL IsRange(UINT vKey);
    CandidateIndexRangeArray _CandidateListIndexRange;
};

@@IS_RANGE@@

class CCompositionProcessorEngine {
public:
    msime::tsf::KeyCompositionState current;
    CCandidateRange _candidateListIndexRange;
    bool _hasWildcardIncludedInKeystrokeBuffer = false;
    int _KeystrokeCandidate = 0;
    int _KeystrokeCandidateWildcard = 0;

    msime::tsf::KeyCompositionState GetKeyCompositionState() const { return current; }
    BOOL IsUnicodeModeComposition() const { return current.unicodeMode ? TRUE : FALSE; }
    DWORD_PTR GetVirtualKeyLength() const { return current.rawInput.size(); }
    BOOL IsSecondThirdCandidateKey(UINT, WCHAR) const { return FALSE; }
    BOOL IsManualPinyinSeparatorInComposition(WCHAR, BOOL, CANDIDATE_MODE, std::size_t) const { return FALSE; }
    BOOL IsJapaneseLongVowelKey(UINT, WCHAR) const { return FALSE; }
    BOOL IsJapaneseMinusEqualCompositionKey(UINT, WCHAR, BOOL, CANDIDATE_MODE, std::size_t) const { return FALSE; }
    BOOL IsCommitWithHighlightedCandidatePunctuationInCandidateMode(UINT, WCHAR, CANDIDATE_MODE) const { return FALSE; }
    BOOL IsWildcard() const { return FALSE; }
    BOOL IsWildcardChar(WCHAR) const { return FALSE; }
    BOOL IsDisableWildcardAtFirst() const { return TRUE; }
    BOOL IsVirtualKeyKeystrokeComposition(UINT uCode, _Out_opt_ _KEYSTROKE_STATE *pKeyState,
                                          KEYSTROKE_FUNCTION function) {
        if (uCode >= 'A' && uCode <= 'Z') {
            if (pKeyState) {
                pKeyState->Category = CATEGORY_COMPOSING;
                pKeyState->Function = function == FUNCTION_NONE ? FUNCTION_INPUT : function;
            }
            return TRUE;
        }
        return FALSE;
    }
    BOOL IsVirtualKeyKeystrokeCandidate(UINT, _KEYSTROKE_STATE *, CANDIDATE_MODE, BOOL *pfRetCode, int *) {
        if (pfRetCode) *pfRetCode = FALSE;
        return FALSE;
    }

    BOOL IsVirtualKeyNeed(UINT uCode, _In_reads_(1) WCHAR *pwch, BOOL fComposing, CANDIDATE_MODE candidateMode,
                          BOOL hasCandidateWithWildcard, _Out_opt_ _KEYSTROKE_STATE *pKeyState);
    BOOL IsKeystrokeRange(UINT uCode, _Out_ _KEYSTROKE_STATE *pKeyState, CANDIDATE_MODE candidateMode);
};

@@PRODUCTION@@

int checks = 0, failures = 0;
void expect(bool condition, const char *message) {
    ++checks;
    if (!condition) {
        ++failures;
        std::fprintf(stderr, "FAIL: %s\n", message);
    }
}

int main() {
    CCompositionProcessorEngine engine;
    const auto run = [&](UINT code, WCHAR &wch, CANDIDATE_MODE mode = CANDIDATE_INCREMENTAL) {
        _KEYSTROKE_STATE state{};
        const BOOL eaten = engine.IsVirtualKeyNeed(code, &wch, TRUE, mode, FALSE, &state);
        return std::pair<BOOL, _KEYSTROKE_STATE>{eaten, state};
    };

    // 1. 普通中文组字：真实小键盘数字走 FUNCTION_INPUT；非数字合成小键盘键或 Shift+小键盘绝不能落入 IsKeystrokeRange 选词。
    engine.current = {L"sj", 2, false, false, false, true};
    Global::InputModeScheme = msime::windows::scheme::Quanpin;
    Global::DedicatedEnglish.value = false;
    shiftDown = ctrlDown = altDown = false;
    {
        WCHAR wch = L'5';
        auto [eaten, state] = run(VK_NUMPAD0 + 5, wch);
        expect(eaten == TRUE && state.Category == CATEGORY_COMPOSING && state.Function == FUNCTION_INPUT,
               "普通中文组字中小键盘 5 进入 FUNCTION_INPUT 原样提交");
    }
    {
        WCHAR wch = L'0';
        auto [eaten, state] = run(VK_NUMPAD0, wch);
        expect(eaten == TRUE && state.Category == CATEGORY_COMPOSING && state.Function == FUNCTION_INPUT,
               "普通中文组字中小键盘 0 进入 FUNCTION_INPUT 原样提交");
    }
    {
        WCHAR wch = L'\0';
        auto [eaten, state] = run(VK_NUMPAD0 + 8, wch);
        expect(eaten == FALSE && state.Category == CATEGORY_NONE && state.Function == FUNCTION_NONE && wch == L'\0',
               "关闭 NumLock 产生空字符的合成小键盘键不得落入候选选词");
    }
    {
        WCHAR wch = L'#';
        auto [eaten, state] = run(VK_NUMPAD0 + 3, wch);
        expect(eaten == FALSE && state.Function != FUNCTION_SELECT_BY_NUMBER,
               "译出非数字字符的合成小键盘键不得落入候选选词");
    }
    {
        shiftDown = true;
        WCHAR wch = L'1';
        auto [eaten, state] = run(VK_NUMPAD0 + 1, wch);
        expect(eaten == FALSE && state.Function != FUNCTION_SELECT_BY_NUMBER,
               "普通中文组字中 Shift+小键盘数字不得落入候选选词");
        shiftDown = false;
    }
    {
        WCHAR wch = L'1';
        auto [eaten, state] = run('1', wch);
        expect(eaten == TRUE && state.Category == CATEGORY_CANDIDATE && state.Function == FUNCTION_SELECT_BY_NUMBER,
               "普通中文组字中主键盘 1 继续按候选序号选词");
    }
    {
        // 物理 NumLock 关闭后系统发送的导航虚拟键（如 VK_HOME / VK_UP / VK_NEXT）保持原有导航行为。
        WCHAR wch = L'\0';
        auto [homeEaten, homeState] = run(VK_HOME, wch);
        expect(homeEaten == TRUE && homeState.Function == FUNCTION_MOVE_PAGE_TOP,
               "物理 NumLock 关闭的 VK_HOME 保持原有导航路由");
        auto [upEaten, upState] = run(VK_UP, wch);
        expect(upEaten == TRUE && upState.Function == FUNCTION_SERVER_CANDIDATE_KEY,
               "物理 NumLock 关闭的 VK_UP 保持原有候选导航路由");
    }

    // 2. 非普通局部模式（拆字/符号/临时日语/超级简拼等）或专用英文：真实小键盘 1..9 仍选词；空字符或 Shift+小键盘仍不落入选词。
    engine.current = {L"Chuo", 4, false, false, false, false};
    {
        WCHAR wch = L'1';
        auto [eaten, state] = run(VK_NUMPAD0 + 1, wch);
        expect(eaten == TRUE && state.Category == CATEGORY_CANDIDATE && state.Function == FUNCTION_SELECT_BY_NUMBER,
               "非普通局部模式里真实小键盘 1 仍走候选选词");
    }
    {
        WCHAR wch = L'\0';
        auto [eaten, state] = run(VK_NUMPAD0 + 1, wch);
        expect(eaten == FALSE && state.Category == CATEGORY_NONE && state.Function == FUNCTION_NONE,
               "非普通局部模式里空字符合成小键盘键不落入候选选词");
    }
    {
        shiftDown = true;
        WCHAR wch = L'1';
        auto [eaten, state] = run(VK_NUMPAD0 + 1, wch);
        expect(eaten == FALSE && state.Function != FUNCTION_SELECT_BY_NUMBER,
               "非普通局部模式里 Shift+小键盘 1 不落入候选选词");
        shiftDown = false;
    }

    // 3. Unicode 模式：真实小键盘数字输入十六进制，Shift+小键盘选词；空字符合成小键盘键既不改写 *pwch 也不被吞掉。
    engine.current = {L"U4e2", 4, true, false, false, false};
    {
        WCHAR wch = L'5';
        auto [eaten, state] = run(VK_NUMPAD0 + 5, wch);
        expect(eaten == TRUE && state.Category == CATEGORY_COMPOSING && state.Function == FUNCTION_INPUT &&
                   wch == L'5',
               "U 模式里真实小键盘 5 走十六进制输入");
    }
    {
        shiftDown = true;
        WCHAR wch = L'1';
        auto [eaten, state] = run(VK_NUMPAD0 + 1, wch);
        expect(eaten == TRUE && state.Category == CATEGORY_CANDIDATE && state.Function == FUNCTION_SELECT_BY_NUMBER,
               "U 模式里 Shift+真实小键盘 1 选候选");
        WCHAR mainShift = L'!';
        auto [mainEaten, mainState] = run('1', mainShift);
        expect(mainEaten == TRUE && mainState.Category == CATEGORY_CANDIDATE &&
                   mainState.Function == FUNCTION_SELECT_BY_NUMBER,
               "U 模式里 Shift+主键盘 1 继续选候选");
        shiftDown = false;
    }
    {
        WCHAR wch = L'\0';
        auto [eaten, state] = run(VK_NUMPAD0 + 5, wch);
        expect(eaten == FALSE && state.Category == CATEGORY_NONE && state.Function == FUNCTION_NONE && wch == L'\0',
               "U 模式里非数字合成小键盘键不会把 *pwch 改写成数字也不会被吞掉");
    }
    {
        shiftDown = true;
        WCHAR wch = L'\0';
        auto [eaten, state] = run(VK_NUMPAD0 + 1, wch);
        expect(eaten == FALSE && state.Category == CATEGORY_NONE && state.Function == FUNCTION_NONE && wch == L'\0',
               "U 模式里 Shift+非数字合成小键盘键不落入候选选词");
        shiftDown = false;
    }

    std::printf("Windows小键盘虚拟键分类：%d项检查，%d项失败\n", checks, failures);
    return failures != 0;
}
'''


def between(source: str, start: str, end: str) -> str:
    begin = source.index(start)
    return source[begin:source.index(end, begin)]


def function_block(source: str, signature: str) -> str:
    offset = source.index(signature)
    opening = source.index("{", offset)
    depth = 1
    end = opening + 1
    while depth:
        depth += (source[end] == "{") - (source[end] == "}")
        end += 1
    return source[offset:end]


def main() -> int:
    compiler = shutil.which("clang++") or shutil.which("g++") or shutil.which("c++")
    if compiler is None:
        print("skipped: C++ compiler unavailable for Windows numpad virtual-key regression")
        return 0
    engine = (ROOT / "platforms/windows/tsf/Composition/CompositionProcessorEngine.cpp").read_text(encoding="utf-8")
    base_cpp = (ROOT / "platforms/windows/tsf/IME/MetasequoiaIMEBaseStructure.cpp").read_text(encoding="utf-8")
    base_h = (ROOT / "platforms/windows/tsf/IME/MetasequoiaIMEBaseStructure.h").read_text(encoding="utf-8")
    types = between(base_h, "enum KEYSTROKE_CATEGORY", "struct _PUNCTUATION")
    is_range = function_block(base_cpp, "BOOL CCandidateRange::IsRange(UINT vKey)")
    production = (
        function_block(engine, "BOOL CCompositionProcessorEngine::IsVirtualKeyNeed(")
        + "\n"
        + function_block(engine, "BOOL CCompositionProcessorEngine::IsKeystrokeRange(")
    )
    harness = (
        HARNESS.replace("@@TYPES@@", types)
        .replace("@@IS_RANGE@@", is_range)
        .replace("@@PRODUCTION@@", production)
    )
    with tempfile.TemporaryDirectory(prefix="msime-numpad-vkey-") as directory:
        root = pathlib.Path(directory)
        source = root / "numpad_vkey.cpp"
        executable = root / ("numpad_vkey.exe" if os.name == "nt" else "numpad_vkey")
        source.write_text(harness, encoding="utf-8")
        subprocess.run(
            [
                compiler,
                "-std=c++17",
                "-Wall",
                "-Wextra",
                "-Werror",
                "-DMSIME_EDITION_FULL",
                "-I" + str(ROOT / "platforms/windows/common"),
                "-I" + str(ROOT / "platforms/windows/src/input"),
                "-I" + str(ROOT / "platforms/windows/tsf/Global"),
                str(source),
                "-o",
                str(executable),
            ],
            check=True,
        )
        return subprocess.run([str(executable)], check=False).returncode


if __name__ == "__main__":
    raise SystemExit(main())
