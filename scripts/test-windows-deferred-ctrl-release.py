#!/usr/bin/env python3
"""将两个 TSF 松开入口接到合成队列，验证有待处理按键时单按 Ctrl 仍能切换语言。"""

import pathlib
import shutil
import subprocess
import tempfile

ROOT = pathlib.Path(__file__).resolve().parents[1]
SOURCE = ROOT / "platforms/windows/tsf/Key/KeyEventSink.cpp"


def method(source, signature):
    start = source.index(signature)
    return source[start:source.index("\n}", start) + 2]


HARNESS = r'''
#include <chrono>
#include <cassert>
#include <vector>
#define STDAPI int
#ifndef _Out_
#define _Out_
#endif
using UINT = unsigned;
using WPARAM = unsigned;
using LPARAM = int;
using ULONG_PTR = unsigned;
using BOOL = int;
using GUID = int;
using WCHAR = wchar_t;
using BYTE = unsigned char;
constexpr int FALSE = 0, S_OK = 0, E_INVALIDARG = 1;
constexpr UINT VK_SHIFT = 16, VK_CONTROL = 17, VK_RSHIFT = 161, VK_LCONTROL = 162, VK_RCONTROL = 163;
struct ITfContext {};
struct _KEYSTROKE_STATE {};
constexpr UINT LOWORD(WPARAM key) { return key & 0xffff; }
bool IsShiftVk(UINT key) { return key == VK_SHIFT; }
int GetAsyncKeyState(UINT) { return 0; }
ULONG_PTR GetMessageExtraInfo() { return 0; }
bool IsSelfGeneratedSendInputExtraInfo(ULONG_PTR) { return false; }
void ClearReleasedShiftModifierState() {}
#define DebugTsfIssue47(...) ((void)0)
namespace Global {
constexpr GUID MetasequoiaIMEGuidImeModePreserveKey = 1;
constexpr GUID MetasequoiaIMEGuidImeModePreserveKey03 = 3;
void UpdateModifiers(WPARAM, LPARAM) {}
}
namespace FanyUtils {
struct Keys { bool shift = true, ctrl = true, shift_select_candidates = false; } keys;
Keys ReadConfiguredSwitchLanguageHotkeys() { return keys; }
}
struct CMetasequoiaIME {
    bool _shiftHotkeyArmed = false, _ctrlHotkeyArmed = true, _bareShiftOverlapped = false, hanja = false;
    BYTE _tsfShiftDownMask = 0;
    bool _tsfShiftOverlapped = false;
    std::chrono::steady_clock::time_point _modifierHotkeyExpire =
        std::chrono::steady_clock::now() + std::chrono::seconds(5);
    std::vector<GUID> queue{7};
    bool _HasDeferredKeyBarrier() const { return !queue.empty(); }
    bool _QueueBareShiftTap(ITfContext*, UINT, UINT, bool) { return false; }
    bool _QueueCapsLockTap(ITfContext*, WPARAM) { return false; }
    bool _QueueKoreanHanjaTap(ITfContext*, WPARAM key, LPARAM) {
        return hanja && key == VK_RCONTROL;
    }
    bool _QueueInputHotkey(ITfContext*, GUID key, BOOL* queued) {
        queue.push_back(key);
        *queued = 1;
        return true;
    }
    void _MarkBareShiftHandled() {}
    BOOL _IsKeyEaten(ITfContext*, UINT, UINT*, WCHAR*, _KEYSTROKE_STATE*) { return 1; }
    bool _MatchModifierReleaseHotkey(WPARAM, LPARAM, GUID*);
    STDAPI OnTestKeyUp(ITfContext*, WPARAM, LPARAM, BOOL*);
    STDAPI OnKeyUp(ITfContext*, WPARAM, LPARAM, BOOL*);
};
// 生产入口

int main() {
    ITfContext context;
    for (auto entry : {&CMetasequoiaIME::OnTestKeyUp, &CMetasequoiaIME::OnKeyUp}) {
        for (auto ctrl : {VK_CONTROL, VK_LCONTROL, VK_RCONTROL}) {
            CMetasequoiaIME ime;
            BOOL eaten = 1;
            assert((ime.*entry)(&context, ctrl, 0, &eaten) == S_OK && !eaten);
            assert((ime.queue == std::vector<GUID>{7, 3}));
            ime.OnKeyUp(&context, ctrl, 0, &eaten);
            assert(!eaten && ime.queue.size() == 2);
        }
        for (int mode = 0; mode < 4; ++mode) {
            CMetasequoiaIME ime;
            if (mode == 0) ime._ctrlHotkeyArmed = false;
            if (mode == 1) ime.hanja = true;
            if (mode == 2) ime._modifierHotkeyExpire = {};
            FanyUtils::keys.ctrl = mode != 3;
            BOOL eaten = 1;
            (ime.*entry)(&context, VK_RCONTROL, 0, &eaten);
            assert(!eaten && ime.queue.size() == 1);
            FanyUtils::keys.ctrl = true;
        }
    }
}
'''


def main():
    compiler = shutil.which("clang++") or shutil.which("g++") or shutil.which("c++")
    if not compiler:
        print("skipped: no C++ compiler")
        return
    source = SOURCE.read_text(encoding="utf-8")
    functions = [method(source, signature) for signature in [
        "bool IsControlVk(", "BYTE ShiftHotkeySide(", "bool CMetasequoiaIME::_MatchModifierReleaseHotkey(",
        "STDAPI CMetasequoiaIME::OnTestKeyUp(", "STDAPI CMetasequoiaIME::OnKeyUp(",
    ]]
    with tempfile.TemporaryDirectory(prefix="msime-ctrl-release-") as temp:
        cpp = pathlib.Path(temp) / "ctrl.cpp"
        binary = cpp.with_suffix("")
        cpp.write_text(HARNESS.replace("// 生产入口", "\n".join(functions)), encoding="utf-8")
        subprocess.run([compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror",
                        str(cpp), "-o", str(binary)], check=True)
        subprocess.run([str(binary)], check=True, timeout=30)
    print("Windows deferred Ctrl release: both TSF entry points passed")


if __name__ == "__main__":
    main()
