#!/usr/bin/env python3
"""编译执行真实的重复标点处理函数：武装在排队期间过期时，这颗键必须和没被认领时走同一条标点路径。"""
from __future__ import annotations
import pathlib
import shutil
import subprocess
import tempfile

ROOT = pathlib.Path(__file__).resolve().parent.parent
TSF = ROOT / 'platforms/windows/tsf'

HARNESS = r'''
#include <atomic>
#include <codecvt>
#include <cstdint>
#include <cstdio>
#include <cwctype>
#include <locale>
#include <optional>
#include <string>
#include <unordered_set>
#define MSIME_EDITION_FULL 1
#include "PairedPunctuationHostPolicy.h"
#include "PunctuationModePolicy.h"
#include "CandidatePunctuationKeyPolicy.h"
#include "CharacterWidthText.h"
#include "HostPunctuationResult.h"
#include "InputSchemeTraits.h"
#include "SmartPunctuationForwardedKey.h"

#define _In_
using WCHAR = wchar_t;
using BOOL = int;
using UINT = unsigned;
using LONG = long;
using ULONG = unsigned long;
using HRESULT = int;
using TfEditCookie = int;
using TfClientId = unsigned;
using HWND = void *;
constexpr BOOL FALSE = 0;
constexpr HRESULT S_OK = 0, E_FAIL = -2, E_INVALIDARG = -3;
constexpr int CP_UTF8 = 0, MB_ERR_INVALID_CHARS = 0, ERROR_BROKEN_PIPE = 109, TF_DEFAULT_SELECTION = 0;
constexpr int TF_ANCHOR_START = 0, TF_ANCHOR_END = 1;
constexpr UINT VK_DECIMAL = 0x6E, VK_OEM_PERIOD = 0xBE, VK_OEM_1 = 0xBA, VK_OEM_COMMA = 0xBC;
enum : UINT {
    VK_SHIFT = 0x10, VK_CONTROL, VK_MENU, VK_CAPITAL = 0x14, VK_LSHIFT = 0xa0, VK_RSHIFT, VK_LCONTROL,
    VK_RCONTROL, VK_LMENU, VK_RMENU, VK_BACK = 8, VK_TAB, VK_RETURN = 13, VK_ESCAPE = 27,
    VK_PRIOR = 33, VK_NEXT, VK_END, VK_HOME, VK_LEFT, VK_UP, VK_RIGHT, VK_DOWN, VK_INSERT = 45,
    VK_DELETE, VK_LWIN = 91, VK_RWIN,
};
int GetAsyncKeyState(UINT) { return 0; }
constexpr uint64_t FANY_IME_NO_REQUEST_ID = 0;
bool SUCCEEDED(HRESULT hr) { return hr >= 0; }
bool FAILED(HRESULT hr) { return hr < 0; }
HRESULT HRESULT_FROM_WIN32(int code) { return -code; }
int MultiByteToWideChar(int, int, const char *, int, WCHAR *, int) { return 0; }
unsigned long long GetTickCount64() { return 1000; }
HWND GetForegroundWindow() { return nullptr; }
void DebugTsfSmartPunctuation(WCHAR, bool, bool) {}
void SendPairedPunctuationAutoClosedToServerViaNamedPipe(WCHAR) {}
WCHAR GetPairedPunctuationClosing(const std::wstring &) { return 0; }
struct PerfTimer { double ElapsedMs() const { return 0; } };

namespace Global {
WCHAR LayoutCharacterOfForwardedKey(UINT code) { return code == L'A' ? L'a' : 0; }
bool fullwidth = false;
constexpr int MetasequoiaIMEGuidCompartmentDoubleSingleByte = 0;
std::atomic<bool> SmartPunctuationEnabled{true};
std::atomic<bool> SmartPunctuationDirectDigitEnabled{true};
std::atomic<bool> SmartPunctuationDirectLetterEnabled{true};
std::atomic<bool> PairedPunctuationEnabled{false};
std::atomic<bool> CapsLockAsciiPunctuationEnabled{false};
std::atomic<bool> CapsLockEnabled{false};
std::atomic<int> PunctuationLockMode{PunctuationLock::Follow};
std::atomic<int> InputModeScheme{msime::windows::scheme::Quanpin};
struct DedicatedEnglishStub {
    bool on = false;
    bool active(unsigned long long) const { return on; }
} DedicatedEnglish;
std::wstring current_process_name = L"qq.exe";
const std::unordered_set<WCHAR> CommitWithHighlightedCandPunc = {L',', L'.', L';'};
WCHAR FullWidthCharTable[0x5f];
enum class DataFromServerMsgType { Normal, CommitExactText, TransportUnavailable };
}
struct FanyImeNamedpipeDataToTsf { Global::DataFromServerMsgType msg_type; const WCHAR *candidate_string; };
FanyImeNamedpipeDataToTsf *TryReadDataFromServerPipeWithTimeout(uint64_t) { return nullptr; }
struct FanyImeQuickPhraseCursorPipe {
    static std::optional<std::size_t> SuffixUnits(Global::DataFromServerMsgType, bool) { return std::nullopt; }
};
namespace msime::tsf {
struct EngineView {
    std::string editing_text;
};
struct EngineResult {
    bool handled = false, has_commit = false;
    std::string commit;
    std::optional<std::string> commit_cursor_suffix;
    EngineView view;
};
struct EngineSessionAdapter {
    static bool parse_result(const std::string &, EngineResult *, std::string *) { return false; }
};
// 宿主会话的视图只取组字与否：editing_text 非空就是在组字。
template<class Host> bool HostView(Host &host, EngineResult *view) {
    view->view.editing_text = host.composition;
    return true;
}
inline bool HostViewComposes(const EngineView &view) { return !view.editing_text.empty(); }
}

struct CStringRange {
    std::wstring text;
    void Set(const WCHAR *s, std::size_t n) { text.assign(s, n); }
};
struct ITfRange {
    HRESULT Collapse(TfEditCookie, int) { return S_OK; }
    void Release() {}
};
struct TF_SELECTION { ITfRange *range = nullptr; };
struct ITfThreadMgr {};
struct CCompartment {
    CCompartment(ITfThreadMgr *, TfClientId, int) {}
    void _GetCompartmentBOOL(BOOL &value) { value = Global::fullwidth; }
};
namespace FanyUtils {
std::wstring string_to_wstring(const std::string &text) {
    return std::wstring_convert<std::codecvt_utf8_utf16<wchar_t>>{}.from_bytes(text);
}
std::string wstring_to_string(const std::wstring &text) {
    return std::wstring_convert<std::codecvt_utf8_utf16<wchar_t>>{}.to_bytes(text);
}
}
// 没有选区的文档：原地改写走不通，读不回前文的宿主（QQ）也是这样。
struct ITfContext {
    HRESULT GetSelection(TfEditCookie, int, ULONG, TF_SELECTION *, ULONG *fetched) { *fetched = 0; return E_FAIL; }
    HRESULT SetSelection(TfEditCookie, ULONG, TF_SELECTION *) { return S_OK; }
};
HRESULT SafeRangeShiftStart(ITfRange *, TfEditCookie, LONG, LONG *) { return E_FAIL; }
HRESULT SafeRangeSetText(ITfRange *, TfEditCookie, int, const WCHAR *, LONG) { return E_FAIL; }

struct Host {
    int calls = 0;
    // 宿主会话里还没上屏的组字，以及它被丢掉的次数。
    std::string composition;
    int cancels = 0;
    bool valid() const { return true; }
    bool punctuation(uint8_t, std::string *, std::string *) { ++calls; return false; }
};
class CCompositionProcessorEngine {
public:
    Host host;
    bool punctuationMode = true;
    bool doubleSingleByteMode = false;
    int getPunctuationCalls = 0;
    Host *GetHostEngineAdapter() { return &host; }
    BOOL GetPunctuationMode(ITfThreadMgr *, TfClientId) { return punctuationMode; }
    BOOL GetDoubleSingleByteMode(ITfThreadMgr *, TfClientId) { return doubleSingleByteMode; }
    BOOL IsPunctuation(WCHAR wch) { return GetPunctuation(wch) != nullptr; }
    BOOL IsDoubleSingleByte(WCHAR wch) { return wch >= 0x20 && wch < 0x7f; }
    void BalanceNestPairAfterAutoClose(WCHAR) {}
    const WCHAR *GetPunctuation(WCHAR key) {
        switch (key) {
        case L',': return L"，";
        case L'.': return L"。";
        case L':': return L"：";
        case L';': return L"；";
        case L'_': return L"——";
        case L'"': return L"“";
        case L'!': return L"!";
        default: return nullptr;
        }
    }
    static BOOL IsSmartAsciiPunctuationKey(WCHAR);
    std::wstring ResolvePunctuation(WCHAR, WCHAR);
};
struct CCandidateListUIPresenter;
enum CANDIDATE_MODE { CANDIDATE_NONE, CANDIDATE_ORIGINAL, CANDIDATE_INCREMENTAL };

class CMetasequoiaIME {
public:
    CCompositionProcessorEngine engine;
    CCompositionProcessorEngine *_pCompositionProcessorEngine = &engine;
    CCandidateListUIPresenter *_pCandidateListUIPresenter = nullptr;
    ITfThreadMgr *_pThreadMgr = nullptr;
    TfClientId _tfClientId = 0;
    CANDIDATE_MODE _candidateMode = CANDIDATE_NONE;

    // 文档：光标停在末尾。readable 为假时读不回前文（QQ 这类宿主），只能靠前文影子。
    std::wstring document;
    bool readable = false;
    std::wstring rewrites;
    WCHAR armedSpace = 0;
    int spaceArms = 0;

    WCHAR _smartPunctuationShadowChar = 0;
    bool _smartPunctuationShadowValid = false;
    WCHAR _smartPunctuationKey = 0;
    WCHAR _smartPunctuationPrecedingChar = 0;
    bool _smartPunctuationCommittedAscii = false;
    bool _smartPunctuationAsciiRejected = false;
    unsigned long long _smartPunctuationCommitTick = 0;
    uint64_t _smartPunctuationFocusToken = 0;
    HWND _smartPunctuationForegroundWindow = nullptr;
    bool _smartPunctuationSpaceArmed = false;
    WCHAR _smartPunctuationSpaceChinese = 0;
    WCHAR _smartPunctuationSpaceBeforeChar = 0;
    uint64_t _smartPunctuationSpaceFocusToken = 0;
    HWND _smartPunctuationSpaceForegroundWindow = nullptr;
    bool _smartPunctuationSpaceInterrupted = false;
    bool _smartPunctuationRevertArmed = false;
    WCHAR _smartPunctuationRevertAscii = 0;
    WCHAR _smartPunctuationRevertChinese = 0;
    WCHAR _smartPunctuationRevertBeforeChar = 0;
    bool _smartPunctuationRevertTrailing = false;
    uint64_t _smartPunctuationRevertFocusToken = 0;
    HWND _smartPunctuationRevertForegroundWindow = nullptr;
    unsigned long long _smartPunctuationRevertDeadline = 0;

    // TSF 组字中：写入标点替换正在组的那段，文档只记已上屏的文字。failWrites 让写入失败。
    bool composing = false;
    bool failWrites = false;
    bool _IsComposing() const { return composing; }
    bool _CancelHostComposition() {
        ++engine.host.cancels;
        engine.host.composition.clear();
        return true;
    }
    uint64_t _CaptureFocusSessionToken() const { return 7; }
    bool _QueueRepeatedSmartPunctuationReplacement(WCHAR) { return false; }
    HRESULT _ApplyHostCompositionResult(TfEditCookie, ITfContext *, const msime::tsf::EngineResult &) { return S_OK; }
    HRESULT _CommitServerExactText(TfEditCookie, ITfContext *, const WCHAR *, std::optional<std::size_t>) { return S_OK; }
    bool _TryStepOverPairedPunctuation(TfEditCookie, ITfContext *, WCHAR) { return false; }
    HRESULT _InsertTextToComposition(TfEditCookie, ITfContext *, CStringRange *text) {
        if (!composing || failWrites) return E_FAIL;
        document += text->text;
        return S_OK;
    }
    HRESULT _AddComposingAndChar(TfEditCookie, ITfContext *, CStringRange *) { return E_FAIL; }
    HRESULT _AddCharAndFinalize(TfEditCookie, ITfContext *, CStringRange *text) { document += text->text; return S_OK; }
    void _HandleCompleteCommitFirst(TfEditCookie, ITfContext *) {}
    void _HandleComplete(TfEditCookie, ITfContext *) {}
    void _HandleCancel(TfEditCookie, ITfContext *) {}
    void _PushPairedPunctuation(WCHAR, WCHAR) {}
    void _QueuePairedPunctuationCaretMove(int) {}
    void _ArmSmartPunctuationSpace(WCHAR chinese, bool autoClosedPair, WCHAR) {
        ++spaceArms;
        armedSpace = autoClosedPair ? 0 : chinese;
    }
    WCHAR _GetPrecedingDocumentChar(TfEditCookie, ITfContext *) {
        return readable && !document.empty() ? document.back() : 0;
    }
    bool _SmartPunctuationFingerprintMatches(TfEditCookie, ITfContext *, WCHAR) { return true; }
    bool _SmartPunctuationTrailingSpaceMatches(TfEditCookie, ITfContext *, WCHAR, WCHAR) { return true; }
    // 读不回前文的宿主经 SendInput 改写：删掉 deletes 个字，再打出替换的字。
    bool _QueueSmartPunctuationRewrite(WCHAR replacement, WCHAR trailing = 0, int deletes = 1) {
        if (document.size() < static_cast<std::size_t>(deletes)) return false;
        document.erase(document.size() - deletes);
        document.push_back(replacement);
        if (trailing != 0) document.push_back(trailing);
        rewrites.push_back(replacement);
        return true;
    }

    std::wstring _PrefetchPunctuationCommitText(UINT code, WCHAR wch);
    HRESULT _HandleCompositionPunctuation(TfEditCookie ec, ITfContext *pContext, UINT code, WCHAR wch,
                                          uint64_t requestId, const std::wstring &prefetchedText);
    HRESULT _HandleCompositionDoubleSingleByte(TfEditCookie ec, ITfContext *pContext, WCHAR wch);
    HRESULT _HandleSmartPunctuationRevert(TfEditCookie ec, ITfContext *pContext, UINT code, WCHAR wch);
    WCHAR _GetPrecedingCharForSmartPunctuation(TfEditCookie ec, ITfContext *pContext);
    std::wstring _ResolveSmartPunctuation(WCHAR wch, WCHAR precedingChar);
    void _ResetSmartPunctuationHistory();
    void _ClearSmartPunctuationSpace();
    void _ClearSmartPunctuationRevert();
    void _InvalidateSmartPunctuationShadow();
    void _UpdateSmartPunctuationShadow(UINT code, WCHAR wch, bool isEaten);
    void _NoteSmartPunctuationDocumentText(WCHAR wch);
};

// 生产代码
'''

TESTS = r'''
int checks = 0, failures = 0;
void check(bool condition, const char *what) {
    ++checks;
    if (!condition) { ++failures; std::fprintf(stderr, "FAIL: %s\n", what); }
}

// 「1.」已经在文档里，前文影子记着那个 `.`（空格转换把「。」改回 `.` 之后就是这样），重复标点的武装已过期。
void prepare(CMetasequoiaIME &ime, const std::wstring &document, bool readable, bool shadow) {
    ime.document = document;
    ime.readable = readable;
    ime._smartPunctuationShadowValid = shadow;
    ime._smartPunctuationShadowChar = shadow ? document.back() : 0;
}

// 不经过屏障时同一颗键的处理：_IsKeyEaten 分成 FUNCTION_PUNCTUATION，按键线程定下预取文本，编辑会话里调 _HandleCompositionPunctuation。
void normalPunctuation(CMetasequoiaIME &ime, UINT code, WCHAR wch) {
    ime._HandleCompositionPunctuation(0, nullptr, code, wch, FANY_IME_NO_REQUEST_ID,
                                      ime._PrefetchPunctuationCommitText(code, wch));
}

void expectSameAsNormal(const std::wstring &document, bool readable, bool shadow, UINT code, WCHAR wch,
                        const std::wstring &expected, const char *what) {
    ITfContext context;
    CMetasequoiaIME expired, normal;
    prepare(expired, document, readable, shadow);
    prepare(normal, document, readable, shadow);
    const HRESULT hr = expired._HandleSmartPunctuationRevert(0, &context, code, wch);
    normalPunctuation(normal, code, wch);
    check(hr == S_OK, what);
    check(expired.document == expected, what);
    check(expired.document == normal.document, what);
    check(expired._smartPunctuationShadowValid == normal._smartPunctuationShadowValid &&
              expired._smartPunctuationShadowChar == normal._smartPunctuationShadowChar,
          what);
    check(expired.spaceArms == normal.spaceArms && expired.armedSpace == normal.armedSpace, what);
    check(expired._smartPunctuationKey == normal._smartPunctuationKey &&
              expired._smartPunctuationPrecedingChar == normal._smartPunctuationPrecedingChar &&
              expired._smartPunctuationCommittedAscii == normal._smartPunctuationCommittedAscii,
          what);
}

int main() {
    for (int i = 0; i < 0x5f; ++i) Global::FullWidthCharTable[i] = static_cast<WCHAR>(i == 0 ? 0x3000 : 0xFF00 + i);

    // #12292：带屏障时英文直通也可能给出字符。字母后已经插入标点，切中文再按冒号应读到最新前文。
    for (bool readable : {false, true}) {
        for (WCHAR forwarded : {L',', L'.', L':'}) {
            CMetasequoiaIME ime;
            ime.readable = readable;
            ime._UpdateSmartPunctuationShadow(L'A', 0, false);
            ime.document = L"a";
            const UINT code = forwarded == L',' ? VK_OEM_COMMA : forwarded == L'.' ? VK_OEM_PERIOD : VK_OEM_1;
            ime._UpdateSmartPunctuationShadow(code, forwarded, false);
            ime.document += forwarded;
            ime._UpdateSmartPunctuationShadow(VK_SHIFT, 0, false);
            ime._UpdateSmartPunctuationShadow(VK_OEM_1, L':', true);
            normalPunctuation(ime, VK_OEM_1, L':');
            check(ime.document == std::wstring(L"a") + forwarded + L"：", "转发标点后不能沿用更早的字母前文");
        }
    }
    for (bool direct : {false, true}) {
        CMetasequoiaIME ime;
        Global::SmartPunctuationDirectLetterEnabled = direct;
        ime._UpdateSmartPunctuationShadow(L'A', 0, false);
        ime.document = L"a";
        ime._UpdateSmartPunctuationShadow(VK_SHIFT, 0, false);
        ime._UpdateSmartPunctuationShadow(VK_OEM_1, L':', true);
        normalPunctuation(ime, VK_OEM_1, L':');
        check(ime.document == (direct ? L"a:" : L"a："), "紧跟字母时按字母直出开关决议");
    }
    Global::SmartPunctuationDirectLetterEnabled = true;

    // 1. 问题本身：「1.」之后再按 `.`，前文是 `.` 不是数字，正常决议出「。」。修复前这里写进的是 `.`，得到「1..」。
    {
        ITfContext context;
        CMetasequoiaIME ime;
        prepare(ime, L"1.", false, true);
        check(ime._HandleSmartPunctuationRevert(0, &context, VK_OEM_PERIOD, L'.') == S_OK, "过期的重复标点仍然处理成功");
        check(ime.document == L"1.。", "过期后按前文决议：「1.」后再按 . 得到「1.。」");
        check(ime._smartPunctuationShadowValid && ime._smartPunctuationShadowChar == L'。', "写入后前文影子记下「。」");
        check(ime.spaceArms == 1 && ime.armedSpace == L'。', "和普通标点一样武装空格转换");
        check(ime._smartPunctuationKey == L'.' && !ime._smartPunctuationCommittedAscii,
              "和普通标点一样记下重复标点的历史");
        check(ime.rewrites.empty(), "过期时不再改写前面那个标点");
    }
    expectSameAsNormal(L"1.", false, true, VK_OEM_PERIOD, L'.', L"1.。", "读不回前文的宿主：与普通标点路径一致");
    expectSameAsNormal(L"1.", true, false, VK_OEM_PERIOD, L'.', L"1.。", "读得回前文的宿主：与普通标点路径一致");
    // 2. 前文是数字时，普通路径直出 ASCII，过期路径也一样。
    expectSameAsNormal(L"x1", false, true, VK_OEM_PERIOD, L'.', L"x1.", "数字后：与普通路径一样直出 .");
    expectSameAsNormal(L"x1", false, true, VK_OEM_COMMA, L',', L"x1,", "数字后的逗号：直出 ,");
    // 3. 不在智能标点名单里的键按键线程预取的中文标点上屏。
    expectSameAsNormal(L"a;", false, true, VK_OEM_1, L';', L"a;；", "非智能标点键：出中文分号");
    // 4. 小键盘的点在中文标点下也出 ASCII，过期路径要拿到虚拟键才分得出来。
    expectSameAsNormal(L"中.", false, true, VK_DECIMAL, L'.', L"中..", "小键盘的点：照常出 ASCII");
    // 5. 智能标点总开关关掉时，按键线程预取中文标点。
    Global::SmartPunctuationEnabled = false;
    expectSameAsNormal(L"1.", false, true, VK_OEM_PERIOD, L'.', L"1.。", "智能标点关闭：出中文句号");
    Global::SmartPunctuationEnabled = true;

    // 6. 排队期间切成了英文标点：不再是标点键，开着全角就按全角写，否则原样写下并记进前文影子。
    {
        ITfContext context;
        CMetasequoiaIME ime;
        prepare(ime, L"1.", false, true);
        ime.engine.punctuationMode = false;
        ime.engine.doubleSingleByteMode = true;
        check(ime._HandleSmartPunctuationRevert(0, &context, VK_OEM_PERIOD, L'.') == S_OK, "全角：处理成功");
        check(ime.document == std::wstring(L"1.") + static_cast<WCHAR>(0xFF0E), "全角模式：写全角点");
    }
    {
        ITfContext context;
        CMetasequoiaIME ime;
        prepare(ime, L"1;", false, false);
        ime.engine.punctuationMode = false;
        check(ime._HandleSmartPunctuationRevert(0, &context, VK_OEM_1, L';') == S_OK, "英文标点：处理成功");
        check(ime.document == L"1;;", "英文标点：原样写下按的字");
        check(ime._smartPunctuationShadowValid && ime._smartPunctuationShadowChar == L';',
              "英文标点：写下的字记进前文影子");
        check(ime.spaceArms == 0, "英文标点：不武装空格转换");
    }

    // 7. 武装换成了别的键（同一次排队里又转换了另一个标点）：这颗键同样按普通标点处理。
    {
        ITfContext context;
        CMetasequoiaIME ime;
        prepare(ime, L"1.", false, true);
        ime._smartPunctuationRevertArmed = true;
        ime._smartPunctuationRevertAscii = L',';
        ime._smartPunctuationRevertChinese = L'，';
        check(ime._HandleSmartPunctuationRevert(0, &context, VK_OEM_PERIOD, L'.') == S_OK, "武装是别的键：处理成功");
        check(ime.document == L"1.。" && ime.rewrites.empty(), "武装是别的键：按普通标点出「。」，不改写前文");
        check(!ime._smartPunctuationRevertArmed, "武装是别的键：武装被消费");
    }

    // 8. 回归：窗口内的重复标点仍然把前面的 ASCII 换回中文，不多写一个字。
    {
        ITfContext context;
        CMetasequoiaIME ime;
        prepare(ime, L"1.", false, true);
        ime._smartPunctuationRevertArmed = true;
        ime._smartPunctuationRevertAscii = L'.';
        ime._smartPunctuationRevertChinese = L'。';
        check(ime._HandleSmartPunctuationRevert(0, &context, VK_OEM_PERIOD, L'.') == S_OK, "窗口内：处理成功");
        check(ime.document == L"1。" && ime.rewrites == L"。", "窗口内：把 . 换回「。」");
        check(ime._smartPunctuationShadowValid && ime._smartPunctuationShadowChar == L'。', "窗口内：前文影子是「。」");
        check(ime.spaceArms == 0 && !ime._smartPunctuationRevertArmed, "窗口内：不另外武装，武装被消费");
    }
    // 9. 空格转换补了空格（「1, 」）：窗口内再按 `,` 把标点连空格一起换回「，」。
    {
        ITfContext context;
        CMetasequoiaIME ime;
        prepare(ime, L"1, ", false, true);
        ime._smartPunctuationRevertArmed = true;
        ime._smartPunctuationRevertAscii = L',';
        ime._smartPunctuationRevertChinese = L'，';
        ime._smartPunctuationRevertTrailing = true;
        check(ime._HandleSmartPunctuationRevert(0, &context, VK_OEM_COMMA, L',') == S_OK, "补了空格：处理成功");
        check(ime.document == L"1，" && ime.rewrites == L"，", "补了空格：连空格一起换回「，」");
        check(!ime._smartPunctuationRevertArmed && !ime._smartPunctuationRevertTrailing, "补了空格：武装被消费");
    }
    // 读得回前文时，光标前不是空格就不改写，按这颗键照常补一个中文标点。
    {
        ITfContext context;
        CMetasequoiaIME ime;
        prepare(ime, L"1,", true, false);
        ime._smartPunctuationRevertArmed = true;
        ime._smartPunctuationRevertAscii = L',';
        ime._smartPunctuationRevertChinese = L'，';
        ime._smartPunctuationRevertTrailing = true;
        check(ime._HandleSmartPunctuationRevert(0, &context, VK_OEM_COMMA, L',') == S_OK, "空格已删：处理成功");
        check(ime.document == L"1,，" && ime.rewrites.empty(), "空格已删：不改写前文");
    }
    {
        ITfContext context;
        CMetasequoiaIME ime;
        check(ime._HandleSmartPunctuationRevert(0, &context, 0, 0) == E_INVALIDARG && ime.document.empty(),
              "没有字符的键仍然拒绝");
    }

    // 标点预取使用真实共享宽度映射；关闭后恢复原标点，小键盘小数点保留原规则。
    {
        CMetasequoiaIME ime;
        const bool smartPunctuation = Global::SmartPunctuationEnabled.exchange(false);
        Global::fullwidth = true;
        check(ime._PrefetchPunctuationCommitText(0, L'!') == L"！", "全角：预取 ASCII 标点转全角");
        check(ime._PrefetchPunctuationCommitText(0, L':') == L"：", "全角：中文标点保持");
        check(ime._PrefetchPunctuationCommitText(VK_DECIMAL, L'.') == L".", "全角：小键盘小数点保持");
        Global::fullwidth = false;
        check(ime._PrefetchPunctuationCommitText(0, L'!') == L"!", "半角：预取 ASCII 标点保持");
        Global::SmartPunctuationEnabled.store(smartPunctuation);
    }

    // 大写锁定时使用英文标点（#11789）：空闲态经预取和直接处理都输出 ASCII（全角下输出全角），
    // 不受中文标点表和成对补全影响；开关关、大写锁定关、固定中文标点或组字中保持原行为。
    {
        CMetasequoiaIME ime;
        Global::CapsLockAsciiPunctuationEnabled.store(true);
        Global::CapsLockEnabled.store(true);
        Global::PunctuationLockMode.store(Global::PunctuationLock::Follow);
        Global::InputModeScheme.store(msime::windows::scheme::Quanpin);
        Global::fullwidth = false;
        check(ime._PrefetchPunctuationCommitText(0, L'_') == L"_", "大写锁定开启：预取下划线为 ASCII");
        check(ime._PrefetchPunctuationCommitText(VK_OEM_PERIOD, L'.') == L".", "大写锁定开启：预取句点为 ASCII");
        check(ime._HandleCompositionPunctuation(0, nullptr, 0, L'_', FANY_IME_NO_REQUEST_ID, L"") == S_OK,
              "大写锁定开启：直接处理下划线成功");
        check(ime.document == L"_", "大写锁定开启：直接处理下划线输出 ASCII 而非破折号");
        ime.document.clear();
        check(ime._HandleCompositionPunctuation(0, nullptr, VK_OEM_COMMA, L',', FANY_IME_NO_REQUEST_ID, L"") == S_OK,
              "大写锁定开启：直接处理逗号成功");
        check(ime.document == L",", "大写锁定开启：直接处理逗号输出 ASCII 而非中文逗号");
        // 全角模式下按全角展开。
        Global::fullwidth = true;
        check(ime._PrefetchPunctuationCommitText(0, L'_') == L"＿", "大写锁定+全角：预取下划线转全角");
        ime.document.clear();
        check(ime._HandleCompositionPunctuation(0, nullptr, VK_OEM_PERIOD, L'.', FANY_IME_NO_REQUEST_ID, L"") == S_OK,
              "大写锁定+全角：直接处理句点成功");
        check(ime.document == L"．", "大写锁定+全角：直接处理句点输出全角点");
        Global::fullwidth = false;
        // 固定中文标点时，大写锁定仍输出中文标点。
        Global::PunctuationLockMode.store(Global::PunctuationLock::AlwaysChinese);
        ime.document.clear();
        check(ime._PrefetchPunctuationCommitText(0, L'_') == L"——", "固定中文标点：大写锁定下仍输出中文破折号");
        check(ime._HandleCompositionPunctuation(0, nullptr, 0, L'_', FANY_IME_NO_REQUEST_ID, L"") == S_OK,
              "固定中文标点：直接处理下划线成功");
        check(ime.document == L"——", "固定中文标点：直接处理仍输出中文破折号");
        Global::PunctuationLockMode.store(Global::PunctuationLock::Follow);
        // 开关关闭时保持默认行为（中文标点）。
        Global::CapsLockAsciiPunctuationEnabled.store(false);
        ime.document.clear();
        check(ime._PrefetchPunctuationCommitText(0, L'_') == L"——", "开关关闭：大写锁定下保持中文破折号");
        check(ime._HandleCompositionPunctuation(0, nullptr, 0, L'_', FANY_IME_NO_REQUEST_ID, L"") == S_OK,
              "开关关闭：直接处理下划线成功");
        check(ime.document == L"——", "开关关闭：直接处理保持中文破折号");
        Global::CapsLockEnabled.store(false);
    }

    std::printf("smart punctuation revert expiry: %d checks, %d failures\n", checks, failures);
    return failures ? 1 : 0;
}
'''


def method(source: str, start: str, end: str) -> str:
    begin = source.index(start)
    return source[begin:source.index(end, begin)]


def harness_source() -> str:
    """测试替身加上从生产源码里摘出来的标点处理函数；scripts/test-windows-punctuation-host-session.py 也用它。"""
    handler = (TSF / 'Key/KeyHandler.cpp').read_text(encoding='utf-8')
    composition = (TSF / 'Composition/Composition.cpp').read_text(encoding='utf-8')
    engine = (TSF / 'Composition/CompositionProcessorEngine.cpp').read_text(encoding='utf-8')
    separator = '\n//+---------------------------------------------------------------------------'
    body = method(handler, 'std::wstring CMetasequoiaIME::_PrefetchPunctuationCommitText(', separator)
    body += method(handler, 'HRESULT CMetasequoiaIME::_HandleCompositionPunctuation(', separator)
    body += method(handler, 'HRESULT CMetasequoiaIME::_HandleCompositionDoubleSingleByte(', separator)
    body += method(composition, 'WCHAR CMetasequoiaIME::_GetPrecedingCharForSmartPunctuation(',
                   '\nbool CMetasequoiaIME::_CanConvertSmartPunctuationSpace(')
    body += method(composition, 'void CMetasequoiaIME::_ClearSmartPunctuationSpace()',
                   '\nvoid CMetasequoiaIME::_ArmSmartPunctuationRevert(')
    body += method(composition, 'HRESULT CMetasequoiaIME::_HandleSmartPunctuationRevert(',
                   '\nWCHAR CMetasequoiaIME::_GetPairedPunctuationClosingFor(')
    body += method(composition, 'void CMetasequoiaIME::_ResetSmartPunctuationHistory()', '\n}\n') + '\n}\n'
    body += method(composition, 'void CMetasequoiaIME::_InvalidateSmartPunctuationShadow()',
                   '\nvoid CMetasequoiaIME::_NoteKeyForSmartPunctuation(')
    body += method(composition, 'std::wstring CMetasequoiaIME::_ResolveSmartPunctuation(', separator)
    body += method(engine, 'BOOL CCompositionProcessorEngine::IsSmartAsciiPunctuationKey(',
                   'void CCompositionProcessorEngine::BalanceNestPairAfterAutoClose(')
    return HARNESS.replace('// 生产代码', body)


def compile_and_run(compiler: str, source: str, prefix: str) -> int:
    with tempfile.TemporaryDirectory(prefix=prefix) as temporary:
        unit = pathlib.Path(temporary) / 'harness.cpp'
        binary = pathlib.Path(temporary) / 'harness'
        unit.write_text(source, encoding='utf-8')
        # 生产函数里有只给 MSVC 计时日志用的局部变量，这里不当成错误。
        subprocess.run([compiler, '-std=c++17', '-Wall', '-Wextra', '-Werror', '-Wno-unused-variable',
                        '-Wno-unused-but-set-variable', '-Wno-unused-parameter', '-Wno-deprecated-declarations',
                        '-I' + str(TSF), '-I' + str(TSF / 'Global'), '-I' + str(ROOT / 'platforms/windows/common'),
                        str(unit), '-o', str(binary)], check=True)
        return subprocess.run([str(binary)], check=False).returncode


def compiler_path() -> str | None:
    return shutil.which('clang++') or shutil.which('g++') or shutil.which('c++')


def main() -> int:
    compiler = compiler_path()
    if compiler is None:
        print('skipped: C++ compiler unavailable for Windows smart punctuation revert regression')
        return 0
    # 接线：分派表把虚拟键交给这个函数，按键线程的标点预取也走同一个函数。
    category = (TSF / 'Key/KeyStateCategory.cpp').read_text(encoding='utf-8')
    assert '_HandleSmartPunctuationRevert(dto.ec, dto.pContext, dto.code, dto.wch)' in category
    sink = (TSF / 'Key/KeyEventSink.cpp').read_text(encoding='utf-8')
    assert 'std::wstring punctuationCommitText = _PrefetchPunctuationCommitText(code, wch);' in sink
    return compile_and_run(compiler, harness_source() + TESTS, 'msime-smart-punctuation-revert-')

if __name__ == '__main__':
    raise SystemExit(main())
