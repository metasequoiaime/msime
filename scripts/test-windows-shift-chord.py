#!/usr/bin/env python3
"""执行生产 Shift 钩子和 TSF 判定，核对组合键与重复通知。"""

from __future__ import annotations

import pathlib
import shutil
import subprocess
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent

HARNESS = r'''
#include <chrono>
#include <cstdint>
#include <initializer_list>
#include <iostream>
#include <stdexcept>
#include "input/ModifierHotkeyPolicy.h"

#define CALLBACK
#ifndef _Out_
#define _Out_
#endif
using UINT = unsigned;
using BYTE = uint8_t;
using WPARAM = uintptr_t;
using LPARAM = intptr_t;
using LRESULT = intptr_t;
using ULONG_PTR = uintptr_t;
using ULONGLONG = uint64_t;
using GUID = int;
using HHOOK = void *;
constexpr UINT VK_BACK = 8, VK_SHIFT = 16, VK_CONTROL = 17, VK_MENU = 18,
  VK_CAPITAL = 20, VK_LWIN = 91, VK_RWIN = 92, VK_LSHIFT = 160,
  VK_RSHIFT = 161, VK_LCONTROL = 162, VK_RCONTROL = 163, VK_OEM_2 = 191,
  VK_LMENU = 164, VK_RMENU = 165, WM_BareShiftRelease = 1;
constexpr int HC_ACTION = 0;
constexpr auto kModifierHotkeyToggleLimit = std::chrono::milliseconds(500);
bool physical[256] = {};
int posted = 0;
ULONG_PTR extra_info = 0;
UINT LOWORD(WPARAM value) { return value & 0xffff; }
LPARAM MAKELPARAM(UINT low, UINT high) { return low | (high << 16); }
short GetAsyncKeyState(UINT key) { return physical[key] ? static_cast<short>(0x8000) : 0; }
ULONG_PTR GetMessageExtraInfo() { return extra_info; }
bool IsSelfGeneratedSendInputExtraInfo(ULONG_PTR info) { return info == 5; }
ULONGLONG GetTickCount64() { return 100; }
bool PostMessage(void *, UINT, WPARAM, LPARAM) { ++posted; return true; }
LRESULT CallNextHookEx(HHOOK, int, WPARAM, LPARAM) { return 0; }
namespace Global {
constexpr GUID MetasequoiaIMEGuidImeModePreserveKey = 1,
  MetasequoiaIMEGuidImeModePreserveKey03 = 3;
}
namespace FanyUtils {
struct Hotkeys { bool shift = true, ctrl = true, shift_select_candidates = false; } hotkeys;
Hotkeys ReadConfiguredSwitchLanguageHotkeys() { return hotkeys; }
}
struct CMetasequoiaIME {
  static CMetasequoiaIME *_bareShiftHookOwner;
  HHOOK _bareShiftHook = reinterpret_cast<HHOOK>(1);
  BYTE _bareShiftDownMask = 0;
  BYTE _tsfShiftDownMask = 0;
  bool _tsfShiftOverlapped = false;
  bool _bareShiftChordCancelled = false;
  bool _bareShiftArmed = false, _shiftHotkeyArmed = false, _ctrlHotkeyArmed = false;
  bool _bareShiftOverlapped = false;
  std::uint32_t _staleModifierMaskAfterFocusLoss = 0;
  UINT _bareShiftSequence = 0, _bareShiftFocusGeneration = 0, _deferredKeyFocusGeneration = 1;
  ULONGLONG _bareShiftExpireTick = 0;
  void *_msgWndHandle = reinterpret_cast<void *>(1);
  std::chrono::steady_clock::time_point _modifierHotkeyExpire;
  struct { void interrupt() {} } _capsLockTap;
  static LRESULT CALLBACK _BareShiftKeyboardHookProc(int, WPARAM, LPARAM);
  void _TrackModifierHotkeyArming(WPARAM, LPARAM, bool);
  bool _MatchModifierReleaseHotkey(WPARAM, LPARAM, GUID *);
};
CMetasequoiaIME *CMetasequoiaIME::_bareShiftHookOwner = nullptr;

// 生产方法

void require(bool value, const char *message) {
  if (!value) throw std::runtime_error(message);
}
LPARAM edge(bool up, bool right = false, bool repeated = false) {
  return (right ? 0x360001u : 0x2a0001u) |
    (up ? 0xc0000000u : repeated ? 0x40000000u : 0u);
}
void hook(UINT key, bool up, bool right = false) {
  CMetasequoiaIME::_BareShiftKeyboardHookProc(HC_ACTION, key, edge(up, right));
}
void reset(CMetasequoiaIME &ime) {
  ime = CMetasequoiaIME{};
  CMetasequoiaIME::_bareShiftHookOwner = &ime;
  for (auto &down : physical) down = false;
  posted = 0;
  extra_info = 0;
  FanyUtils::hotkeys = {};
}
void press(CMetasequoiaIME &ime, UINT shift = VK_SHIFT) {
  physical[VK_SHIFT] = true;
  const bool right = shift == VK_RSHIFT;
  if (ime._bareShiftHook) hook(shift, false, right);
  ime._TrackModifierHotkeyArming(shift, edge(false, right), false);
}
bool release(CMetasequoiaIME &ime, UINT shift = VK_SHIFT) {
  physical[VK_SHIFT] = false;
  if (ime._bareShiftHook) hook(shift, true, shift == VK_RSHIFT);
  GUID action = 0;
  return ime._MatchModifierReleaseHotkey(shift, edge(true, shift == VK_RSHIFT), &action);
}
int main() {
  CMetasequoiaIME ime;
  GUID action = 0;
  reset(ime); press(ime);
  require(release(ime) && posted == 1, "a bare Shift must keep both TSF and hook routes available");
  require(!ime._MatchModifierReleaseHotkey(VK_SHIFT, edge(true), &action), "a duplicate TSF release must not toggle twice");

  for (UINT shift : {VK_LSHIFT, VK_RSHIFT}) {
    // 模拟媒体控制键的按下状态早已残留，Shift 的两条路径都没有收到其按下事件。
    reset(ime); physical[0xB3] = true; press(ime, shift);
    require(release(ime, shift) && posted == 1,
            "a held VK_MEDIA_PLAY_PAUSE must not block either Shift route");

    reset(ime); physical[0xB3] = true; physical['T'] = true; press(ime, shift);
    require(!release(ime, shift) && posted == 0,
            "a held letter still blocks both routes when the media key is stuck");
  }

  for (UINT key : {UINT('T'), UINT('9'), UINT('0')}) {
    reset(ime); press(ime);
    // 应用没有把组合键的普通按下交给 TSF，但线程键盘钩子仍观察到真实按键。
    physical[key] = true; hook(key, false);
    physical[key] = false; hook(key, true);
    require(!release(ime) && posted == 0,
            "#9445: a chord observed by the hook must cancel the TSF Shift toggle");
  }

  // #9862 的准确复现：中文输入快速按主键盘 Shift+?，松开 Shift 后不能切到英文。
  reset(ime); press(ime);
  physical[VK_OEM_2] = true; hook(VK_OEM_2, false);
  physical[VK_OEM_2] = false; hook(VK_OEM_2, true);
  require(!release(ime) && posted == 0,
          "#9862: Shift+? must not toggle the input language");

  reset(ime); press(ime);
  physical[static_cast<unsigned>('T')] = true; hook('T', false);
  ime._TrackModifierHotkeyArming('T', edge(false), false);
  physical[static_cast<unsigned>('T')] = false; hook('T', true);
  // 同一轮 Shift 的无重复位通知也不能把已经取消的轻点重新布防。
  ime._TrackModifierHotkeyArming(VK_SHIFT, edge(false), false);
  require(!release(ime), "a duplicate Shift notification must not rearm a chord");

  reset(ime); press(ime);
  require(!ime._MatchModifierReleaseHotkey(VK_SHIFT, edge(true), &action),
          "a release callback while Shift is still physically held must not toggle");
  require(release(ime), "an early release callback must not consume the real bare release");

  reset(ime); physical[static_cast<unsigned>('T')] = true; press(ime);
  physical[static_cast<unsigned>('T')] = false;
  require(!release(ime), "pressing Shift after another held key is also a chord");

  reset(ime); ime._bareShiftHook = nullptr; physical[static_cast<unsigned>('T')] = true; press(ime);
  physical[static_cast<unsigned>('T')] = false;
  require(!release(ime), "the TSF-only route must reject a key already held before Shift");

  // 宿主延迟处理 TSF 消息，两条消息出队时实体 Shift 已经松开。
  for (UINT shift : {VK_SHIFT, VK_LSHIFT, VK_RSHIFT}) {
    reset(ime); ime._bareShiftHook = nullptr;
    ime._TrackModifierHotkeyArming(shift, edge(false, shift == VK_RSHIFT), false);
    require(ime._MatchModifierReleaseHotkey(shift, edge(true, shift == VK_RSHIFT), &action),
            "#12098: a queued bare Shift must survive physical release before dispatch");
    require(!ime._MatchModifierReleaseHotkey(shift, edge(true, shift == VK_RSHIFT), &action), "delayed release only toggles once");

    reset(ime); ime._bareShiftHook = nullptr;
    ime._TrackModifierHotkeyArming(shift, edge(false, shift == VK_RSHIFT), false);
    ime._TrackModifierHotkeyArming('A', edge(false), false);
    require(!ime._MatchModifierReleaseHotkey(shift, edge(true, shift == VK_RSHIFT), &action), "queued Shift+A remains a chord");

    for (UINT held : {VK_CONTROL, VK_MENU, VK_LWIN, UINT('A')}) {
      reset(ime); ime._bareShiftHook = nullptr; physical[held] = true;
      ime._TrackModifierHotkeyArming(shift, edge(false, shift == VK_RSHIFT), false);
      physical[held] = false;
      require(!ime._MatchModifierReleaseHotkey(shift, edge(true, shift == VK_RSHIFT), &action), "held key still blocks queued Shift");
    }
  }

  reset(ime); ime._bareShiftHook = nullptr; press(ime);
  require(release(ime) && posted == 0, "a bare tap must work when no hook is installed");

  // 钩子取消的组合键即使 TSF 延迟收到按键消息，也不能重新布防（#9445/#9862）。
  reset(ime);
  hook(VK_SHIFT, false);
  hook('A', false);
  hook(VK_SHIFT, true);
  ime._TrackModifierHotkeyArming(VK_SHIFT, edge(false), false);
  require(!ime._MatchModifierReleaseHotkey(VK_SHIFT, edge(true), &action) && posted == 0,
          "a delayed TSF Shift after a hook-cancelled chord must not toggle");
  reset(ime);
  hook(VK_SHIFT, false);
  hook('A', false);
  hook(VK_SHIFT, true);
  hook(VK_SHIFT, false);
  ime._TrackModifierHotkeyArming(VK_SHIFT, edge(false), false);
  require(ime._MatchModifierReleaseHotkey(VK_SHIFT, edge(true), &action),
          "a new bare Shift press after a cancelled chord must arm again");

  // 两侧 Shift 消息一起延迟交付时，第一侧松开还不能切换。
  reset(ime); ime._bareShiftHook = nullptr;
  ime._TrackModifierHotkeyArming(VK_LSHIFT, edge(false), false);
  ime._TrackModifierHotkeyArming(VK_RSHIFT, edge(false, true), false);
  require(!ime._MatchModifierReleaseHotkey(VK_LSHIFT, edge(true), &action),
          "a delayed first release must wait for the other observed Shift");
  require(!ime._MatchModifierReleaseHotkey(VK_LSHIFT, edge(true), &action),
          "a repeated first release must not consume the other observed Shift");
  require(ime._MatchModifierReleaseHotkey(VK_RSHIFT, edge(true, true), &action),
          "a delayed final release keeps the overlap eligible for a language toggle");
  require(ime._tsfShiftOverlapped, "overlapping Shift taps must not select a sided candidate");

  ime._TrackModifierHotkeyArming(VK_SHIFT, edge(false, true), false);
  require(ime._MatchModifierReleaseHotkey(VK_SHIFT, edge(true, true), &action) && !ime._tsfShiftOverlapped,
          "the following right Shift tap still resolves as a single side");

  reset(ime); ime._bareShiftHook = nullptr;
  ime._TrackModifierHotkeyArming(VK_SHIFT, 1, false);
  require(ime._MatchModifierReleaseHotkey(VK_RSHIFT, edge(true, true), &action),
          "a side-specific release can complete a tap whose down reported no scan code");

  reset(ime); ime._bareShiftHook = nullptr;
  ime._TrackModifierHotkeyArming(VK_LSHIFT, edge(false), false);
  ime._TrackModifierHotkeyArming(VK_RSHIFT, edge(false, true), false);
  require(!ime._MatchModifierReleaseHotkey(VK_LSHIFT, edge(true), &action),
          "the first Shift release must leave time to observe the chord");
  ime._TrackModifierHotkeyArming('A', edge(false), false);
  require(!ime._MatchModifierReleaseHotkey(VK_RSHIFT, edge(true, true), &action),
          "a queued key between the two Shift releases cancels the toggle");

  reset(ime); physical[VK_SHIFT] = true;
  // 钩子虽然安装了，但这轮先从 TSF 进入，不能把未观察到按下误当作组合键已经取消。
  ime._TrackModifierHotkeyArming(VK_SHIFT, edge(false), false);
  physical[VK_SHIFT] = false;
  require(ime._MatchModifierReleaseHotkey(VK_SHIFT, edge(true), &action),
          "an installed hook without an observed down must not disable a TSF bare tap");

  reset(ime); press(ime);
  hook(VK_RSHIFT, false, true);
  ime._TrackModifierHotkeyArming(VK_RSHIFT, edge(false, true), false);
  hook(VK_LSHIFT, true);
  require(!ime._MatchModifierReleaseHotkey(VK_LSHIFT, edge(true), &action),
          "releasing one of two held Shift keys must not toggle");
  physical[VK_SHIFT] = false; hook(VK_RSHIFT, true, true);
  require(ime._MatchModifierReleaseHotkey(VK_RSHIFT, edge(true, true), &action) && posted == 1,
          "releasing the final Shift must keep a bare tap available once");

  reset(ime); press(ime);
  extra_info = 5; hook('T', false); extra_info = 0;
  require(release(ime), "self-generated helper input must not cancel a bare Shift");

  reset(ime); press(ime);
  physical[VK_SHIFT] = false;
  ime._modifierHotkeyExpire = std::chrono::steady_clock::now() - std::chrono::milliseconds(1);
  require(!ime._MatchModifierReleaseHotkey(VK_SHIFT, edge(true), &action), "a long hold must not toggle");
  reset(ime); press(ime); FanyUtils::hotkeys.shift = false;
  require(!release(ime), "the Shift preference must still be respected");
  reset(ime); press(ime); FanyUtils::hotkeys.shift = false;
  FanyUtils::hotkeys.shift_select_candidates = true;
  require(release(ime), "selection is independent of the language-toggle switch");
  reset(ime); press(ime);
  require(!ime._MatchModifierReleaseHotkey(VK_SHIFT, edge(true), nullptr), "a null output must be rejected");

  reset(ime); physical[VK_CONTROL] = true;
  ime._TrackModifierHotkeyArming(VK_CONTROL, edge(false), false);
  physical[VK_CONTROL] = false;
  require(ime._MatchModifierReleaseHotkey(VK_CONTROL, edge(true), &action) && action == 3,
          "the existing Ctrl toggle must keep working");
  std::cout << "Shift chords: cancellation, duplicate notifications, physical release, held media key and TSF-only taps passed\n";
}
'''


def method(source: str, signature: str) -> str:
    begin = source.index(signature)
    return source[begin:source.index("\n}", begin) + 2]


def main() -> int:
    compiler = shutil.which("clang++") or shutil.which("g++") or shutil.which("c++")
    if not compiler:
        print("skipped: no C++ compiler for the Shift chord regression")
        return 0
    source = (ROOT / "platforms/windows/tsf/Key/KeyEventSink.cpp").read_text(encoding="utf-8")
    signatures = ["bool IsShiftVk(", "bool IsControlVk(", "bool IsAltVk(",
                  "bool IsWinVk(", "BYTE ShiftHotkeySide(", "std::uint32_t ModifierHotkeyBit(",
                  "std::uint32_t CaptureModifierHotkeyPhysicalState(",
                  "bool IsOtherKeyboardKeyDown(",
                  "bool IsOnlyModifierPhysicallyDown(",
                  "LRESULT CALLBACK CMetasequoiaIME::_BareShiftKeyboardHookProc(",
                  "void CMetasequoiaIME::_TrackModifierHotkeyArming(",
                  "bool CMetasequoiaIME::_MatchModifierReleaseHotkey("]
    harness = HARNESS.replace("// 生产方法", "\n".join(method(source, s) for s in signatures))
    with tempfile.TemporaryDirectory(prefix="msime-shift-chord-") as temporary:
        directory = pathlib.Path(temporary)
        cpp, binary = directory / "shift.cpp", directory / "shift"
        cpp.write_text(harness, encoding="utf-8")
        built = subprocess.run([compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror",
                                "-I", str(ROOT / "platforms/windows/src"), str(cpp), "-o", str(binary)], check=False)
        if built.returncode:
            return built.returncode
        return subprocess.run([str(binary)], check=False, timeout=30).returncode


if __name__ == "__main__":
    raise SystemExit(main())
