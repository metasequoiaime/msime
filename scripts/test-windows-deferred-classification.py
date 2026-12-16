#!/usr/bin/env python3
"""编译实际队列分类方法，验证选择结果未定时保留尾键。"""
from __future__ import annotations

import pathlib
import shutil
import subprocess
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
HARNESS = r'''
#include <algorithm>
#include <atomic>
#include <cstdint>
#include <cwctype>
#include <cstdio>
#include <deque>
#include <functional>
#include <set>
#include <string>
#include <string_view>
#include <vector>
#include "InputSchemeTraits.h"
#include "WubiCommitOwner.h"
#include "PreferenceBarrier.h"
#include "GroupedPanelKeyLease.h"
#include "SecondThirdCandidatePolicy.h"
#include "WubiCandidateSelectionPolicy.h"
#include "LocalModeKeyPolicy.h"
#include "PunctuationModePolicy.h"
#include "AltGrKeyPolicy.h"
#include "CandidateSources.h"
#include "ShiftCandidatePolicy.h"
#include "SmartPunctuationDeferralPolicy.h"
#include "HostKoreanKey.h"
#include "InputKeyPolicy.h"
#include "UiLessCandidateSelection.h"
using std::min;
using UINT = unsigned;
using WCHAR = wchar_t;
using BOOL = int;
using WPARAM = std::uintptr_t;
using LPARAM = std::intptr_t;
using DWORD = unsigned long;
using ULONGLONG = std::uint64_t;
using HWND = void *;
using GUID = int;
#ifndef _In_
#define _In_
#endif
#ifndef _In_opt_
#define _In_opt_
#endif
#ifndef _Out_
#define _Out_
#endif
[[maybe_unused]] constexpr BOOL TRUE = 1, FALSE = 0;
constexpr int S_OK = 0;
[[maybe_unused]] constexpr UINT WM_IpcReconnect = 1;
void PostOwnerMessageWithSyncFallback(void *, UINT) {}
bool EnsureNamedpipeFocusSessionActivated() { return true; }
bool SupportsGroupedPanelKeys() { return true; }
bool shiftCandidateSelectionSupported = true;
bool SupportsShiftCandidateSelection() { return shiftCandidateSelectionSupported; }
struct CMetasequoiaIME;
void MarkNamedpipeSessionDirtyForOwner(CMetasequoiaIME *) {}
template<typename... Args> void DebugTsfKeyLatency(Args...) {}
constexpr UINT MAX_PINYIN_LENGTH = 256;
// 生产按键类型与虚拟键码
UINT LOWORD(WPARAM value) { return static_cast<UINT>(value) & 0xffffu; }
bool capsOn = false, winDown = false;
short GetKeyState(UINT vk) { return vk == VK_CAPITAL && capsOn ? 1 : 0; }
short GetAsyncKeyState(UINT vk) { return winDown && (vk == VK_LWIN || vk == VK_RWIN) ? short(0x8000) : 0; }
ULONGLONG GetTickCount64() { return 1; }
HWND foregroundWindow = reinterpret_cast<HWND>(1);
HWND GetForegroundWindow() { return foregroundWindow; }
bool IsAutoRepeat(LPARAM value) { return (value & 0x40000000) != 0; }
UINT CaptureIpcModifiers() { return 0; }
UINT VKeyFromVKPacketAndWchar(UINT vk, WCHAR) { return vk; }
bool IsCharacterSetInputModeToggle(UINT, UINT) { return false; }
bool IsJapaneseInputModeToggle(UINT, UINT) { return false; }
bool IsEnglishInputModeToggle(UINT, UINT) { return false; }
bool IsGlossColumnShortcut(UINT, UINT) { return false; }
bool IsTranslationCommitShortcut(UINT, UINT) { return false; }
// 生产分段编辑规则
namespace Global {
bool g_connected = true;
std::atomic<int> InputModeScheme{msime::windows::scheme::Quanpin}, InputModeIndicator{'0'};
std::atomic<bool> SecondThirdCandidateEnabled{false}, MicrosoftShuangpinEnabled{false},
    ExpressionModeEnabled{false}, CommandModeEnabled{false}, MentionModeEnabled{false},
    CapsLockAsciiPunctuationEnabled{false};
std::atomic<unsigned> WubiCandidateKeys{0};
std::atomic<int> PunctuationLockMode{PunctuationLock::Follow};
struct { bool value = false; bool active(ULONGLONG) const { return value; } } DedicatedEnglish;
std::set<WCHAR> CommitWithHighlightedCandPunc;
bool IsUiLessMode() { return false; }
constexpr GUID MetasequoiaIMEGuidImeModePreserveKey = 1;
std::atomic_bool TsfDiagnosticLogEnabled{false};
}
namespace FanyUtils {
struct SwitchLanguageHotkeys { bool shift = true, ctrl = true, shift_select_candidates = false; };
SwitchLanguageHotkeys hotkeys;
SwitchLanguageHotkeys ReadConfiguredSwitchLanguageHotkeys() { return hotkeys; }
}
// 生产代码里的诊断日志在测试里关闭，记录进空实现即可。
void QueueTsfDiagnosticLog(const std::wstring &) {}
inline std::wstring BoolFlag(bool value) { return value ? L"1" : L"0"; }
struct ITfContext { int refs = 1; void AddRef() { ++refs; } void Release() { --refs; } };

bool SUCCEEDED(int result) { return result >= 0; }
struct ITfDocumentMgr {
    ITfContext *top = nullptr;
    int refs = 1;
    void AddRef() { ++refs; }
    void Release() { --refs; }
    int GetTop(ITfContext **out) { *out = top; if (top) top->AddRef(); return S_OK; }
};
struct ITfThreadMgr {
    ITfDocumentMgr *document = nullptr;
    bool focused = true;
    int refs = 1;
    std::function<void()> onGetFocus;
    void AddRef() { ++refs; }
    void Release() { --refs; }
    int IsThreadFocus(BOOL *out) { *out = focused; return S_OK; }
    int GetFocus(ITfDocumentMgr **out) {
        if (onGetFocus) onGetFocus();
        *out = document; if (document) document->AddRef(); return S_OK;
    }
};

namespace msime::tsf {
struct KeyCompositionState {
    std::wstring rawInput;
    std::size_t caret = 0;
    bool unicodeMode = false, urlMode = false, phraseActive = false, ordinaryComposition = true;
};
struct FakeHostEngineAdapter {
    bool isValid = false;
    bool valid() const { return isValid; }
    bool view(std::string *out, std::string *) const { *out = "ok"; return true; }
};
std::vector<unsigned> fakeParsedCandidateSources;
bool EngineSessionAdapter::parse_result(const std::string &, EngineResult *out, std::string *) {
    out->view.candidates.clear();
    for (unsigned source : fakeParsedCandidateSources) {
        EngineCandidate candidate{};
        candidate.source = source;
        out->view.candidates.push_back(candidate);
    }
    return true;
}
}
struct CandidatePresenter {
    std::size_t count = 0;
    std::optional<msime::tsf::UiLessCandidateSnapshot> digit;
    std::size_t _GetCount() const { return count; }
    std::optional<msime::tsf::UiLessCandidateSnapshot> _CaptureUiLessDigitSelection(UINT code) const {
        return msime::windows::candidate_digit_slot(code) ? digit : std::nullopt;
    }
};
struct Engine {
    msime::tsf::KeyCompositionState current;
    msime::tsf::FakeHostEngineAdapter host;
    bool imeOpen = true, punctuationOpen = false, fullwidth = false;
    std::function<void()> onRead;
    BOOL GetIMEMode(void *, int) const { if (onRead) onRead(); return imeOpen; }
    BOOL GetPunctuationMode(void *, int) const { return punctuationOpen; }
    BOOL GetDoubleSingleByteMode(void *, int) const { return fullwidth; }
    msime::tsf::FakeHostEngineAdapter *GetHostEngineAdapter() { return host.isValid ? &host : nullptr; }
    auto GetKeyCompositionState() const { return current; }
    std::size_t GetVirtualKeyLength() const { return 0; }
    enum class PreservedKeyAction { None, ToggleImeMode };
    PreservedKeyAction GetPreservedKeyAction(GUID) { return PreservedKeyAction::None; }
    bool IsPunctuation(WCHAR wch) const { return wch == L'.' || wch == L';'; }
    bool IsDoubleSingleByte(WCHAR) const { return false; }
    bool IsWildcard() const { return false; }
    bool IsWildcardChar(WCHAR) const { return false; }
    BOOL IsVirtualKeyNeedForFreshComposition(UINT vk, WCHAR *, _KEYSTROKE_STATE *) {
        return vk >= 'A' && vk <= 'Z';
    }
};
using CCompositionProcessorEngine = Engine;
// 生产投影规则
struct CMetasequoiaIME {
    msime::tsf::WubiCommitOwner _wubiCommitOwner;
    msime::tsf::PreferenceBarrier _preferenceBarrier;
    std::atomic<bool> _preferenceNotificationPending{false};
    Engine *_pCompositionProcessorEngine = nullptr;
    ITfThreadMgr *_pThreadMgr = nullptr;
    int _tfClientId = 1, _candidateMode = CANDIDATE_NONE;
    bool _serverUnavailableFallbackActive = false, _backspaceHoldArmed = false;
    bool _deferredKeyProjectionValid = false;
    bool _deferredKeyClassificationPending = false;
    bool _deferredProjectedImeOpen = false, _deferredProjectedPunctuationOpen = false,
        _deferredProjectedDoubleSingleByteOpen = false;
    std::wstring _deferredProjectedRawInput;
    std::size_t _deferredProjectedInputLength = 0, _deferredProjectedCaret = 0;
    bool _deferredProjectedCandidateActive = false, _deferredProjectedUnicodeMode = false,
         _deferredProjectedPhraseActive = false, _deferredProjectedUrlMode = false,
         _deferredProjectedKoreanHanjaListOpen = false, _deferredProjectedOrdinaryComposition = true;
    std::uint64_t _deferredKeyFocusGeneration = 7;
    // 生产队列类型
    std::deque<DeferredKeyDown> _deferredKeyDowns, _deferredAppliedPrefix;
    ITfContext *_pContext = nullptr;
    void _ArmDeferredRecoveryForTransport(ITfContext *);
    bool _RefreshDeferredRecoveryPrefix(ITfContext *) { return true; }
    bool _IsComposing() const { return !_pCompositionProcessorEngine->current.rawInput.empty() || _pCompositionProcessorEngine->current.phraseActive; }
    bool _IsKoreanHanjaListOpen() const { return false; }
    bool disabled = false, secure = false;
    std::size_t predictionRows = 0;
    CandidatePresenter *_pCandidateListUIPresenter = nullptr;
    BOOL _IsKeyboardDisabled() const { return disabled; }
    BOOL _IsSecureMode() const { return secure; }
    std::size_t _PredictionRows() const { return predictionRows; }
    bool _IsPredictionVisible() const { return predictionRows != 0; }
    WCHAR ConvertVKey(UINT vk) const { return vk >= 'A' && vk <= 'Z' ? WCHAR(vk + 32) : WCHAR(vk); }
    bool _DeferredKeyQueueHasCapacity() const { return _deferredKeyDowns.size() < 64; }
    void _ScheduleDeferredKeyDownDrain() {}
    void _EnsureDeferredKeyProjection();
    bool _DeferredProjectionHasComposition() const;
    void _ApplyDeferredKeyProjection(const _KEYSTROKE_STATE &, WCHAR, UINT);
    bool _QueueDeferredKeyDown(ITfContext *, WPARAM, LPARAM, WCHAR, UINT, const _KEYSTROKE_STATE &,
                               const msime::panel_key::Owner * = nullptr);
    bool groupedComposition = false;
    bool _HasGroupedPanelComposition() const { return groupedComposition; }
    bool _IsGroupedPanelReplayCurrent(uint64_t) const { return true; }
    DeferredKeyDown _deferredKeyInFlight;
    bool _hasDeferredKeyInFlight = false, _deferredKeyDrainPosted = false;
    std::uint64_t _deferredKeyReplayToken = 0, _nextDeferredKeyReplayToken = 0;
    std::atomic<bool> _localSessionResetPending{false};
    void *_msgWndHandle = nullptr;
    std::vector<KEYSTROKE_FUNCTION> dispatched;
    std::optional<msime::tsf::UiLessCandidateSelection> checkedSelection;
    std::vector<GUID> preservedDispatched;
    std::wstring applicationText;
    UINT applicationKey = 0;
    int completions = 0, retries = 0;
    bool dispatchRetry = false;
    UINT observedModifiers = 0;
    WCHAR observedCharacter = 0;
    bool observedGrouped = false;
    // 生产派发类型
    bool _ResolveDeferredKeyClassification(uint64_t);
    void _DrainOneDeferredKeyDown();
    bool _ResolveDeferredShiftTap(uint64_t);
    // 生产焦点声明
    bool _IsDeferredKeyReplayCurrent(uint64_t token, uint64_t generation, ITfContext *context) const {
        return _hasDeferredKeyInFlight && token == _deferredKeyReplayToken && generation == _deferredKeyFocusGeneration && context == _deferredKeyInFlight.context;
    }
    bool _QueueKoreanSyllableKeyReplay(UINT code, ITfContext *, uint64_t) { applicationKey = code; return true; }
    bool pendingApplicationKey = false;
    bool _HasPendingApplicationKeyReplay() const { return pendingApplicationKey; }
    bool _IsServerUnavailableFallbackActive() const { return _serverUnavailableFallbackActive; }
    void _NoteFieldTraitsForServer() {}
    void _NoteKeyEventIpcFailure() {}
    uint64_t _CaptureFocusSessionToken() const { return 11; }
    uint64_t compositionEpoch = 5;
    uint64_t _CaptureCompositionEpoch() const { return compositionEpoch; }
    bool _IsFocusSessionCurrent(uint64_t, ITfContext * = nullptr) const { return true; }
    // 智能标点的武装只存在本进程里；测试直接置位，验证屏障会不会先认领它们。
    bool smartSpaceArmed = false;
    WCHAR smartRevertAscii = 0;
    bool _CanConvertSmartPunctuationSpace() const { return smartSpaceArmed; }
    bool _CanRevertSmartPunctuation(WCHAR wch) const { return smartRevertAscii != 0 && wch == smartRevertAscii; }
    void _ClearDeferredKeyDowns() {
        _wubiCommitOwner.clear();
        ++_deferredKeyFocusGeneration;
        for (auto &key : _deferredKeyDowns) key.context->Release();
        _deferredKeyDowns.clear();
        for (auto &key : _deferredAppliedPrefix) key.context->Release();
        _deferredAppliedPrefix.clear();
        if (_hasDeferredKeyInFlight) _deferredKeyInFlight.context->Release();
        _hasDeferredKeyInFlight = false; _deferredKeyInFlight = {}; _deferredKeyReplayToken = 0;
    }
    void _RetryDeferredKeyReplay(uint64_t) { ++retries; }
    void _CompleteDeferredKeyReplay(uint64_t token) {
        if (!_hasDeferredKeyInFlight || token != _deferredKeyReplayToken) return;
        _deferredKeyInFlight.context->Release();
        _deferredKeyInFlight = {}; _hasDeferredKeyInFlight = false;
        _deferredKeyReplayToken = 0; ++completions;
    }
    void _RequestDeferredApplicationTextEditSession(ITfContext *, WCHAR wch, uint64_t, uint64_t, uint64_t token) {
        applicationText += wch; _CompleteDeferredKeyReplay(token);
    }
    void _InvokeKeyHandler(ITfContext *, WPARAM, WCHAR, DWORD, const _KEYSTROKE_STATE &state,
                          uint64_t, const std::wstring &, int, uint64_t, uint64_t, uint64_t token,
                          std::optional<std::size_t> = std::nullopt,
                          std::optional<msime::tsf::UiLessCandidateSelection> candidate = std::nullopt) {
        checkedSelection = std::move(candidate);
        dispatched.push_back(state.Function); _CompleteDeferredKeyReplay(token);
    }
    KeyDownDispatchResult _DispatchKeyDown(ITfContext *, WPARAM, LPARAM, BOOL *, const WCHAR *wch, const UINT *modifiers,
                                          const _KEYSTROKE_STATE *state, bool, uint64_t, uint64_t) {
        dispatched.push_back(state->Function); observedModifiers = *modifiers; observedCharacter = *wch;
        observedGrouped = state->groupedPanelKey;
        return dispatchRetry ? KeyDownDispatchResult::Retry : KeyDownDispatchResult::Complete;
    }
    void _DispatchPreservedKey(ITfContext *, GUID guid, BOOL *, uint64_t, bool, uint64_t) {
        preservedDispatched.push_back(guid);
    }
    // 生产分类声明
};
'''
TESTS = r'''
int failures = 0, checks = 0;
void check(bool condition, const char *message) {
    ++checks; if (!condition) { ++failures; std::fprintf(stderr, "FAIL: %s\n", message); }
}
struct Fixture {
    Engine engine;
    ITfContext context;
    ITfDocumentMgr document;
    ITfThreadMgr thread;
    CMetasequoiaIME ime;
    Fixture(KEYSTROKE_FUNCTION operation = FUNCTION_SELECT_BY_NUMBER) {
        capsOn = winDown = false; foregroundWindow = reinterpret_cast<HWND>(1);
        Global::InputModeScheme = msime::windows::scheme::Quanpin;
        engine.current = {L"ht", 2, false, false};
        ime._pCompositionProcessorEngine = &engine;
        document.top = &context; thread.document = &document; ime._pThreadMgr = &thread;
        _KEYSTROKE_STATE selection{};
        selection.Category = CATEGORY_CANDIDATE; selection.Function = operation;
        ime._QueueDeferredKeyDown(&context, '1', 0, L'1', 0, selection);
    }
    bool capture(UINT code, WCHAR original, UINT modifiers = 0) {
        WCHAR wch = 0; UINT classified = 0; _KEYSTROKE_STATE state{};
        const bool captured = ime._ClassifyDeferredKeyDown(&context, code, 0, &original, &modifiers,
                                                         &wch, &classified, &state);
        if (captured) ime._QueueDeferredKeyDown(&context, code, 0, wch, modifiers, state);
        return captured;
    }
    void finishSelection(std::wstring raw = L"https://", bool urlMode = true) {
        ime._deferredKeyDowns.front().context->Release(); ime._deferredKeyDowns.pop_front();
        engine.current = {raw, raw.size(), false, urlMode};
    }
    ~Fixture() {
        ime._ClearDeferredKeyDowns();
        check(context.refs == 1 && document.refs == 1 && thread.refs == 1,
              "all queued, in-flight and focus query COM references released");
    }
};
int main() {
    for (bool staleEpoch : {false, true}) {
        Fixture f(FUNCTION_INPUT);
        f.finishSelection(L"ht", false);
        CandidatePresenter presenter;
        presenter.digit = msime::tsf::UiLessCandidateSnapshot{
            FanyImeUiLessSelection::Request{21, 2, 11}, 11, f.ime.compositionEpoch};
        f.ime._pCandidateListUIPresenter = &presenter;
        _KEYSTROKE_STATE digit{};
        digit.Category = CATEGORY_CANDIDATE;
        digit.Function = FUNCTION_SELECT_BY_NUMBER;
        check(f.ime._QueueDeferredKeyDown(&f.context, '3', 0, L'3', 0, digit),
              "self-drawn candidate digit enters FIFO");
        presenter.digit->candidate = FanyImeUiLessSelection::Request{22, 2, 11};
        if (staleEpoch) ++f.ime.compositionEpoch;
        f.ime._DrainOneDeferredKeyDown();
        const auto *selected = f.ime.checkedSelection
            ? std::get_if<FanyImeUiLessSelection::Request>(&*f.ime.checkedSelection) : nullptr;
        check(staleEpoch ? !selected && f.ime.dispatched.empty()
                         : selected && selected->page == 21 && selected->row == 2,
              "FIFO submits the captured page and row or consumes the stale key without raw dispatch");
        check(f.ime.completions == 1 && f.ime.retries == 0, "checked digit retires its exact queue slot");
    }
    // 普通组字的 Shift 数字符号走标点入口；屏障重分类也不能把物理数字键改成选词。
    Global::CommitWithHighlightedCandPunc = {L'!', L'@', L'#', L'$', L'%', L'^', L'&', L'*', L'('};
    for (int scheme : {msime::windows::scheme::Quanpin, msime::windows::scheme::Shuangpin}) {
        for (bool barrier : {false, true}) {
            const std::wstring symbols = L"!@#$%^&*(";
            for (UINT slot = 0; slot < symbols.size(); ++slot) {
                Fixture f;
                Global::InputModeScheme = scheme;
                f.finishSelection(L"ceui", false);
                f.ime._deferredKeyProjectionValid = false;
                f.ime._deferredKeyClassificationPending = barrier;
                check(f.capture('1' + slot, symbols[slot], 1), "Shift 数字符号由输入法接管");
                f.ime._DrainOneDeferredKeyDown();
                const auto expected = symbols[slot] == L'@' ? FUNCTION_INPUT : FUNCTION_PUNCTUATION;
                check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == expected,
                      "Shift 数字符号保留标点或邮箱入口，不走数字选词");
                check(f.ime.observedCharacter == symbols[slot] && f.ime.observedModifiers == 1,
                      "回放保留符号原文和 Shift 修饰键");
            }
        }
    }
    Global::CommitWithHighlightedCandPunc.clear();
    for (bool unicode : {false, true}) {
        Fixture f;
        f.finishSelection(unicode ? L"U4e" : L"ceui", false);
        f.engine.current.unicodeMode = unicode;
        f.ime._deferredKeyProjectionValid = false;
        f.ime._deferredKeyClassificationPending = false;
        check(f.capture('3', unicode ? L'#' : L'3', unicode ? 1 : 0), "既有数字选择仍被接管");
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == FUNCTION_SELECT_BY_NUMBER,
              "裸数字和 Unicode 的 Shift 数字继续选词");
    }
    // 本地模式在普通数字规则之前处理：网址和算式保留各自的拼写与选词约定。
    for (bool url : {false, true}) {
        for (bool spelled : {false, true}) {
            Fixture f;
            f.finishSelection(url ? L"https://" : L"V1", url);
            Global::ExpressionModeEnabled = !url;
            f.ime._deferredKeyProjectionValid = false;
            f.ime._deferredKeyClassificationPending = false;
            const UINT key = spelled ? (url ? '3' : '8') : '1';
            const WCHAR symbol = spelled ? (url ? L'#' : L'*') : (url ? L'\\' : L'!');
            check(f.capture(key, symbol, 1), "本地模式继续接管 Shift 数字键");
            f.ime._DrainOneDeferredKeyDown();
            check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] ==
                      (spelled ? FUNCTION_INPUT : FUNCTION_SELECT_BY_NUMBER),
                  "本地模式按拼写表输入符号或按物理槽位选词");
            Global::ExpressionModeEnabled = false;
        }
    }
    for (bool notificationOnly : {false, true}) {
        Fixture f;
        f.finishSelection(L"", false);
        f.ime._deferredKeyClassificationPending = false;
        f.ime._deferredKeyProjectionValid = false;
        if (notificationOnly) f.ime._preferenceNotificationPending.store(true);
        else { f.ime._preferenceBarrier.begin(77); f.ime._preferenceBarrier.sent(12); }
        check(f.capture('N', L'n'), "preference transition captures the following key");
        check(f.ime._deferredKeyDowns.back().needsClassification,
              "preference transition postpones classification until the snapshot is applied");
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.empty() && f.ime._deferredKeyDowns.size() == 1,
              "preference transition preserves the FIFO before dispatch");
        if (notificationOnly) f.ime._preferenceNotificationPending.store(false);
        else {
            check(f.ime._preferenceBarrier.receive({42, 12, 77, 3}, 77) &&
                  f.ime._preferenceBarrier.complete(42), "applied snapshot releases the preference barrier");
        }
        f.ime._DrainOneDeferredKeyDown();
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 && f.ime._deferredKeyDowns.empty() && f.context.refs == 1,
              "released preference transition dispatches the following key exactly once");
    }
    // 屏障把可打印键排进应用文本队列之前，必须先认领两条本地命令：否则空格会被当成
    // 普通空格插进文档，刚打出的中文标点再也换不回 ASCII（QQ 这类慢宿主里间歇发生）。
    {
        Fixture f;
        f.finishSelection(L"", false);
        f.ime._preferenceNotificationPending.store(true);
        f.ime.smartSpaceArmed = true;
        check(f.capture(VK_SPACE, L' '), "barrier captures the space that converts punctuation");
        check(f.ime._deferredKeyDowns.back().keyState.Function == FUNCTION_SMART_PUNCTUATION_CONVERT &&
              f.ime._deferredKeyDowns.back().kind == CMetasequoiaIME::DeferredKeyDown::Kind::KeyDown,
              "space conversion is claimed as an IME command before printable keys are queued as text");
        f.ime.smartSpaceArmed = false;
        f.ime._preferenceNotificationPending.store(false);
    }
    {
        Fixture f;
        f.finishSelection(L"", false);
        f.ime._preferenceNotificationPending.store(true);
        f.ime.smartRevertAscii = L'.';
        check(f.capture(VK_OEM_PERIOD, L'.'), "barrier captures the repeat-to-Chinese gesture");
        check(f.ime._deferredKeyDowns.back().keyState.Function == FUNCTION_SMART_PUNCTUATION_REVERT,
              "repeat-to-Chinese is claimed as an IME command before printable keys are queued as text");
        f.ime.smartRevertAscii = 0;
        f.ime._preferenceNotificationPending.store(false);
    }
    // 英文模式（键盘关闭又没有中文标点）里空格不该被认领：与 _IsKeyEaten 的入口条件一致。
    {
        Fixture f;
        f.finishSelection(L"", false);
        f.ime._preferenceNotificationPending.store(true);
        f.ime._deferredKeyProjectionValid = false;
        f.engine.imeOpen = false;
        f.engine.punctuationOpen = false;
        f.engine.fullwidth = false;
        f.ime.smartSpaceArmed = true;
        check(f.capture(VK_SPACE, L' '), "closed-keyboard space stays captured");
        check(f.ime._deferredKeyDowns.back().keyState.Function != FUNCTION_SMART_PUNCTUATION_CONVERT,
              "a closed keyboard never claims the punctuation conversion");
        f.ime.smartSpaceArmed = false;
        f.engine.imeOpen = true;
        f.ime._preferenceNotificationPending.store(false);
    }
    // 自己组字的方案（韩文等）里空格是组字键，空格转换同样不该抢先。
    {
        Fixture f;
        f.finishSelection(L"", false);
        f.ime._preferenceNotificationPending.store(true);
        f.ime._deferredKeyProjectionValid = false;
        Global::InputModeScheme = msime::windows::scheme::Korean;
        f.ime.smartSpaceArmed = true;
        check(f.capture(VK_SPACE, L' '), "host-composed space stays captured");
        check(f.ime._deferredKeyDowns.back().keyState.Function != FUNCTION_SMART_PUNCTUATION_CONVERT,
              "a host-composed scheme never claims the punctuation conversion");
        f.ime.smartSpaceArmed = false;
        Global::InputModeScheme = msime::windows::scheme::Quanpin;
        f.ime._preferenceNotificationPending.store(false);
    }
    // 组字中（当前的或投影里的）空格是选词，不许被认领成标点转换。
    for (bool liveComposition : {true, false}) {
        Fixture f;
        f.finishSelection(L"", false);
        f.ime._preferenceNotificationPending.store(true);
        if (liveComposition) {
            f.engine.current = {L"ht", 2, false, false};
            f.ime._deferredKeyProjectionValid = false;
        }
        else {
            f.ime._EnsureDeferredKeyProjection();
            f.ime._deferredProjectedInputLength = 2;
        }
        f.ime.smartSpaceArmed = true;
        check(f.capture(VK_SPACE, L' '), "composing space stays captured");
        check(f.ime._deferredKeyDowns.back().keyState.Function != FUNCTION_SMART_PUNCTUATION_CONVERT,
              "a composing space is never claimed as a punctuation conversion");
        f.ime.smartSpaceArmed = false;
        f.ime._preferenceNotificationPending.store(false);
    }
    // 标点和空格先后排进同一个屏障时，空格入队那一刻武装还不存在（标点还没回放上屏），
    // 认领必须发生在排空重分类时，否则空格按应用文本插进文档，转换照样丢。
    {
        Fixture f;
        f.finishSelection(L"", false);
        f.engine.punctuationOpen = true;
        f.ime._deferredKeyClassificationPending = true;
        f.ime._deferredKeyProjectionValid = false;
        check(f.capture(VK_OEM_PERIOD, L'.'), "punctuation behind the barrier is queued as text");
        check(f.capture(VK_SPACE, L' '), "space behind the barrier is queued as text");
        f.ime.smartSpaceArmed = true; // 标点先回放上屏，武装这时才出现
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == FUNCTION_PUNCTUATION,
              "queued punctuation replays as an IME punctuation command");
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 2 && f.ime.dispatched[1] == FUNCTION_SMART_PUNCTUATION_CONVERT,
              "a space replayed after the queued punctuation still converts");
        check(f.ime.applicationText.empty(), "the claimed space is not inserted as application text");
        f.ime.smartSpaceArmed = false;
    }
    {
        Fixture f;
        f.finishSelection(L"", false);
        f.ime._deferredKeyClassificationPending = true;
        f.ime._deferredKeyProjectionValid = false;
        check(f.capture(VK_OEM_PERIOD, L'.'), "repeat key behind the barrier is queued as text");
        f.ime.smartRevertAscii = L'.'; // ASCII 先上屏，重复标点的武装这时才出现
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == FUNCTION_SMART_PUNCTUATION_REVERT,
              "a repeat key replayed after the barrier claims the revert command");
        f.ime.smartRevertAscii = 0;
    }
    // 回放重分类时投影里已经有后面排队的字母：不能用投影判断「排到空格时有没有组字」，
    // 否则先打出的标点和空格会被后来的字母挡掉。
    {
        Fixture f;
        f.finishSelection(L"", false);
        f.engine.punctuationOpen = true;
        f.ime._deferredKeyClassificationPending = true;
        f.ime._deferredKeyProjectionValid = false;
        check(f.capture(VK_OEM_PERIOD, L'.'), "punctuation behind the barrier is queued as text");
        check(f.capture(VK_SPACE, L' '), "space behind the barrier is queued as text");
        f.ime._deferredKeyClassificationPending = false;
        check(f.capture('N', L'n') && !f.ime._deferredKeyDowns.back().needsClassification,
              "a letter classified behind the queue projects a composition");
        check(f.ime._deferredKeyProjectionValid && f.ime._deferredProjectedInputLength == 1,
              "the projection carries the queued letter");
        f.ime.smartSpaceArmed = true;
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == FUNCTION_PUNCTUATION,
              "queued punctuation replays first");
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 2 && f.ime.dispatched[1] == FUNCTION_SMART_PUNCTUATION_CONVERT,
              "a later projected composition does not block the earlier space");
        f.ime.smartSpaceArmed = false;
    }
    // 反过来：排到时宿主已经在组字，这颗空格属于组字（选词），不能被标点转换抢走。
    {
        Fixture f;
        f.finishSelection(L"", false);
        f.ime._deferredKeyClassificationPending = true;
        f.ime._deferredKeyProjectionValid = false;
        check(f.capture(VK_SPACE, L' '), "space behind the barrier is queued as text");
        f.engine.current = {L"ni", 2, false, false};
        f.ime.smartSpaceArmed = true;
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == FUNCTION_CONVERT,
              "a replayed space belongs to the composition it lands in");
        f.engine.current = {};
        f.ime.smartSpaceArmed = false;
    }
    {
        Fixture f;
        f.ime._ClearDeferredKeyDowns();
        f.engine.current = {};
        _KEYSTROKE_STATE group{CATEGORY_COMPOSING, FUNCTION_INPUT, true};
        const msime::panel_key::Owner owner{7, 11, 3, 4, 5};
        check(!f.ime._QueueDeferredKeyDown(&f.context, 'B', 0, L'b', 0, group),
              "grouped input without captured owner is rejected");
        check(f.ime._QueueDeferredKeyDown(&f.context, 'B', 0, L'b', 0, group, &owner),
              "grouped input with captured owner enters the real FIFO");
        const auto &queued = f.ime._deferredKeyDowns.front();
        check(queued.keyState.groupedPanelKey && queued.groupedOwner == owner,
              "FIFO copies source and complete focus owner");
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.observedGrouped && f.ime.observedCharacter == L'b' && f.ime.observedModifiers == 0,
              "deferred dispatch preserves grouped source and logical letter");
    }
    {
        Fixture f;
        f.ime._wubiCommitOwner.begin(42, 1);
        const auto refs = f.context.refs;
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime._deferredKeyDowns.size() == 1 && !f.ime._hasDeferredKeyInFlight &&
              f.context.refs == refs && f.ime.dispatched.empty(),
              "active Wubi owner preserves the queued key and reference before classification");
        f.ime._wubiCommitOwner.clear();
        f.ime._DrainOneDeferredKeyDown();
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime._deferredKeyDowns.empty() && f.ime.dispatched.size() == 1 &&
              f.ime.completions == 1 && f.context.refs == 1,
              "released Wubi owner permits the queued key to dispatch only once");
    }
    {
        Fixture f;
        f.finishSelection(L"", false);
        f.engine.current.phraseActive = true;
        f.ime._deferredKeyClassificationPending = false;
        f.ime._deferredKeyProjectionValid = false;
        WCHAR wch = 0; UINT code = 0, modifiers = 2; WCHAR original = 0;
        _KEYSTROKE_STATE state{};
        check(f.ime._ClassifyDeferredKeyDown(&f.context, VK_BACK, 0, &original, &modifiers, &wch, &code, &state) &&
              state.Function == FUNCTION_BACKSPACE_SEGMENT, "prefix-only Ctrl+Backspace remains an IME edit");
        f.ime._EnsureDeferredKeyProjection();
        modifiers = 0;
        check(f.ime._ClassifyDeferredKeyDown(&f.context, VK_BACK, 0, &original, &modifiers, &wch, &code, &state) &&
              state.Function == FUNCTION_BACKSPACE, "prefix-only ordinary Backspace remains an IME edit");
        WCHAR mark = L'/';
        _KEYSTROKE_STATE markState{};
        check(f.ime._ClassifyDeferredKeyDown(&f.context, 0xBF, 0, &mark, &modifiers, &wch, &code, &markState) &&
              markState.Function == FUNCTION_PUNCTUATION, "slash ends held-only phrase instead of opening a local mode");
        f.ime._ApplyDeferredKeyProjection(state, 0, VK_BACK);
        check(f.ime._deferredKeyClassificationPending && !f.ime._deferredKeyProjectionValid,
              "phrase Backspace waits for Runtime before classifying queued keys");
    }
    // 组字时只按 Shift 或只按 Ctrl 的左右键是分段光标键，全拼、五笔都一样；锁光标的方案（韩文、注音、越南文、藏文）里 Shift+左右不是分段键，Ctrl+左右照旧是；Shift+退格、带 Win 的 Shift+左右、没有组字时的 Shift+左右都不是。
    {
        const auto classify = [](Fixture &f, UINT code, UINT modifiers) {
            WCHAR wch = 0, original = 0; UINT classified = 0;
            _KEYSTROKE_STATE state{};
            f.ime._ClassifyDeferredKeyDown(&f.context, code, 0, &original, &modifiers, &wch, &classified, &state);
            return state.Function;
        };
        const auto segment = [](KEYSTROKE_FUNCTION function) {
            return function == FUNCTION_MOVE_LEFT_SEGMENT || function == FUNCTION_MOVE_RIGHT_SEGMENT ||
                   function == FUNCTION_BACKSPACE_SEGMENT;
        };
        for (int scheme : {msime::windows::scheme::Quanpin, msime::windows::scheme::Shuangpin,
                           msime::windows::scheme::Wubi}) {
            Fixture f; f.finishSelection(L"nihao", false);
            f.ime._deferredKeyClassificationPending = false; f.ime._deferredKeyProjectionValid = false;
            Global::InputModeScheme = scheme;
            for (UINT modifiers : {1u, 2u}) {
                check(classify(f, VK_LEFT, modifiers) == FUNCTION_MOVE_LEFT_SEGMENT, "Shift/Ctrl+Left composing is a segment caret key");
                check(classify(f, VK_RIGHT, modifiers) == FUNCTION_MOVE_RIGHT_SEGMENT, "Shift/Ctrl+Right composing is a segment caret key");
            }
            check(classify(f, VK_BACK, 2) == FUNCTION_BACKSPACE_SEGMENT, "Ctrl+Backspace composing stays a segment erase");
            check(!segment(classify(f, VK_BACK, 1)), "Shift+Backspace is not a segment key");
            check(!segment(classify(f, VK_LEFT, 3)) && !segment(classify(f, VK_LEFT, 5)),
                  "Shift with Ctrl or Alt is not a segment caret key");
            winDown = true;
            check(!segment(classify(f, VK_LEFT, 1)), "Win+Shift+Left is not a segment caret key");
            winDown = false;
        }
        for (int scheme : {msime::windows::scheme::Korean, msime::windows::scheme::Zhuyin,
                           msime::windows::scheme::Vietnamese, msime::windows::scheme::Tibetan}) {
            Fixture f; f.finishSelection(L"gks", false);
            f.ime._deferredKeyClassificationPending = false; f.ime._deferredKeyProjectionValid = false;
            Global::InputModeScheme = scheme;
            check(!segment(classify(f, VK_LEFT, 1)) && !segment(classify(f, VK_RIGHT, 1)),
                  "Shift+Left/Right is not a segment key where the caret is locked");
            check(classify(f, VK_LEFT, 2) == FUNCTION_MOVE_LEFT_SEGMENT, "Ctrl+Left keeps its segment classification where the caret is locked");
        }
        {
            Fixture f; f.finishSelection(L"", false);
            f.ime._deferredKeyClassificationPending = false; f.ime._deferredKeyProjectionValid = false;
            check(!segment(classify(f, VK_LEFT, 1)) && !segment(classify(f, VK_RIGHT, 1)) &&
                  !segment(classify(f, VK_LEFT, 2)), "caret chords belong to the application with nothing composing");
        }
    }

    struct Case { UINT code; WCHAR wch; KEYSTROKE_FUNCTION continuing; bool applicationKey; };
    const Case cases[] = {
        {'0', L'0', FUNCTION_INPUT, false}, {'A', L'a', FUNCTION_INPUT, false},
        {VK_OEM_PERIOD, L'.', FUNCTION_INPUT, false}, {VK_SPACE, L' ', FUNCTION_CONVERT, false},
        {VK_RETURN, L'\r', FUNCTION_FINALIZE_CANDIDATELISTForVKReturn, true},
        {VK_BACK, L'\b', FUNCTION_BACKSPACE, true}, {VK_ESCAPE, L'\0', FUNCTION_CANCEL, true},
        {VK_TAB, L'\t', FUNCTION_SERVER_CANDIDATE_KEY, true},
        {VK_LEFT, L'\0', FUNCTION_MOVE_LEFT, true}, {VK_DELETE, L'\0', FUNCTION_DELETE, true}
    };
    for (const auto &test : cases) for (bool continues : {true, false}) {
        Fixture f;
        check(f.capture(test.code, test.wch), "tail remains ordered behind unresolved selection");
        check(f.ime._deferredKeyDowns.back().needsClassification, "tail classification deferred");
        f.finishSelection(continues ? L"https://" : L"", continues);
        f.ime._DrainOneDeferredKeyDown();
        if (continues || test.code == 'A') {
            check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == test.continuing,
                  "tail uses actual continuing or fresh composition");
            check(f.ime.applicationText.empty() && !f.ime.applicationKey, "IME tail never sent prematurely to application");
        } else if (test.applicationKey) {
            check(f.ime.applicationKey == test.code && f.ime.applicationText.empty(), "idle editing key uses application barrier");
            check(f.ime.dispatched.empty(), "idle editing key does not reach IME");
        } else {
            check(f.ime.applicationText == std::wstring(1, test.wch), "idle printable tail keeps original text");
            check(f.ime.dispatched.empty(), "idle printable tail does not reach IME");
        }
        check(f.ime.completions == 1, "resolved tail completes its own slot");
    }
    for (auto operation : {FUNCTION_SELECT_BY_NUMBER, FUNCTION_CONVERT, FUNCTION_FINALIZE_CANDIDATELIST,
                           FUNCTION_FINALIZE_CANDIDATELISTForVKReturn, FUNCTION_KOREAN_HANJA_KEY}) {
        Fixture f(operation);
        check(f.capture(VK_BACK, L'\b'), "every uncertain candidate operation captures editing tail");
        f.finishSelection(L"remaining", false);
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == FUNCTION_BACKSPACE,
              "partial choice edits remaining composition");
    }
    for (bool continues : {true, false}) {
        Fixture f(FUNCTION_CONVERT);
        Global::InputModeScheme = msime::windows::scheme::Japanese;
        check(f.capture(VK_SPACE, L' '), "Japanese repeated space captured while conversion unresolved");
        f.finishSelection(continues ? L"kana" : L"", false);
        f.ime._DrainOneDeferredKeyDown();
        check(continues ? f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == FUNCTION_CONVERT
                        : f.ime.applicationText == L" ", "Japanese fallback commit preserves following application space");
    }
    for (bool capturedCaps : {true, false}) {
        Fixture f; capsOn = capturedCaps;
        check(f.capture('A', L'A', 1), "uppercase text captured with original shift");
        capsOn = !capturedCaps; winDown = true;
        f.finishSelection(L"", false); f.ime._DrainOneDeferredKeyDown();
        check(capturedCaps ? f.ime.applicationText == L"A"
                           : f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == FUNCTION_INPUT,
              "classification uses captured Caps and Win state");
        if (!capturedCaps) check(f.ime.observedModifiers == 1 && f.ime.observedCharacter == L'A', "original shifted character and modifiers survive");
    }
    {
        Fixture f; check(f.capture('0', L'@', 6), "AltGr printable character is captured after normalization");
        f.finishSelection(); f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == FUNCTION_INPUT &&
              f.ime.observedCharacter == L'@' && f.ime.observedModifiers == 6, "AltGr retains captured wire modifiers and spelling");
    }
    {
        Fixture f;
        check(!f.capture('A', L'a', 2) && !f.capture('A', L'a', 4), "Ctrl and Alt shortcuts remain outside raw capture");
        winDown = true; check(!f.capture('A', L'a'), "Win shortcuts remain outside raw capture");
        winDown = false; check(!f.capture(VK_LEFT, L'\0', 1), "Shift navigation remains outside raw capture");
    }
    {
        Fixture f; f.capture(VK_RETURN, L'\r'); f.finishSelection();
        f.ime._deferredProjectedImeOpen = false;
        f.ime.dispatchRetry = true; f.ime._DrainOneDeferredKeyDown();
        check(f.ime.retries == 1 && !f.ime._deferredKeyInFlight.needsClassification, "classification fixed before transport retry");
        f.engine.current = {};
        check(f.ime._ResolveDeferredKeyClassification(f.ime._deferredKeyReplayToken) &&
              f.ime._deferredKeyInFlight.keyState.Function == FUNCTION_FINALIZE_CANDIDATELISTForVKReturn,
              "retry never reclassifies against changed state or future projection");
    }
    {
        Fixture f; f.finishSelection(L"", false);
        f.ime._deferredKeyClassificationPending = false; f.ime.pendingApplicationKey = true;
        check(f.capture(VK_RETURN, L'\r') && f.ime._deferredKeyDowns.back().needsClassification,
              "pending application replay captures tail after FIFO emptied");
        f.ime.pendingApplicationKey = false;
        check(f.capture(VK_LEFT, L'\0') && f.ime._deferredKeyDowns.back().needsClassification,
              "captured tail keeps classification sticky after application acknowledgement");
    }
    for (bool disabled : {true, false}) {
        Fixture f; f.capture(VK_RETURN, L'\r'); f.finishSelection();
        f.ime.disabled = disabled; f.thread.focused = !disabled ? false : true;
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.applicationText.empty() && f.ime.dispatched.empty() && !f.ime.applicationKey,
              "disabled keyboard or lost owner never converts classifier failure to input");
    }
    for (bool duringClassifier : {true, false}) {
        Fixture f; f.capture(VK_RETURN, L'\r'); f.finishSelection();
        if (duringClassifier) f.engine.onRead = [&] { f.ime._ClearDeferredKeyDowns(); };
        else f.thread.onGetFocus = [&] { f.ime._ClearDeferredKeyDowns(); };
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.applicationText.empty() && f.ime.dispatched.empty() && !f.ime._hasDeferredKeyInFlight,
              "COM reentry cannot resurrect cleared replay slot");
    }
    {
        Fixture f; f.capture(VK_RETURN, L'\r'); f.finishSelection(L"", false);
        f.ime._serverUnavailableFallbackActive = true; f.ime._DrainOneDeferredKeyDown();
        check(f.ime.applicationKey == VK_RETURN, "offline editing tail keeps application semantics");
    }
    for (bool withPrefix : {false, true}) {
        Fixture f; f.capture('A', L'a'); f.capture('B', L'b'); f.finishSelection(L"", false);
        const auto generation = f.ime._deferredKeyFocusGeneration;
        if (withPrefix) {
            auto prefix = f.ime._deferredKeyDowns.front();
            prefix.kind = CMetasequoiaIME::DeferredKeyDown::Kind::KeyDown;
            prefix.needsClassification = false; prefix.wParam = 'H'; prefix.translatedWch = L'h';
            prefix.keyState.Category = CATEGORY_COMPOSING; prefix.keyState.Function = FUNCTION_INPUT;
            prefix.context->AddRef(); f.ime._deferredAppliedPrefix.push_back(prefix);
        }
        f.engine.onRead = [&] { f.ime._localSessionResetPending = true; };
        f.ime._DrainOneDeferredKeyDown();
        check(!f.ime._hasDeferredKeyInFlight && f.ime._deferredKeyReplayToken == 0 &&
              f.ime._deferredKeyDowns.size() == (withPrefix ? 3u : 2u) &&
              f.ime._deferredKeyFocusGeneration == generation && f.context.refs == (withPrefix ? 4 : 3) &&
              f.ime.dispatched.empty() && f.ime.retries == 0,
              "same-focus reset retains unsent FIFO and ownership without transport retry");
        // 重置仍挂起时不取队首，不派发，也不消耗重试次数。
        for (int i = 0; i < 10; ++i) f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.empty() && f.ime.retries == 0, "pending reset never dispatches retained keys");
        f.engine.onRead = {}; f.ime._localSessionResetPending = false;
        if (withPrefix) {
            f.ime._DrainOneDeferredKeyDown();
            check(f.ime.observedCharacter == L'h', "checkpoint precedes unsent tail");
        }
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.observedCharacter == L'a', "original first tail key resumes");
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.observedCharacter == L'b' && f.ime.dispatched.size() == (withPrefix ? 3u : 2u) &&
              f.ime._deferredKeyDowns.empty() && f.ime._deferredAppliedPrefix.empty() && f.context.refs == 1,
              "reset completion resumes FIFO once and releases references");
    }
    {
        Fixture f; f.capture('A', L'a'); f.finishSelection(L"", false);
        f.engine.onRead = [&] { f.ime._localSessionResetPending = true; };
        for (int i = 0; i < 10; ++i) {
            f.ime._localSessionResetPending = false; f.ime._DrainOneDeferredKeyDown();
            check(!f.ime._deferredKeyDowns.empty() && f.ime._deferredKeyDowns.front().replayAttempts == 0,
                  "classification suspension does not consume send retry budget");
        }
    }
    for (int invalidation = 0; invalidation < 5; ++invalidation) {
        Fixture f; f.capture('A', L'a'); f.finishSelection(L"", false);
        f.engine.onRead = [&] {
            f.ime._localSessionResetPending = true;
            if (invalidation == 0) f.thread.focused = false;
            if (invalidation == 1) f.ime.disabled = true;
            if (invalidation == 2) f.ime.groupedComposition = true;
            if (invalidation == 3) f.document.top = nullptr;
            if (invalidation == 4) foregroundWindow = reinterpret_cast<HWND>(2);
        };
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime._deferredKeyDowns.empty() && !f.ime._hasDeferredKeyInFlight &&
              f.ime.dispatched.empty() && f.context.refs == 1,
              "reset cannot preserve keys after owner loss, disable or ambiguous grouped composition");
    }
    for (int resetQuery : {1, 2}) {
        Fixture f; f.capture('A', L'a'); f.finishSelection(L"", false);
        int queries = 0;
        f.thread.onGetFocus = [&] {
            if (++queries == resetQuery) f.ime._localSessionResetPending = true;
        };
        f.ime._DrainOneDeferredKeyDown();
        check(!f.ime._hasDeferredKeyInFlight && f.ime._deferredKeyDowns.size() == 1 &&
              f.context.refs == 2 && f.ime.dispatched.empty() && f.ime.retries == 0,
              "reset during either real owner query preserves unsent key");
        check(!f.ime._IsDeferredKeyOwnerCurrent(&f.context, f.ime._deferredKeyFocusGeneration, foregroundWindow),
              "application write owner keeps strict reset fence by default");
        f.thread.onGetFocus = {}; f.ime._localSessionResetPending = false;
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 && f.context.refs == 1,
              "owner-query suspension resumes once after reset");
    }
    // 单按左右 Shift 选词与语言切换决议（真实生产 _ResolveDeferredShiftTap）：
    // 键盘停用（非编辑/空上下文）或安全模式只能禁止选词，仍须保留单按 Shift 切换中英文。
    for (bool testDisabled : {true, false}) {
        for (bool shiftToggle : {true, false}) {
            Fixture f;
            f.ime._ClearDeferredKeyDowns();
            FanyUtils::hotkeys = {shiftToggle, true, true};
            shiftCandidateSelectionSupported = true;
            f.ime.disabled = testDisabled;
            f.ime.secure = !testDisabled;
            f.ime._candidateMode = CANDIDATE_INCREMENTAL;
            f.ime.predictionRows = 3;
            CMetasequoiaIME::DeferredKeyDown tap{};
            tap.kind = CMetasequoiaIME::DeferredKeyDown::Kind::ShiftTap;
            tap.context = &f.context;
            tap.wParam = FanyImeProtocol::ShiftSelectSecondCandidate;
            tap.focusGeneration = f.ime._deferredKeyFocusGeneration;
            tap.foregroundWindow = foregroundWindow;
            f.context.AddRef();
            f.ime._deferredKeyDowns.push_back(tap);
            f.ime._DrainOneDeferredKeyDown();
            if (shiftToggle) {
                check(f.ime.preservedDispatched.size() == 1 &&
                          f.ime.preservedDispatched[0] == Global::MetasequoiaIMEGuidImeModePreserveKey &&
                          f.ime.dispatched.empty(),
                      "disabled/secure context falls back to language toggle instead of dropping bare Shift or selecting");
            } else {
                check(f.ime.preservedDispatched.empty() && f.ime.dispatched.empty() && f.ime.completions == 1,
                      "disabled/secure context ignores bare Shift when language toggle is off");
            }
        }
    }
    // 正常可编辑且非安全模式：有足够可见候选时选词，无候选时回落切换中英文，失焦时丢弃。
    {
        Fixture f;
        f.ime._ClearDeferredKeyDowns();
        FanyUtils::hotkeys = {true, true, true};
        shiftCandidateSelectionSupported = true;
        f.ime._candidateMode = CANDIDATE_INCREMENTAL;
        f.engine.host.isValid = true;
        msime::tsf::fakeParsedCandidateSources = {0u, 0u, 0u};
        CMetasequoiaIME::DeferredKeyDown tap{};
        tap.kind = CMetasequoiaIME::DeferredKeyDown::Kind::ShiftTap;
        tap.context = &f.context;
        tap.wParam = FanyImeProtocol::ShiftSelectThirdCandidate;
        tap.focusGeneration = f.ime._deferredKeyFocusGeneration;
        tap.foregroundWindow = foregroundWindow;
        f.context.AddRef();
        f.ime._deferredKeyDowns.push_back(tap);
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == FUNCTION_SELECT_BY_NUMBER &&
                  f.ime.preservedDispatched.empty(),
              "editable non-secure context selects candidate when enough visible rows exist");
    }
    {
        Fixture f;
        f.ime._ClearDeferredKeyDowns();
        FanyUtils::hotkeys = {true, true, true};
        shiftCandidateSelectionSupported = true;
        f.thread.focused = false;
        CMetasequoiaIME::DeferredKeyDown tap{};
        tap.kind = CMetasequoiaIME::DeferredKeyDown::Kind::ShiftTap;
        tap.context = &f.context;
        tap.wParam = FanyImeProtocol::ShiftSelectSecondCandidate;
        tap.focusGeneration = f.ime._deferredKeyFocusGeneration;
        tap.foregroundWindow = foregroundWindow;
        f.context.AddRef();
        f.ime._deferredKeyDowns.push_back(tap);
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.empty() && f.ime.preservedDispatched.empty() && f.ime.completions == 1,
              "lost focus drops queued bare Shift without toggling or selecting");
    }
    // 普通中文组字在屏障后收到小键盘数字：先走 FUNCTION_INPUT 原样上屏并清空投影，后续小键盘数字与空格不再当成组字。
    {
        Fixture f(FUNCTION_INPUT);
        f.ime._deferredKeyDowns.front().context->Release();
        f.ime._deferredKeyDowns.pop_front();
        f.ime._deferredKeyProjectionValid = false;
        f.ime._deferredKeyClassificationPending = false;
        f.engine.current = {L"sj", 2, false, false};
        check(f.capture(0x65u, L'5'), "numpad 5 during ordinary Chinese composition is captured as input");
        check(f.ime._deferredKeyDowns.size() == 1 &&
              f.ime._deferredKeyDowns.back().keyState.Function == FUNCTION_INPUT,
              "numpad 5 enters FUNCTION_INPUT");
        check(f.ime._deferredProjectedInputLength == 0 && f.ime._deferredProjectedRawInput.empty() &&
              !f.ime._deferredProjectedPhraseActive,
              "numpad 5 raw commit clears deferred composition projection");
        check(!f.capture(0x68u, L'8'),
              "following numpad 8 after raw commit is handed to the application instead of composing");
        check(!f.capture(VK_SPACE, L' '),
              "following Space after numpad raw commit is not captured as composition conversion");
    }
    // NumLock 关闭时虚拟键不产出数字字符，不进入小键盘数字提交也不选词。
    {
        Fixture f(FUNCTION_INPUT);
        f.ime._deferredKeyDowns.front().context->Release();
        f.ime._deferredKeyDowns.pop_front();
        f.ime._deferredKeyProjectionValid = false;
        f.ime._deferredKeyClassificationPending = false;
        f.engine.current = {L"sj", 2, false, false};
        check(!f.capture(0x68u, L'\0'),
              "numpad key without ASCII digit character (NumLock off) is not eaten");
    }
    // 专用英文、命令模式和日语方案里，小键盘数字保留选词边界，与 Server 一致。
    {
        Fixture f(FUNCTION_INPUT);
        f.ime._deferredKeyDowns.front().context->Release();
        f.ime._deferredKeyDowns.pop_front();
        f.ime._deferredKeyProjectionValid = false;
        f.ime._deferredKeyClassificationPending = false;
        f.engine.current = {L"ab", 2, false, false};
        Global::DedicatedEnglish.value = true;
        check(f.capture(0x61u, L'1') &&
              f.ime._deferredKeyDowns.back().keyState.Function == FUNCTION_SELECT_BY_NUMBER,
              "dedicated English keeps numpad 1 selecting candidates");
        Global::DedicatedEnglish.value = false;
    }
    {
        Fixture f(FUNCTION_INPUT);
        f.ime._deferredKeyDowns.front().context->Release();
        f.ime._deferredKeyDowns.pop_front();
        f.ime._deferredKeyProjectionValid = false;
        f.ime._deferredKeyClassificationPending = false;
        Global::CommandModeEnabled = true;
        f.engine.current = {L"/d", 2, false, false};
        check(f.capture(0x61u, L'1') &&
              f.ime._deferredKeyDowns.back().keyState.Function == FUNCTION_SELECT_BY_NUMBER,
              "command mode keeps numpad 1 selecting candidates");
        Global::CommandModeEnabled = false;
    }
    // Unicode 模式中小键盘数字继续拼写十六进制并保持组字，Shift+小键盘数字仍选词；非数字合成小键盘键不改写字符也不被吞掉。
    {
        Fixture f(FUNCTION_INPUT);
        f.ime._deferredKeyDowns.front().context->Release();
        f.ime._deferredKeyDowns.pop_front();
        f.ime._deferredKeyProjectionValid = false;
        f.ime._deferredKeyClassificationPending = false;
        f.engine.current = {L"U4e2", 4, true, false, false, false};
        check(f.capture(0x65u, L'5') &&
              f.ime._deferredKeyDowns.back().keyState.Function == FUNCTION_INPUT &&
              f.ime._deferredProjectedRawInput == L"U4e25",
              "Unicode mode keeps composing numpad hex digits without clearing projection");
        check(f.capture(0x61u, L'1', 0b00000001u) &&
              f.ime._deferredKeyDowns.back().keyState.Function == FUNCTION_SELECT_BY_NUMBER,
              "Unicode mode Shift+numpad selects candidates");
        WCHAR outWch = L'X';
        UINT outCode = 0;
        _KEYSTROKE_STATE outState{};
        WCHAR nul = L'\0';
        UINT noMods = 0;
        check(!f.ime._ClassifyDeferredKeyDown(&f.context, 0x65u, 0, &nul, &noMods, &outWch, &outCode, &outState) &&
              outWch == L'\0' && outState.Function == FUNCTION_NONE,
              "Unicode mode does not eat or rewrite non-digit synthetic numpad key");
    }
    // 拆字、符号、临时日语、超级简拼等非普通局部模式（ordinaryComposition=false）在投影和回放重分类两条路径下都保留小键盘选词，不走原文提交。
    for (const std::wstring &sample : {std::wstring(L"Chuo"), std::wstring(L"Sjt"),
                                       std::wstring(L"Rka"), std::wstring(L"ni/")}) {
        for (bool useProjection : {true, false}) {
            Fixture f(FUNCTION_INPUT);
            f.ime._deferredKeyDowns.front().context->Release();
            f.ime._deferredKeyDowns.pop_front();
            f.ime._deferredKeyProjectionValid = false;
            f.ime._deferredKeyClassificationPending = false;
            f.engine.current = {sample, sample.size(), false, false, false, false};
            if (useProjection) {
                f.ime._EnsureDeferredKeyProjection();
                check(!f.ime._deferredProjectedOrdinaryComposition,
                      "deferred projection preserves non-ordinary local mode");
            }
            check(f.capture(0x61u, L'1') &&
                  f.ime._deferredKeyDowns.back().keyState.Function == FUNCTION_SELECT_BY_NUMBER,
                  "non-ordinary local mode keeps numpad 1 selecting candidates");
            check(!f.capture(0x68u, L'\0'),
                  "non-ordinary local mode does not eat non-digit numpad key");
        }
    }
    // 空闲态下在延迟队列里敲下可能进入局部模式的大写前缀（如 C/S/R），后续小键盘数字延后到宿主执行后按真实 ordinaryComposition 分类。
    for (bool localModeEntered : {true, false}) {
        Fixture f(FUNCTION_INPUT);
        f.ime._deferredKeyDowns.front().context->Release();
        f.ime._deferredKeyDowns.pop_front();
        f.ime._deferredKeyProjectionValid = false;
        f.ime._deferredKeyClassificationPending = false;
        f.engine.current = {};
        check(f.capture('C', L'C', 1) && f.ime._deferredKeyClassificationPending &&
              !f.ime._deferredProjectedOrdinaryComposition,
              "uppercase local-mode prefix defers following classification");
        check(f.capture(0x61u, L'1') && f.ime._deferredKeyDowns.back().needsClassification,
              "numpad digit behind uncertain local-mode prefix waits for live host state");
        f.ime._deferredKeyDowns.front().context->Release();
        f.ime._deferredKeyDowns.pop_front();
        f.engine.current = {L"C", 1, false, false, false, !localModeEntered};
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 &&
              f.ime.dispatched[0] == (localModeEntered ? FUNCTION_SELECT_BY_NUMBER : FUNCTION_INPUT),
              "reclassified numpad digit matches live host ordinaryComposition");
    }
    // 双拼组字中的 `/` 可能进入 super_jianpin_slash：其后的小键盘数字须等待宿主状态，不再按空组字放过或误提交。
    {
        Fixture f(FUNCTION_INPUT);
        f.ime._deferredKeyDowns.front().context->Release();
        f.ime._deferredKeyDowns.pop_front();
        Global::InputModeScheme = msime::windows::scheme::Shuangpin;
        Global::CommitWithHighlightedCandPunc = {L'/'};
        f.ime._deferredKeyProjectionValid = false;
        f.ime._deferredKeyClassificationPending = false;
        f.engine.current = {L"ni", 2, false, false, false, true};
        check(f.capture(0xBFu, L'/') &&
              f.ime._deferredKeyDowns.back().keyState.Function == FUNCTION_PUNCTUATION &&
              f.ime._deferredKeyClassificationPending,
              "Shuangpin composing slash arms classification barrier for super_jianpin_slash");
        check(f.capture(0x61u, L'1') && f.ime._deferredKeyDowns.back().needsClassification,
              "numpad 1 behind Shuangpin slash waits for host mode");
        f.ime._deferredKeyDowns.front().context->Release();
        f.ime._deferredKeyDowns.pop_front();
        f.engine.current = {L"ni/", 3, false, false, false, false};
        f.ime._DrainOneDeferredKeyDown();
        check(f.ime.dispatched.size() == 1 && f.ime.dispatched[0] == FUNCTION_SELECT_BY_NUMBER,
              "numpad 1 after Shuangpin slash entering super_jianpin selects candidate");
        Global::CommitWithHighlightedCandPunc.clear();
        Global::InputModeScheme = msime::windows::scheme::Quanpin;
    }
    std::printf("deferred selection classification: %d checks, %d failures\n", checks, failures);
    return failures ? 1 : 0;
}
'''



def between(source: str, start: str, end: str) -> str:
    begin = source.index(start)
    return source[begin:source.index(end, begin)]


def main() -> int:
    compiler = shutil.which("clang++") or shutil.which("g++") or shutil.which("c++")
    if compiler is None:
        print("skipped: C++ compiler unavailable for Windows deferred classification regression")
        return 0
    sink = (ROOT / "platforms/windows/tsf/Key/KeyEventSink.cpp").read_text()
    header = (ROOT / "platforms/windows/tsf/IME/MetasequoiaIME.h").read_text()
    handler = (ROOT / "platforms/windows/tsf/Key/KeyHandler.cpp").read_text()
    owner_start = header.index("    bool _IsDeferredKeyOwnerCurrent(")
    owner_declaration = header[owner_start:header.index(";", owner_start) + 1]
    types = (ROOT / "platforms/windows/tsf/IME/MetasequoiaIMEBaseStructure.h").read_text()
    types = between(types, "enum KEYSTROKE_CATEGORY", "struct _PUNCTUATION")
    virtual_keys = {
        "BACK": 8, "TAB": 9, "RETURN": 13, "SHIFT": 16, "CONTROL": 17, "MENU": 18,
        "CAPITAL": 20, "ESCAPE": 27, "SPACE": 32, "PRIOR": 33, "NEXT": 34,
        "END": 35, "HOME": 36, "LEFT": 37, "UP": 38, "RIGHT": 39, "DOWN": 40,
        "INSERT": 45, "DELETE": 46, "LWIN": 91, "RWIN": 92, "LSHIFT": 160,
        "RSHIFT": 161, "LCONTROL": 162, "RCONTROL": 163, "LMENU": 164, "RMENU": 165,
        "OEM_1": 186, "OEM_PLUS": 187, "OEM_COMMA": 188, "OEM_MINUS": 189,
        "OEM_PERIOD": 190, "OEM_4": 219, "OEM_6": 221, "PACKET": 231,
    }
    vk = "\n".join(f"[[maybe_unused]] constexpr UINT VK_{name} = {value};" for name, value in virtual_keys.items())
    declaration = between(header, "    bool _ClassifyDeferredKeyDown(", "    bool _QueueDeferredKeyDown(")
    queue_type = between(header, "    struct DeferredKeyDown", "    enum class KeyDownDispatchResult")
    shadow = between(sink, "struct DeferredShadowState", "bool IsRecoverableDeferredPrefix(")
    dispatch_type = between(header, "    enum class KeyDownDispatchResult", "    bool _HasGroupedPanelComposition")
    segment = between(sink, "KEYSTROKE_FUNCTION SegmentEditFunction(", "\n}\n") + "\n}\n"
    harness = HARNESS.replace("    // 生产焦点声明", owner_declaration).replace("// 生产分段编辑规则", segment).replace("    // 生产派发类型", dispatch_type).replace("// 生产按键类型与虚拟键码", types + vk).replace(
        "// 生产投影规则", shadow).replace("    // 生产队列类型", queue_type).replace(
        "    // 生产分类声明", declaration)
    body = between(handler, "bool CMetasequoiaIME::_IsDeferredKeyOwnerCurrent(", "bool CMetasequoiaIME::_IsDeferredApplicationTextCurrent(")
    body += between(sink, "void CMetasequoiaIME::_EnsureDeferredKeyProjection()", "void CMetasequoiaIME::_ApplyDeferredPreservedKeyProjection(")
    body += between(sink, "void CMetasequoiaIME::_ArmDeferredRecoveryForTransport(", "bool CMetasequoiaIME::_ClassifyDeferredKeyDown(")
    body += between(sink, "bool CMetasequoiaIME::_ClassifyDeferredKeyDown(", "//+---------------------------------------------------------------------------")
    body += between(sink, "bool CMetasequoiaIME::_QueueDeferredKeyDown(", "bool CMetasequoiaIME::_QueueDeferredPreservedKey(")
    body += between(sink, "bool CMetasequoiaIME::_ResolveDeferredKeyClassification(", "//+---------------------------------------------------------------------------")
    shift_tap = (ROOT / "platforms/windows/tsf/Key/ShiftCandidateTap.cpp").read_text()
    body += shift_tap[shift_tap.index("bool CMetasequoiaIME::_ResolveDeferredShiftTap("):]
    with tempfile.TemporaryDirectory(prefix="msime-deferred-classification-") as directory:
        unit = pathlib.Path(directory) / "classification.cpp"
        binary = pathlib.Path(directory) / "classification"
        unit.write_text(harness + body + TESTS)
        subprocess.run([compiler, "-std=c++17", "-Wall", "-Wextra", "-Werror", "-DMSIME_EDITION_FULL",
                        "-I" + str(ROOT / "platforms/windows/common"),
                        "-I" + str(ROOT / "platforms/windows/src/input"),
                        "-I" + str(ROOT / "crates/host-api/include"),
                        "-I" + str(ROOT / "platforms/windows/tsf/Global"),
                        "-I" + str(ROOT / "platforms/windows/tsf"), str(unit), "-o", str(binary)], check=True)
        return subprocess.run([str(binary)], check=False).returncode


if __name__ == "__main__":
    raise SystemExit(main())
