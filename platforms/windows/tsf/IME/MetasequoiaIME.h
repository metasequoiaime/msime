#pragma once
#include "../UiLessCandidateSelection.h"
#include "../HostFocusState.h"
#include "../WubiCommitOwner.h"
#include "../PreferenceBarrier.h"
#include "../../common/GroupedPanelKeyLease.h"

#include "KeyHandlerEditSession.h"
#include "MetasequoiaIMEBaseStructure.h"
#include "Ipc.h"
#include "JapaneseConversionPolicy.h"
#include "CloudClipboardHotkeyPolicy.h"

namespace msime::tsf
{
struct HostConfiguration;
}
#include "../../../../shared/input/CapsLockTap.h"
#include "../TsfCrashCapture.h"
#include <atomic>
#include <chrono>
#include <cstdint>
#include <deque>
#include <map>
#include <memory>
#include <mutex>
#include <optional>
#include <string>
#include <thread>
#include <vector>

class CLangBarItemButton;
class CCandidateListUIPresenter;
class CCompositionProcessorEngine;

const DWORD WM_CheckGlobalCompartment = WM_USER;
const DWORD WM_ConnectNamedpipe = WM_USER + 1;
const DWORD WM_DisconnectNamedpipe = WM_USER + 2;
const DWORD WM_ConnectToTsfNamedpipe = WM_USER + 3;
const DWORD WM_ThreadFocus = WM_USER + 5;
const DWORD WM_UpdateIMEStatus = WM_USER + 6;
const DWORD WM_UpdateDoubleSingleByte = WM_USER + 7;
const DWORD WM_UpdatePuncMode = WM_USER + 8;
const DWORD WM_CommitCandidate = WM_USER + 9;
const DWORD WM_CleanupCandidatePresenter = WM_USER + 10;
const DWORD WM_AsyncFinalizeCandidate = WM_USER + 11;
const DWORD WM_AsyncPunctuationCommit = WM_USER + 12;
const DWORD WM_AsyncNumberCandidateCommit = WM_USER + 13;
const DWORD WM_AsyncServerCandidateKey = WM_USER + 14;
const DWORD WM_IpcWorkerDisconnected = WM_USER + 15;
const DWORD WM_IpcReconnect = WM_USER + 16;
const DWORD WM_IpcSessionDirty = WM_USER + 17;
const DWORD WM_DrainDeferredKeyDown = WM_USER + 18;
const DWORD WM_InsertText = WM_USER + 19;
const DWORD WM_RefreshLanguageBarTheme = WM_USER + 20;
const DWORD WM_PairedPunctuationCaretMove = WM_USER + 21;
const DWORD WM_ReplaceRepeatedSmartPunctuation = WM_USER + 22;
const DWORD WM_BareShiftRelease = WM_USER + 23;
const DWORD WM_UpdateVoiceComposition = WM_USER + 24;
const DWORD WM_CommitVoiceComposition = WM_USER + 25;
const DWORD WM_CancelVoiceComposition = WM_USER + 26;
const DWORD WM_ApplyPunctuationLock = WM_USER + 27;
const DWORD WM_CancelKeyboardComposition = WM_USER + 28;
const DWORD WM_CommitCandidateAndContinue = WM_USER + 29;
const DWORD WM_ReplayKoreanSyllableKey = WM_USER + 30;
const DWORD WM_CandidateContinuation = WM_USER + 31;
const DWORD WM_CandidateContinuationFailed = WM_USER + 32;
const DWORD WM_ApplyCapsLockEdge = WM_USER + 33;
const DWORD WM_ApplyUiLessCandidates = WM_USER + 34;
const DWORD WM_HostOnlineCandidates = WM_USER + 35;
const DWORD WM_ApplyPreferenceTransition = WM_USER + 36;
constexpr ULONG_PTR SMART_PUNCTUATION_SENDINPUT_EXTRA_INFO = 0x4D535050u;
// Marker for caret movement synthesized by paired punctuation. Key sinks and
// the bare-Shift hook must pass these events through to the host.
constexpr ULONG_PTR PAIRED_PUNCTUATION_SENDINPUT_EXTRA_INFO = 0x4D535051u;
// 行内组字结束后交给应用的方向或编辑键：固定前缀加进程内不复用的 nonce，x86 与 x64 使用同一格式。
constexpr UINT APPLICATION_KEY_REPLAY_PREFIX = 0xB9000000u;
constexpr UINT APPLICATION_KEY_REPLAY_NONCE_MASK = 0x00FFFFFFu;
constexpr bool IsApplicationKeyReplayExtraInfo(ULONG_PTR extraInfo)
{
    return extraInfo == static_cast<ULONG_PTR>(static_cast<UINT>(extraInfo)) &&
           (static_cast<UINT>(extraInfo) & ~APPLICATION_KEY_REPLAY_NONCE_MASK) == APPLICATION_KEY_REPLAY_PREFIX &&
           (static_cast<UINT>(extraInfo) & APPLICATION_KEY_REPLAY_NONCE_MASK) != 0;
}
// 单按 Caps Lock 切换中英文后，为撤回大写锁定再按的那一次 Caps Lock。按键处理和裸 Shift 钩子都要放它过去，不能再当成一次轻点。
// 0x4D535053 已用于面板文字，Caps Lock 必须使用独立标记，避免面板按键被当作自注入而整键放行。
constexpr ULONG_PTR CAPS_LOCK_SENDINPUT_EXTRA_INFO = 0x4D535054u;
constexpr bool IsSelfGeneratedSendInputExtraInfo(ULONG_PTR extraInfo)
{
    return extraInfo == SMART_PUNCTUATION_SENDINPUT_EXTRA_INFO || extraInfo == PAIRED_PUNCTUATION_SENDINPUT_EXTRA_INFO ||
           IsApplicationKeyReplayExtraInfo(extraInfo) || extraInfo == CAPS_LOCK_SENDINPUT_EXTRA_INFO;
}
constexpr ULONGLONG SMART_PUNCTUATION_REPEAT_INTERVAL_MS = 2000;
// How long a queued rewrite stays valid. Unlike the interval above this is not
// a window the user types in: the message is posted from inside the edit
// session and handled on the next turn of the same message loop, so anything
// slower than this means the loop was blocked and the caret is no longer where
// the rewrite assumed. Backspacing blindly at that point edits the wrong text.
constexpr ULONGLONG SMART_PUNCTUATION_REWRITE_DEADLINE_MS = 500;
constexpr UINT_PTR TIMER_CONNECT_ALL_NAMEDPIPE = 1;
constexpr UINT_PTR TIMER_CONNECT_TO_TSF_NAMEDPIPE = 2;
constexpr UINT_PTR TIMER_REFRESH_LANG_BAR_THEME = 3;
constexpr UINT_PTR TIMER_DEFERRED_FOCUS_LOSS = 4;
constexpr UINT_PTR TIMER_FOCUS_STATUS_RESEND = 5;
constexpr UINT_PTR TIMER_REFRESH_HOST_PREFERENCES = 6;
constexpr UINT_PTR TIMER_PAIRED_PUNCTUATION_CARET = 7;
constexpr UINT_PTR TIMER_PREFERENCE_TRANSITION = 8;
constexpr UINT PAIRED_PUNCTUATION_CARET_RETRY_MS = 15;
constexpr ULONGLONG PAIRED_PUNCTUATION_CARET_TIMEOUT_MS = 2000;
constexpr int PAIRED_PUNCTUATION_CARET_MAX_STEPS = 8;
constexpr size_t PAIRED_PUNCTUATION_MAX_DEPTH = 16;
constexpr UINT FOCUS_LOSS_DEFER_MS = 300;
// Chromium hosts fire a burst of OnSetFocus per window switch; coalesce them
// into one resend instead of one packet per callback.
constexpr UINT FOCUS_STATUS_RESEND_DELAY_MS = 50;
LRESULT CALLBACK CMetasequoiaIME_WindowProc(HWND wndHandle, UINT uMsg, WPARAM wParam, LPARAM lParam);

namespace msime::tsf { struct EngineResult; struct HostConfiguration; }

class CMetasequoiaIME : public ITfTextInputProcessorEx,
                        public ITfThreadMgrEventSink,
                        public ITfTextEditSink,
                        public ITfKeyEventSink,
                        public ITfCompositionSink,
                        public ITfDisplayAttributeProvider,
                        public ITfActiveLanguageProfileNotifySink,
                        public ITfThreadFocusSink,
                        public ITfFunctionProvider,
                        public ITfFnGetPreferredTouchKeyboardLayout
{
    friend class CCompositionProcessorEngine;
    friend class CKeyHandlerEditSession;
    // Needs _IsComposing() to tell a host's transient context-view teardown apart
    // from a real end of composition.
    friend class CCandidateListUIPresenter;

  public:
    CMetasequoiaIME();
    ~CMetasequoiaIME();

    // IUnknown
    STDMETHODIMP QueryInterface(REFIID riid, _Outptr_ void **ppvObj);
    STDMETHODIMP_(ULONG) AddRef(void);
    STDMETHODIMP_(ULONG) Release(void);

    // ITfTextInputProcessor
    STDMETHODIMP Activate(ITfThreadMgr *pThreadMgr, TfClientId tfClientId)
    {
        return ActivateEx(pThreadMgr, tfClientId, 0);
    }
    // ITfTextInputProcessorEx
    STDMETHODIMP ActivateEx(ITfThreadMgr *pThreadMgr, TfClientId tfClientId, DWORD dwFlags);
    STDMETHODIMP Deactivate();

    // ITfThreadMgrEventSink
    STDMETHODIMP OnInitDocumentMgr(_In_ ITfDocumentMgr *pDocMgr);
    STDMETHODIMP OnUninitDocumentMgr(_In_ ITfDocumentMgr *pDocMgr);
    STDMETHODIMP OnSetFocus(_In_ ITfDocumentMgr *pDocMgrFocus, _In_ ITfDocumentMgr *pDocMgrPrevFocus);
    STDMETHODIMP OnPushContext(_In_ ITfContext *pContext);
    STDMETHODIMP OnPopContext(_In_ ITfContext *pContext);

    // ITfTextEditSink
    STDMETHODIMP OnEndEdit(__RPC__in_opt ITfContext *pContext, TfEditCookie ecReadOnly,
                           __RPC__in_opt ITfEditRecord *pEditRecord);

    // ITfKeyEventSink
    STDMETHODIMP OnSetFocus(BOOL fForeground);
    STDMETHODIMP OnTestKeyDown(ITfContext *pContext, WPARAM wParam, LPARAM lParam, BOOL *pIsEaten);
    STDMETHODIMP OnKeyDown(ITfContext *pContext, WPARAM wParam, LPARAM lParam, BOOL *pIsEaten);
    STDMETHODIMP OnTestKeyUp(ITfContext *pContext, WPARAM wParam, LPARAM lParam, BOOL *pIsEaten);
    STDMETHODIMP OnKeyUp(ITfContext *pContext, WPARAM wParam, LPARAM lParam, BOOL *pIsEaten);
    STDMETHODIMP OnPreservedKey(ITfContext *pContext, REFGUID rguid, BOOL *pIsEaten);

    // ITfCompositionSink
    STDMETHODIMP OnCompositionTerminated(TfEditCookie ecWrite, _In_ ITfComposition *pComposition);

    // ITfDisplayAttributeProvider
    STDMETHODIMP EnumDisplayAttributeInfo(__RPC__deref_out_opt IEnumTfDisplayAttributeInfo **ppEnum);
    STDMETHODIMP GetDisplayAttributeInfo(__RPC__in REFGUID guidInfo,
                                         __RPC__deref_out_opt ITfDisplayAttributeInfo **ppInfo);

    // ITfActiveLanguageProfileNotifySink
    STDMETHODIMP OnActivated(_In_ REFCLSID clsid, _In_ REFGUID guidProfile, _In_ BOOL isActivated);

    // ITfThreadFocusSink
    STDMETHODIMP OnSetThreadFocus();
    STDMETHODIMP OnKillThreadFocus();

    // ITfFunctionProvider
    STDMETHODIMP GetType(__RPC__out GUID *pguid);
    STDMETHODIMP GetDescription(__RPC__deref_out_opt BSTR *pbstrDesc);
    STDMETHODIMP GetFunction(__RPC__in REFGUID rguid, __RPC__in REFIID riid, __RPC__deref_out_opt IUnknown **ppunk);

    // ITfFunction
    STDMETHODIMP GetDisplayName(_Out_ BSTR *pbstrDisplayName);

    // ITfFnGetPreferredTouchKeyboardLayout, it is the Optimized layout feature.
    STDMETHODIMP GetLayout(_Out_ TKBLayoutType *ptkblayoutType, _Out_ WORD *pwPreferredLayoutId);

    // CClassFactory factory callback
    static HRESULT CreateInstance(_In_ IUnknown *pUnkOuter, REFIID riid, _Outptr_ void **ppvObj);

    // utility function for thread manager.
    ITfThreadMgr *_GetThreadMgr()
    {
        return _pThreadMgr;
    }
    TfClientId _GetClientId()
    {
        return _tfClientId;
    }
    bool _IsServerUnavailableFallbackActive() const;

    // functions for the composition object.
    void _SetComposition(_In_ ITfComposition *pComposition);
    HRESULT _TerminateComposition(TfEditCookie ec, _In_ ITfContext *pContext, BOOL isCalledFromDeactivate = FALSE);
    void _SaveCompositionContext(_In_ ITfContext *pContext);

    // key event handlers for composition/candidate/phrase common objects.
    HRESULT _HandleComplete(TfEditCookie ec, _In_ ITfContext *pContext);
    HRESULT _HandleHostRawCommit(TfEditCookie ec, _In_ ITfContext *pContext);
    // 整句改字时的空格和回车：宿主会话没有在改字时 `*handled` 为假，什么都不做。空格选中高亮的候选（光标在句末时上屏整句），回车上屏改好的整句；都由 TIP 自己的宿主会话完成，Server 的会话对同一个键发同一条命令，空格的回复读掉不用，回车没有回复。
    HRESULT _HandleConversionKey(TfEditCookie ec, _In_ ITfContext *pContext, bool enter, uint64_t requestId,
                                 bool *handled);
    // 韩文、注音、越南文和藏文：上屏当前组字，`wch` 是可打印 ASCII 时再插入它；注音的标点键改为连同组字一起走中文标点表。`code` 是结束组字的按键，没有按键结束时（焦点或方案切换）为 0。
    HRESULT _HandleSyllableCommit(TfEditCookie ec, _In_ ITfContext *pContext, UINT code, WCHAR wch,
                                  uint64_t replayToken = 0);
    // Korean and Zhuyin: the key that opens the list (the Hanja key, which also closes it; Zhuyin's Down) and a key the open list takes, which chooses, moves or closes. Both are applied to the host session, which the Server's session follows from the same key; with no list open by the time the key runs, it does what it does without one.
    HRESULT _HandleKoreanHanjaKey(TfEditCookie ec, _In_ ITfContext *pContext, UINT code, WCHAR wch, uint64_t requestId,
                                  uint64_t replayToken = 0);
    // Whether the host session's composing Korean syllable or Zhuyin conversion has its list open.
    bool _IsKoreanHanjaListOpen() const;
    // 注音、越南文和藏文的按键分类从宿主会话视图读取的内容：列表是否打开、是否正在组字（藏文的空格只在组字时属于组字），以及组字拼写用的非字母键。没有宿主会话时为空。
    struct HostComposedView
    {
        bool listOpen = false;
        bool composing = false;
        std::string spellingSymbols;
    };
    HostComposedView _ReadHostComposedView() const;
    // A lone right Ctrl tap while a Korean syllable composes converts it as the Hanja key does: on the release the tap is queued as that key and true is returned. Checked ahead of the single-Ctrl language toggle, which it takes precedence over only in that state.
    bool _QueueKoreanHanjaTap(_In_ ITfContext *pContext, WPARAM wParam, LPARAM lParam);
    // 单按 Caps Lock 切换中英文：按下时布防（lockWasOn 是按下前的大写锁定状态），松开时认定为轻点就先撤回大写锁定，撤回成功再排入和单按 Shift 相同的切换，返回 true。
    void _ArmCapsLockTap(bool lockWasOn);
    void _QueueCapsLockEdge();
    void _ApplyCapsLockEdge(bool enabled);
    bool _QueueCapsLockTap(_In_ ITfContext *pContext, WPARAM wParam);
    // 向宿主会话发 MSIME_CANCEL；第一次只关闭了韩文或注音的列表、只把越南文词或藏文音节串重新显示为原文、或只退出了整句改字时再发一次，所以组字无论如何都会被丢弃。没有宿主会话时返回 true。
    bool _CancelHostComposition();
    // 音节已经上屏，应用键使用独立屏障；不能因为导航发送失败而重试原音节。
    bool _QueueKoreanSyllableKeyReplay(UINT virtualKey, ITfContext *context, uint64_t replayToken);
    void _RunKoreanSyllableKeyReplay(UINT marker);
    bool _HasPendingApplicationKeyReplay() const;
    bool _ObserveApplicationKeyReplay(ITfContext *context, UINT virtualKey, ULONG_PTR marker);
    void _PollApplicationKeyReplay();
    void _ClearApplicationKeyReplay();
    HRESULT _HandleCompleteCommitFirst(TfEditCookie ec, _In_ ITfContext *pContext);
    HRESULT _HandleCancel(TfEditCookie ec, _In_ ITfContext *pContext);
    HRESULT _HandleEscape(TfEditCookie ec, _In_ ITfContext *pContext);
    HRESULT _HandleToogleIMEMode(TfEditCookie ec, _In_ ITfContext *pContext);
    HRESULT _HandleInsertText(TfEditCookie ec, _In_ ITfContext *pContext, const std::wstring &text);
    // 上屏后联想（msime_client.h 的 View.prediction）。联想由 TIP 自己的宿主会话判断有没有：每次编辑会话结束时 _RefreshPrediction 读宿主会话，有新的一代就在光标处给 Server 发 ShowCandidateWnd，候选窗画的是 Server 会话自己的那一份联想；点选、数字键和空格都由 Server 在它的会话里选中，文字送回来后 _CommitPredictionCandidate 把它插在光标处。联想没有 TSF 组字，也不建候选 UI 元素，所以 _candidateMode 一直是 CANDIDATE_NONE；数字和空格由 PredictionKey 单独认领，回车、标点照常交给应用。
    void _RefreshPrediction(TfEditCookie ec, _In_ ITfContext *pContext);
    // 关掉联想：给 Server 发 HideCandidateWnd（Server 据此清掉它会话里的联想），宿主会话里的联想也清掉。没有显示联想时什么也不做。
    void _DismissPrediction();
    bool _IsPredictionVisible() const
    {
        return _predictionGeneration != 0;
    }
    // 光标离开联想显示时的位置（点了别处、应用自己改了文字）就关掉联想；我们自己上屏引起的选区变化正好落在记下的位置上，不算。
    void _CheckPredictionCaret(TfEditCookie ecReadOnly, _In_ ITfContext *pContext);
    // 点选联想：Server 已经在自己的会话里选中，text 是要插在光标处的文字。宿主会话按文字跟着选同一个词，联想才能接着往下出；对不上就清掉宿主会话的联想。
    HRESULT _CommitPredictionCandidate(TfEditCookie ec, _In_ ITfContext *pContext, const std::wstring &text);
    // 联想显示着时按下的数字键或空格（FUNCTION_PREDICTION_SELECT）：键已经送给 Server，它在自己的会话里选中那一行；这里读回复，选中了就和点选一样插在光标处，没选中什么也不做。
    HRESULT _HandlePredictionSelectKey(TfEditCookie ec, _In_ ITfContext *pContext, uint64_t requestId);
    // 正显示的联想这一页的行数，数字键超出它就照常输入（PredictionKey）。
    std::size_t _PredictionRows() const
    {
        return _IsPredictionVisible() ? _predictionRows : 0;
    }
    // 候选窗里点选的候选（Server 的会话已经选中、text 是整次上屏的文字）在宿主会话里按文字跟着选上，两边一起前进，宿主会话才会接着出上屏后联想。选中、上屏的文字一致、宿主会话也不再组字时返回 true；否则宿主会话可能已经前进了一部分，调用方要丢掉它的组字。
    bool _FollowServerClickInHost(const std::wstring &text);
    HRESULT _HandleCommitCandidateAndContinue(TfEditCookie ec, _In_ ITfContext *pContext,
                                               const std::wstring &payload,
                                               std::optional<std::size_t> cursorSuffix = std::nullopt);
    HRESULT _HandleHostCandidateNavigation(TfEditCookie, ITfContext *, uint32_t);
    HRESULT _HandleHostOnlineCandidates(TfEditCookie, ITfContext *, const std::wstring &);
    HRESULT _HandleCandidateContinuation(TfEditCookie ec, _In_ ITfContext *pContext, const std::wstring &text);
    HRESULT _HandleUpdateVoiceComposition(TfEditCookie ec, _In_ ITfContext *pContext, const std::wstring &text);
    HRESULT _HandleCommitVoiceComposition(TfEditCookie ec, _In_ ITfContext *pContext, const std::wstring &text);
    HRESULT _HandleCancelVoiceComposition(TfEditCookie ec, _In_ ITfContext *pContext);
    HRESULT _HandleSmartPunctuationConvert(TfEditCookie ec, _In_ ITfContext *pContext);
    // `code` 是按下的虚拟键：武装过期时这颗键按普通标点处理，小键盘的点要照常出 ASCII。
    HRESULT _HandleSmartPunctuationRevert(TfEditCookie ec, _In_ ITfContext *pContext, UINT code, WCHAR wch);

    // key event handlers for composition object.
    HRESULT _HandleCompositionInput(TfEditCookie ec, _In_ ITfContext *pContext, WCHAR wch,
                                    uint64_t requestId, bool groupedPanelKey, UINT keycode);
    HRESULT _HandleCompositionFinalize(TfEditCookie ec, _In_ ITfContext *pContext, BOOL fCandidateList);
    HRESULT _HandleCompositionConvert(TfEditCookie ec, _In_ ITfContext *pContext, BOOL isWildcardSearch);
    HRESULT _HandleCompositionBackspace(TfEditCookie ec, _In_ ITfContext *pContext, uint64_t requestId);
    HRESULT _HandleCompositionDelete(TfEditCookie ec, _In_ ITfContext *pContext, uint64_t requestId);
    HRESULT _HandleCompositionArrowKey(TfEditCookie ec, _In_ ITfContext *pContext, KEYSTROKE_FUNCTION keyFunction,
                                       uint64_t requestId = FANY_IME_NO_REQUEST_ID);
    HRESULT _HandleCompositionSegmentEdit(TfEditCookie ec, _In_ ITfContext *pContext,
                                           KEYSTROKE_FUNCTION keyFunction, uint64_t requestId);
    // 宿主会话只移了拼音光标（高亮下标没变）时，把行内组字的光标放到宿主视图的光标处，不重画组字文字；候选列表照样同步（_SyncHostCandidateList）。编辑串不是 ASCII、光标对不上已画的预编辑时返回 S_FALSE，由调用方决定怎么办。
    HRESULT _MoveCompositionCaretToHost(TfEditCookie ec, _In_ ITfContext *pContext,
                                        const msime::tsf::EngineResult &result);
    // 把 TIP 自己那份候选列表换成宿主会话当前这一代，不动组字文字。只移拼音光标也会让宿主会话换一代候选（光标停在中间时还会换成光标前那段的候选），列表留在旧的一代时，下一次选词会被 _SelectHighlightedHostCandidate 当成过期拒绝（#12664）。
    void _SyncHostCandidateList();
    // Home 键（FUNCTION_MOVE_PAGE_TOP）交给宿主会话：候选窗显示时发 MSIME_FIRST_CANDIDATE_OR_HOME，高亮不在首选时回到首选并重画，已在首选时把光标移到输入串开头、只移光标；没有候选时发 MSIME_FIRST_CANDIDATE，什么也不动（HostHomeCommand，Server 的会话同样只在有候选时接 Home）。宿主会话没接这个键时返回 false，`outcome` 是接了之后的结果。
    bool _HandleHostHomeKey(TfEditCookie ec, _In_ ITfContext *pContext, uint64_t requestId, _Out_ HRESULT *outcome);
    HRESULT _HandleCompositionPunctuation(TfEditCookie ec, _In_ ITfContext *pContext, UINT code, WCHAR wch,
                                          uint64_t requestId, const std::wstring &prefetchedText);
    // 标点键交给编辑会话之前就定下的上屏文本（`_HandleCompositionPunctuation` 的 prefetchedText）。空串表示留给编辑会话按候选或前文决议。
    std::wstring _PrefetchPunctuationCommitText(UINT code, WCHAR wch);
    // Character immediately before the caret / composition start (0 if unavailable).
    WCHAR _GetPrecedingDocumentChar(TfEditCookie ec, _In_ ITfContext *pContext);
    // The `count` characters before the caret / composition start, in document
    // order. Returns how many were actually read, which is fewer than asked for
    // near the start of the document and 0 in a text store that exposes none.
    int _GetPrecedingDocumentChars(TfEditCookie ec, _In_ ITfContext *pContext, _Out_writes_(count) WCHAR *buffer,
                                   int count);
    // Is the document still arranged the way it was when the rewrite armed?
    bool _SmartPunctuationFingerprintMatches(TfEditCookie ec, _In_ ITfContext *pContext, WCHAR beforeChar);
    // 转换补了空格后反悔：光标前是「指纹字、ascii、空格」。
    bool _SmartPunctuationTrailingSpaceMatches(TfEditCookie ec, _In_ ITfContext *pContext, WCHAR ascii,
                                               WCHAR beforeChar);
    WCHAR _GetFollowingDocumentChar(TfEditCookie ec, _In_ ITfContext *pContext);
    // Shadow first, document read as the fallback. See _smartPunctuationShadowChar.
    WCHAR _GetPrecedingCharForSmartPunctuation(TfEditCookie ec, _In_ ITfContext *pContext);

    static WCHAR _GetPairedPunctuationClosingFor(WCHAR opening);
    void _PushPairedPunctuation(WCHAR opening, WCHAR closing);
    void _ClearPairedPunctuationStack();
    bool _TryStepOverPairedPunctuation(TfEditCookie ec, _In_ ITfContext *pContext, WCHAR closing);
    void _NoteKeyForPairedPunctuation(UINT code);
    // 候选上屏的整条文字恰好是一个左半边时要补的右半边，成对补全关闭或宿主被排除时为 0。
    WCHAR _CandidateCommitPairedClosing(const std::wstring &text) const;
    // 补出右半边之后记下这一对，并把光标移回两半之间，与标点键补全走同一条带焦点令牌的路径。
    void _OpenCandidateCommitPair(WCHAR opening, WCHAR closing);
    // 日语空格的回执是导航类时记下：这段组字的转换已经开始，回车改为上屏 Server 高亮的候选。
    void _NoteJapaneseConversionStarted();
    // 这次回车（`modifiers` 是线上的修饰键位）要不要上屏 Server 高亮的候选：日语、裸回车、转换开始后组字和读音都没变。
    bool _JapaneseEnterCommitsCandidate(UINT modifiers);
    void _QueuePairedPunctuationCaretMove(int delta);
    void _RunPairedPunctuationCaretMove();
    void _CancelPairedPunctuationCaretMove();

    // Smart punctuation: backspacing the ASCII punctuation we just committed
    // means that form was unwanted, so the spot stays on Chinese punctuation.
    std::wstring _ResolveSmartPunctuation(WCHAR wch, WCHAR precedingChar);
    // Replace the character before the caret through the input queue rather
    // than the document. Hosts whose TSF context is a proxy over a terminal
    // keep no committed text: they accept an in-place rewrite and report
    // success without changing anything. SendInput goes through the system
    // queue, which is why it works regardless of how the host is built.
    // 删掉光标前 `deletes` 个字，再打出 `replacement`（`trailing` 非 0 时跟着打它）。
    bool _QueueSmartPunctuationRewrite(WCHAR replacement, WCHAR trailing = 0, int deletes = 1);
    bool _QueueRepeatedSmartPunctuationReplacement(WCHAR wch);
    void _NoteKeyForSmartPunctuation(UINT code, WCHAR wch, bool isEaten);
    void _NotePassthroughStatistics(UINT virtualKey, WCHAR wch, bool keyboardKnownEnabled);
    void _NoteKeyPressStatistics(WPARAM wParam, LPARAM lParam);
    // wch 是分类时布局按出的字符，用来认出 AltGr 打字（见 Global::IsAltGrCharacter）。
    void _NotePassthroughKeySound(WPARAM wParam, LPARAM lParam, WCHAR wch);
    // 记下当前字段的属性（停用的键盘或空上下文、安全桌面算 SECURE，提权进程算 ELEVATED），下一次发给 Server 的按键或状态快照之前、属性变了时先报（NoteFieldTraitsForServer）。只是转述给 Server：这个 TIP 自己的宿主会话从不调用生命周期的任何 FFI。
    void _NoteFieldTraitsForServer();
    void _ResetSmartPunctuationHistory();
    // Focus-loss counterpart of the reference's _ClearSmartPunctuationAction: forgets the armed space/revert history and drops a queued repeated-punctuation rewrite, whose Backspace would otherwise land in whatever gains focus next.
    void _ClearSmartPunctuationAction();
    bool _CanConvertSmartPunctuationSpace() const;
    bool _CanRevertSmartPunctuation(WCHAR wch) const;
    void _ArmSmartPunctuationSpace(WCHAR chinese, bool autoClosedPair, WCHAR beforeChar);
    void _ClearSmartPunctuationSpace();
    void _ArmSmartPunctuationRevert(WCHAR ascii, WCHAR chinese, WCHAR beforeChar, bool trailingSpace = false);
    void _ClearSmartPunctuationRevert();
    void _UpdateSmartPunctuationShadow(UINT code, WCHAR wch, bool isEaten);
    // 一个字符由 TIP 自己写进了文档（排队等回放的应用文本）：它就是用户刚打的字，记进前文影子。
    void _NoteSmartPunctuationDocumentText(WCHAR wch);
    void _InvalidateSmartPunctuationShadow();
    HRESULT _HandleCompositionDoubleSingleByte(TfEditCookie ec, _In_ ITfContext *pContext, WCHAR wch);

    // key event handlers for candidate object.
    HRESULT _HandleCandidateFinalize(TfEditCookie ec, _In_ ITfContext *pContext, uint64_t requestId,
                                     const std::wstring &prefetchedText, bool spaceKey = false);
    HRESULT _HandleCandidateFinalizeForVKReturn(TfEditCookie ec, _In_ ITfContext *pContext);
    // Server 回了 CommitExactText（预选的释义列、Ctrl+Enter 的释义页）：它已经取消了自己的组字，text 是要原样上屏的完整文本。宿主会话也丢掉组字，再把 text 写进组字并结束组字，不补成对标点。
    HRESULT _CommitServerExactText(TfEditCookie ec, _In_ ITfContext *pContext, const std::wstring &text,
                                    std::optional<std::size_t> cursorSuffix = std::nullopt);
    // 宿主会话拥有组字时，在宿主会话里选中 Server 对这个键选的那一项（`serverReply` 是它回复的 candidate_string，`serverMsgType` 是回复类型，见 HostServerSelection.h）；没有回复可读时传 nullptr，选候选窗高亮的那一项。选完了就上屏并结束组字，只选了一段（分段选词）就按宿主会话剩下的原文继续组字。数字键和空格都走这里，宿主会话因此和 Server 一样前进，之后的 Shift、回车不会再把已经上屏或选过的拼音交出来。候选窗与宿主会话的候选列表对不上（代次过期）、回复里什么都没选、宿主会话里找不到唯一的那个词或选择失败时返回 S_FALSE，什么也不写。
    HRESULT _SelectHighlightedHostCandidate(TfEditCookie ec, _In_ ITfContext *pContext, UINT serverMsgType = 0,
                                            _In_opt_ const std::wstring *serverReply = nullptr);
    HRESULT _SelectUiLessCandidate(TfEditCookie ec, ITfContext *pContext,
                                  const msime::tsf::UiLessCandidateSelection &candidate);
    HRESULT _ApplySelectedHostCandidate(TfEditCookie ec, ITfContext *pContext, const std::string &raw);
    // typedKey：产生这个答复的字符键，宿主会话在没有组字时不收它时，按上屏这个字符处理（DeclinedIdleCharacterCommit）；不是字符键的答复传 '\0'。
    HRESULT _ApplyHostCompositionResult(TfEditCookie ec, ITfContext *pContext,
                                         const msime::tsf::EngineResult &result, bool serverCommit = false,
                                         char typedKey = '\0');
    HRESULT _HandleCandidateConvert(TfEditCookie ec, _In_ ITfContext *pContext, uint64_t requestId,
                                    const std::wstring &prefetchedText);
    HRESULT _HandleCandidateArrowKey(TfEditCookie ec, _In_ ITfContext *pContext, _In_ KEYSTROKE_FUNCTION keyFunction,
                                     uint64_t requestId = FANY_IME_NO_REQUEST_ID);
    HRESULT _HandleCandidateSelectByNumber(TfEditCookie ec, _In_ ITfContext *pContext, _In_ UINT uCode, WCHAR wch,
                                           uint64_t requestId, const std::wstring &prefetchedText);

    BOOL _IsSecureMode(void)
    {
        return (_dwActivateFlags & TF_TMAE_SECUREMODE) ? TRUE : FALSE;
    }
    BOOL _IsComLess(void)
    {
        return (_dwActivateFlags & TF_TMAE_COMLESS) ? TRUE : FALSE;
    }
    BOOL _IsStoreAppMode(void)
    {
        return (_dwActivateFlags & TF_TMF_IMMERSIVEMODE) ? TRUE : FALSE;
    }
    // Host requested UILess (games / fullscreen / console): only ITfUIElement
    // data is allowed — never an IME-owned HWND.
    BOOL _IsUiLessMode(void)
    {
        return (_dwActivateFlags & TF_TMF_UIELEMENTENABLEDONLY) ? TRUE : FALSE;
    }

    CCompositionProcessorEngine *GetCompositionProcessorEngine() const
    {
        return (_pCompositionProcessorEngine);
    };

    // Async TSF edit sessions may be granted after a focus transition. Bind
    // every text-producing session to the exact focus token that scheduled it
    // so an old worker/key message cannot commit into the next document.
    uint64_t _CaptureFocusSessionToken() const;
    bool _IsFocusSessionCurrent(uint64_t focusToken, _In_opt_ ITfContext *expectedContext = nullptr) const;
    uint64_t _CaptureCompositionEpoch() const;
    void _BeginEditorOperation() { ++_editorOperationSerial; }
    bool _IsCompositionEpochCurrent(uint64_t compositionEpoch) const;
    bool _IsCompositionCurrent(_In_opt_ ITfComposition *expectedComposition) const;
    bool _IsKeyboardCancellationCurrent(ITfContext *, ITfComposition *, uint64_t, uint64_t) const;
    HRESULT _RequestKeyboardCancellation(uint64_t, uint64_t);
    HRESULT _ApplyKeyboardCancellation(TfEditCookie, ITfContext *, ITfComposition *, uint64_t, uint64_t);
    static bool _IsSameComObject(_In_opt_ IUnknown *left, _In_opt_ IUnknown *right);
    void _DebugCompositionRecovery(_In_z_ const WCHAR *reason, HRESULT hr) const;
    bool _IsLocalSessionResetCurrent(UINT resetToken) const;
    void _CompleteLocalSessionReset(UINT resetToken);
    bool _IsDeferredKeyReplayCurrent(uint64_t replayToken, uint64_t focusGeneration,
                                     _In_opt_ ITfContext *expectedContext) const;
    bool _IsDeferredApplicationTextCurrent(uint64_t replayToken, uint64_t focusGeneration, ITfContext *context,
                                            HWND foregroundWindow, uint64_t focusToken);
    bool _IsWubiWorkerEditCurrent(uint64_t token, uint64_t generation, ITfContext *context) const;
    bool _FinishWubiLocalEdit(uint64_t replayToken, bool applied);
    void _FinishWubiWorkerEdit(uint64_t replayToken, bool applied);
    void _PollWubiCommit();
    void _CompleteDeferredKeyReplay(uint64_t replayToken);
    void _RetryDeferredKeyReplay(uint64_t replayToken);

    // comless helpers
    static HRESULT CreateInstance(REFCLSID rclsid, REFIID riid, _Outptr_result_maybenull_ LPVOID *ppv,
                                  _Out_opt_ HINSTANCE *phInst, BOOL isComLessMode);
    static HRESULT ComLessCreateInstance(REFGUID rclsid, REFIID riid, _Outptr_result_maybenull_ void **ppv,
                                         _Out_opt_ HINSTANCE *phInst);
    static HRESULT GetComModuleName(REFGUID rclsid, _Out_writes_(cchPath) WCHAR *wchPath, DWORD cchPath);

    static void IpcWorkerThread(CMetasequoiaIME *pIME);
    void _QueuePendingServerCandidate(UINT msgType, _In_z_ const WCHAR *pCandidateString);
    bool _TakePendingServerCandidate(_Out_ UINT *pMsgType, _Out_ std::wstring *pCandidateString);
    void _ScheduleCandidatePresenterCleanup(_In_ CCandidateListUIPresenter *pPresenter);
    void _DrainPendingCandidatePresenterCleanup();

  private:
    // functions for the composition object.
    HRESULT _HandleCompositionInputWorker(_In_ CCompositionProcessorEngine *pCompositionProcessorEngine,
                                          TfEditCookie ec, _In_ ITfContext *pContext, uint64_t requestId,
                                          bool preserveUiLessPage = false);
    HRESULT _CreateAndStartCandidate(_In_ CCompositionProcessorEngine *pCompositionProcessorEngine, TfEditCookie ec,
                                     _In_ ITfContext *pContext);
    // localSlotSelected：数字键在 presenter 这一页上选中了按键位置的那一项。宿主会话这一页比 Server 那一页短时为假，这时仍要读 Server 的回复跟着选，只是读不到回复时不再退回本地高亮项。
    HRESULT _HandleCandidateWorker(TfEditCookie ec, _In_ ITfContext *pContext, uint64_t requestId,
                                   const std::wstring &prefetchedText, bool localSlotSelected = true);

    struct AsyncKeyRequest
    {
        UINT message = 0;
        UINT code = 0;
        WCHAR wch = L'\0';
        uint64_t requestId = UINT64_MAX;
        uint64_t focusToken = 0;
        uint64_t compositionEpoch = 0;
        uint64_t deferredReplayToken = 0;
        std::wstring prefetchedText;
        std::optional<std::size_t> cursorSuffix;
    };
    bool _PostAsyncKeyRequest(UINT message, UINT code, WCHAR wch, uint64_t requestId, std::wstring prefetchedText = {},
                              uint64_t expectedFocusToken = 0, uint64_t expectedCompositionEpoch = 0,
                              uint64_t deferredReplayToken = 0,
                              std::optional<std::size_t> cursorSuffix = std::nullopt);
    bool _TakeAsyncKeyRequest(UINT message, UINT token, _Out_ AsyncKeyRequest &request);
    struct WorkerCandidateCommit
    {
        std::wstring text;
        uint64_t focusToken = 0;
        uint64_t compositionEpoch = 0;
        std::optional<std::size_t> cursorSuffix;
    };
    bool _PostServerCandidateCommit(_In_z_ const WCHAR *candidateText,
                                     std::optional<std::size_t> cursorSuffix = std::nullopt);
    bool _PostServerCandidateCommitAndContinue(_In_z_ const WCHAR *payload,
                                                std::optional<std::size_t> cursorSuffix = std::nullopt);
    bool _PostServerInsertText(_In_z_ const WCHAR *text);
    bool _PostServerTextDelivery(UINT windowMessage, _In_z_ const WCHAR *text,
                                 uint64_t expectedFocus = 0, uint64_t expectedEpoch = 0,
                                 std::optional<std::size_t> cursorSuffix = std::nullopt);
    bool _TakeServerCandidateCommit(UINT token, _Out_ WorkerCandidateCommit &request);
    bool _PeekServerCandidateCommit(UINT token, _Out_ WorkerCandidateCommit &request);
    void _ResetVoiceCompositionAssemble();
    void _AssembleVoiceCompositionFrame(const FanyImeNamedpipeDataToTsfWorkerThread &buf);
    void _DispatchServerText(WPARAM wParam, KEYSTROKE_FUNCTION function);
    void _PostCandidateContinuationFailure(uint64_t focus, uint64_t epoch);
    void _ConsumeCandidateContinuationFailure();
    struct WorkerCompartmentSwitch
    {
        UINT messageType = 0;
        uint64_t focusToken = 0;
        uint64_t compositionEpoch = 0;
    };
    bool _PostWorkerCompartmentSwitch(UINT messageType, uint64_t focusToken);
    bool _TakeWorkerCompartmentSwitch(UINT token, _Out_ WorkerCompartmentSwitch &request);
    void _ClearAsyncKeyRequests();
    void _ClearPendingIpcRequests();
    void _RequestLocalSessionReset(_In_opt_ ITfContext *preferredContext, UINT resetToken);
    bool _CaptureWindowsTextInputHostFocusLoss();

    struct DeferredKeyDown
    {
        enum class Kind
        {
            KeyDown,
            PreservedKey,
            ApplicationText,
            ApplicationKey,
            ShiftTap
        };

        Kind kind = Kind::KeyDown;
        ITfContext *context = nullptr;
        WPARAM wParam = 0;
        LPARAM lParam = 0;
        WCHAR translatedWch = L'\0';
        UINT modifiersDown = 0;
        _KEYSTROKE_STATE keyState = {};
        GUID preservedKey = {};
        uint64_t focusGeneration = 0;
        ULONGLONG queuedAtMs = 0;
        UINT replayAttempts = 0;
        bool preservedApplied = false;
        // 选择结果未定时只捕获原始键，轮到执行时再读取组字状态分类。
        bool needsClassification = false;
        bool capsLockOn = false;
        bool windowsKeyDown = false;
        HWND foregroundWindow = nullptr;
        msime::panel_key::Owner groupedOwner;
        std::optional<msime::tsf::UiLessCandidateSnapshot> uiLessDigit;
    };
    enum class KeyDownDispatchResult
    {
        Complete,
        Retry,
        AwaitingCompletion
    };
    bool _HasGroupedPanelComposition() const;
    bool _CaptureGroupedPanelOwner(msime::panel_key::Owner &owner, ITfContext **context);
    bool _HandleGroupedPanelKey(const msime::panel_key::Request &request);
    bool _IsGroupedPanelReplayCurrent(uint64_t token);
    msime::panel_key::Leases _groupedPanelLeases;
    bool _HasDeferredKeyBarrier() const;
    bool _DeferredKeyQueueHasCapacity() const;
    void _EnsureDeferredKeyProjection();
    // 队列投影里还有组字（含候选、词段）时，后面的键要按「组字中」归类。
    bool _DeferredProjectionHasComposition() const;
    void _ApplyDeferredKeyProjection(const _KEYSTROKE_STATE &keyState, WCHAR wch, UINT code);
    void _ApplyDeferredPreservedKeyProjection(REFGUID preservedKey);
    bool _RefreshDeferredRecoveryPrefix(_In_ ITfContext *pContext);
    void _ArmDeferredRecoveryForTransport(_In_opt_ ITfContext *pContext);
    bool _ClassifyDeferredKeyDown(_In_ ITfContext *pContext, WPARAM wParam, LPARAM lParam,
                                  _In_opt_ const WCHAR *translatedWch, _In_opt_ const UINT *modifiersDown,
                                  _Out_ WCHAR *classifiedWch, _Out_ UINT *classifiedCode,
                                  _Out_ _KEYSTROKE_STATE *keyState, _In_opt_ const DeferredKeyDown *replayedKey = nullptr);
    bool _QueueDeferredKeyDown(_In_ ITfContext *pContext, WPARAM wParam, LPARAM lParam, WCHAR translatedWch,
                               UINT modifiersDown, const _KEYSTROKE_STATE &keyState,
                               const msime::panel_key::Owner *groupedOwner = nullptr);
    bool _QueueDeferredPreservedKey(_In_ ITfContext *pContext, REFGUID preservedKey);
    void _ClearDeferredKeyDowns();
    void _PollPreferenceTransition();
    bool _ApplyHostPreferences(const std::shared_ptr<const msime::tsf::HostConfiguration> &configuration);
    void _ScheduleDeferredKeyDownDrain(bool allowSyncFallback = true);
    bool _ResolveDeferredKeyClassification(uint64_t replayToken);
    // 仅尚未发送的分类允许在重置期间核验焦点；实际写入与注入保持默认屏障。
    bool _IsDeferredKeyOwnerCurrent(ITfContext *context, uint64_t focusGeneration, HWND foregroundWindow,
                                   bool allowPendingReset = false) const;
    void _DrainOneDeferredKeyDown();
    void _TryLeaveServerUnavailableFallback();
    void _WakeServerIfNeeded();
    void _NoteKeyEventIpcFailure();
    HRESULT _RequestDeferredApplicationTextEditSession(_In_ ITfContext *pContext, WCHAR wch,
                                                       uint64_t expectedFocusToken, uint64_t expectedFocusGeneration,
                                                       uint64_t deferredReplayToken);
    KeyDownDispatchResult _DispatchKeyDown(_In_ ITfContext *pContext, WPARAM wParam, LPARAM lParam,
                                           _Out_ BOOL *pIsEaten, _In_opt_ const WCHAR *translatedWch,
                                           _In_opt_ const UINT *modifiersDown,
                                           _In_opt_ const _KEYSTROKE_STATE *prevalidatedKeyState, bool canDefer,
                                           uint64_t expectedFocusGeneration, uint64_t deferredReplayToken = 0);
    bool _IsCompositionActiveForKeyGuard();
    void _ApplyVimModeEscape(WPARAM wParam, LPARAM lParam, BOOL isEaten, bool deferredKeysPending);
    bool _ApplyBackspaceHoldGuard(WPARAM wParam, LPARAM lParam);
    void _DispatchPreservedKey(_In_ ITfContext *pContext, REFGUID preservedKey, _Out_ BOOL *pIsEaten,
                               uint64_t expectedFocusGeneration, bool isPrevalidated, uint64_t deferredReplayToken = 0);
    // 中日英循环里换方案的那一步（FanyImeProtocol::TrilingualCycleToJapanese / TrilingualCycleToChinese）发给 Server。
    void _SendTrilingualCycleRequest(std::uint32_t keycode);

    // Input-mode hotkeys (Shift/Ctrl toggle, Ctrl+Alt+Space, Ctrl+Shift+Space,
    // Ctrl+., Ctrl+Shift+E) are detected from ITfKeyEventSink like
    // Weasel/Rime ascii_composer, not via TSF PreserveKey. Global/admin
    // shortcuts stay on the Server LL hook.
    void _TrackModifierHotkeyArming(WPARAM wParam, LPARAM lParam, bool isKeyUp);
    bool _MatchChordInputHotkey(WPARAM wParam, _Out_ GUID *hotkeyGuid) const;
    // 用户录的「打开云剪贴板」快捷键（`keybindings.open_cloud_clipboard`，#11677）：在中英文两种状态下都认，键盘停用（密码框、没有可编辑焦点）、安全桌面或 Server 没协商到 CloudClipboardShortcut 时不认。命中时 TIP 吃下这次按下，由 Server 打开面板，不改组字。
    bool _MatchCloudClipboardHotkey(WPARAM wParam);
    bool _MatchModifierReleaseHotkey(WPARAM wParam, LPARAM lParam, _Out_ GUID *hotkeyGuid);
    bool _QueueInputHotkey(_In_ ITfContext *pContext, REFGUID hotkeyGuid, _Out_ BOOL *pIsEaten);
    // 选中文字造词（#11949，Key/SelectionWordShortcut.cpp）：没有组字时认 `keybindings.add_selected_word`，按下后读选区交给 Server。
    bool _MatchSelectionWordShortcut(WPARAM wParam);
    void _RequestSelectionWord(_In_ ITfContext *pContext);

    // Not every host completes a bare-Shift release through ITfKeyEventSink.
    // mintty routes composition through the legacy IMM bridge and forwards no
    // bare modifier key-up at all; Word delivers neither OnTestKeyUp nor
    // OnKeyUp for one. Both lose the CN/EN toggle, so this hook is installed
    // for every host rather than a named list of them - a list only ever grows
    // one bug report at a time.
    //
    // It observes this host thread alone and feeds a missed bare-Shift release
    // back into the normal deferred hotkey path. Hosts that do deliver the
    // release are unaffected: _MarkBareShiftHandled() latches the sequence the
    // key-event sink already toggled, so it never toggles twice. Hosts with a
    // stale GetKeyState are handled in the sink through the arming latch.
    void _InitBareShiftKeyboardHook();
    void _UninitBareShiftKeyboardHook();
    void _HandleHookedBareShiftRelease(UINT sequence, UINT virtualKey, UINT scanCode);
    bool _QueueBareShiftTap(_In_ ITfContext *pContext, UINT virtualKey, UINT scanCode,
                            bool singleSide);
    bool _ResolveDeferredShiftTap(uint64_t replayToken);
    void _MarkBareShiftHandled();
    static LRESULT CALLBACK _BareShiftKeyboardHookProc(int code, WPARAM wParam, LPARAM lParam);
    static thread_local CMetasequoiaIME *_bareShiftHookOwner;

    void _StartComposition(_In_ ITfContext *pContext);
    HRESULT _EndComposition(_In_opt_ ITfContext *pContext, _In_opt_ ITfComposition *expectedComposition = nullptr,
                            bool bypassFocusValidation = false);
    BOOL _IsComposing();
    BOOL _IsKeyboardDisabled();

    HRESULT _AddComposingAndChar(TfEditCookie ec, _In_ ITfContext *pContext, _In_ CStringRange *pstrAddString);
    HRESULT _CommitTextWithCursor(TfEditCookie ec, ITfContext *context, const std::wstring &text,
                                   std::size_t suffixUnits, bool *canRefresh = nullptr);
    HRESULT _AddCharAndFinalize(TfEditCookie ec, _In_ ITfContext *pContext, _In_ CStringRange *pstrAddString);
    HRESULT _InsertTextToComposition(TfEditCookie ec, _In_ ITfContext *pContext, _In_ CStringRange *pstrAddString);
    HRESULT _SetCompositionTextAndSelection(TfEditCookie ec, _In_ ITfContext *pContext,
                                            _In_ CStringRange *pstrAddString);

    BOOL _FindComposingRange(TfEditCookie ec, _In_ ITfContext *pContext, _In_ ITfRange *pSelection,
                             _Outptr_result_maybenull_ ITfRange **ppRange);
    HRESULT _SetInputString(TfEditCookie ec, _In_ ITfContext *pContext, _Out_opt_ ITfRange *pRange,
                            _In_ CStringRange *pstrAddString, BOOL exist_composing);
    HRESULT _InsertAtSelection(TfEditCookie ec, _In_ ITfContext *pContext, _In_ CStringRange *pstrAddString,
                               _Outptr_ ITfRange **ppCompRange);

    HRESULT _RemoveDummyCompositionForComposing(TfEditCookie ec, _In_ ITfComposition *pComposition);

    // Invoke key handler edit session
    HRESULT _InvokeKeyHandler(_In_ ITfContext *pContext, UINT code, WCHAR wch, DWORD flags, _KEYSTROKE_STATE keyState,
                              uint64_t requestId, std::wstring prefetchedText = {}, UINT localResetToken = 0,
                              uint64_t expectedCompositionEpoch = 0, uint64_t expectedFocusToken = 0,
                              uint64_t deferredReplayToken = 0,
                              std::optional<std::size_t> cursorSuffix = std::nullopt,
                              std::optional<msime::tsf::UiLessCandidateSelection> uiLessCandidate = std::nullopt);
    HRESULT _RequestDirectPunctuationEditSession(_In_ ITfContext *pContext, UINT code, WCHAR wch, uint64_t requestId,
                                                 std::wstring prefetchedText, uint64_t expectedFocusToken = 0,
                                                 uint64_t expectedCompositionEpoch = 0,
                                                 uint64_t deferredReplayToken = 0,
                                                 std::optional<std::size_t> cursorSuffix = std::nullopt);

    // function for the language property
    BOOL _SetCompositionLanguage(TfEditCookie ec, _In_ ITfContext *pContext);

    // function for the display attribute
    void _ClearCompositionDisplayAttributes(TfEditCookie ec, _In_ ITfContext *pContext,
                                            _In_opt_ ITfComposition *expectedComposition = nullptr);
    BOOL _SetCompositionDisplayAttributes(TfEditCookie ec, _In_ ITfContext *pContext, TfGuidAtom gaDisplayAttribute);
    BOOL _SetCompositionDisplayAttributesForRange(TfEditCookie ec, _In_ ITfContext *pContext,
                                                  _In_ ITfRange *pRangeComposition, TfGuidAtom gaDisplayAttribute);
    BOOL _InitDisplayAttributeGuidAtom();

    BOOL _InitThreadMgrEventSink();
    void _UninitThreadMgrEventSink();
    void _HandleFocusedContextStackChange(_In_opt_ ITfContext *changedContext);
    void _SyncHostContextFocus(_In_opt_ ITfContext *context);
    void _SyncHostDocumentFocus(_In_opt_ ITfDocumentMgr *document);

    BOOL _InitTextEditSink(_In_opt_ ITfDocumentMgr *pDocMgr);

    void _UpdateLanguageBarOnSetFocus(_In_ ITfDocumentMgr *pDocMgrFocus);

    BOOL _InitKeyEventSink();
    void _UninitKeyEventSink();

    BOOL _InitActiveLanguageProfileNotifySink();
    void _UninitActiveLanguageProfileNotifySink();

    BOOL _IsKeyEaten(_In_ ITfContext *pContext, UINT codeIn, _Out_ UINT *pCodeOut, _Out_writes_(1) WCHAR *pwch,
                     _Out_opt_ _KEYSTROKE_STATE *pKeyState, _In_opt_ const WCHAR *translatedWch = nullptr,
                     bool freshCompositionState = false);

    BOOL _IsRangeCovered(TfEditCookie ec, _In_ ITfRange *pRangeTest, _In_ ITfRange *pRangeCover);
    VOID _DeleteCandidateList(BOOL fForce, _In_opt_ ITfContext *pContext);

    WCHAR ConvertVKey(UINT code);

    BOOL _InitThreadFocusSink();
    void _UninitThreadFocusSink();

    BOOL _InitFunctionProviderSink();
    void _UninitFunctionProviderSink();

    BOOL _AddTextProcessorEngine();

    void _StartThemeRegistryWatcher();
    void _StopThemeRegistryWatcher();
    void _RefreshLanguageBarThemeIcons();
    void _RequestLanguageBarCapsIconRefresh();

    BOOL VerifyMetasequoiaIMECLSID(_In_ REFCLSID clsid);

    friend LRESULT CALLBACK CMetasequoiaIME_WindowProc(HWND wndHandle, UINT uMsg, WPARAM wParam, LPARAM lParam);

  private:
    ITfThreadMgr *_pThreadMgr;
    TfClientId _tfClientId;
    DWORD _dwActivateFlags;

    // The cookie of ThreadMgrEventSink
    DWORD _threadMgrEventSinkCookie;

    ITfContext *_pTextEditSinkContext;
    ITfContext *_hostFocusContext = nullptr;
    msime::tsf::HostFocusState _hostFocusState;
    DWORD _textEditSinkCookie;

    // The cookie of ActiveLanguageProfileNotifySink
    DWORD _activeLanguageProfileNotifySinkCookie;

    // The cookie of ThreadFocusSink
    DWORD _dwThreadFocusSinkCookie;

    // Composition Processor Engine object.
    CCompositionProcessorEngine *_pCompositionProcessorEngine;

    // Language bar item object.
    CLangBarItemButton *_pLangBarItem;

    // the current composition object.
    ITfComposition *_pComposition;

    // guidatom for the display attibute.
    TfGuidAtom _gaDisplayAttributeInput;
    TfGuidAtom _gaDisplayAttributeConverted;

    CANDIDATE_MODE _candidateMode;
    CCandidateListUIPresenter *_pCandidateListUIPresenter;
    BOOL _isCandidateWithWildcard : 1;
    // 正显示的上屏后联想：宿主会话的代次（0 表示没有显示）、它所在的上下文和显示时光标所在的空区间。区间两端都向后吸附，光标处再插入文字时区间留在原地，光标就和它对不上了。
    uint64_t _predictionGeneration = 0;
    std::size_t _predictionRows = 0;
    ITfContext *_pPredictionContext = nullptr;
    ITfRange *_pPredictionAnchor = nullptr;
    void _ForgetPrediction();

    // Last smart-punctuation commit, used to detect a backspace rejection.
    // The key event last counted by _NotePassthroughStatistics; a host can query the same event more than once.
    UINT _passthroughStatsVirtualKey = 0;
    LONG _passthroughStatsMessageTime = 0;
    // The key press last counted by _NoteKeyPressStatistics (scan code plus extended bit) and its message time; the Test and Key probes of one press share both.
    UINT _keyPressStatsKey = 0;
    LONG _keyPressStatsMessageTime = 0;
    // _NotePassthroughKeySound 上一次报给 Server 的按下（扫描码加扩展位）和它的消息时间：同一次按下可能被探测不止一次。
    UINT _passthroughSoundKey = 0;
    LONG _passthroughSoundMessageTime = 0;
    WCHAR _smartPunctuationKey = 0;
    WCHAR _smartPunctuationPrecedingChar = 0;
    bool _smartPunctuationCommittedAscii = false;
    bool _smartPunctuationAsciiRejected = false;
    ULONGLONG _smartPunctuationCommitTick = 0;
    uint64_t _smartPunctuationFocusToken = 0;
    HWND _smartPunctuationForegroundWindow = nullptr;
    WCHAR _pendingSmartPunctuationReplacement = 0;
    WCHAR _pendingSmartPunctuationTrailing = 0;
    int _pendingSmartPunctuationDeletes = 1;
    uint64_t _pendingSmartPunctuationFocusToken = 0;
    HWND _pendingSmartPunctuationForegroundWindow = nullptr;
    ULONGLONG _pendingSmartPunctuationDeadline = 0;

    // A just-committed standalone Chinese punctuation awaiting a following
    // space. The edit-session conversion is local to TSF and never enters IPC.
    bool _smartPunctuationSpaceArmed = false;
    WCHAR _smartPunctuationSpaceChinese = 0;
    // The character that sat before the punctuation at commit time. The focus
    // token and foreground window cannot tell a caret that moved within the
    // same document from one that never moved, so this is what distinguishes
    // the punctuation that was armed from an identical one elsewhere.
    WCHAR _smartPunctuationSpaceBeforeChar = 0;
    uint64_t _smartPunctuationSpaceFocusToken = 0;
    HWND _smartPunctuationSpaceForegroundWindow = nullptr;
    // 标点之后又按过别的键。读不回文档时兑现要靠 SendInput 盲删一个字符，那时它必须为假。
    bool _smartPunctuationSpaceInterrupted = false;
    bool _smartPunctuationRevertArmed = false;
    WCHAR _smartPunctuationRevertAscii = 0;
    WCHAR _smartPunctuationRevertChinese = 0;
    WCHAR _smartPunctuationRevertBeforeChar = 0;
    // 转换时在 ASCII 标点后补了空格，反悔要连空格一起删。
    bool _smartPunctuationRevertTrailing = false;
    uint64_t _smartPunctuationRevertFocusToken = 0;
    HWND _smartPunctuationRevertForegroundWindow = nullptr;
    ULONGLONG _smartPunctuationRevertDeadline = 0;

    // Last character known to have reached the application. Hosts such as the
    // VS Code terminal back the context with a proxy text store that only ever
    // receives what this tip commits: keys they route straight to the pty leave
    // no trace, so reading the document there yields nothing or stale text.
    // Keys passed through to the application are tracked here instead, and the
    // document read is used only while this is invalid.
    WCHAR _smartPunctuationShadowChar = 0;
    bool _smartPunctuationShadowValid = false;

    struct PairedPunctuationEntry
    {
        WCHAR opening = 0;
        WCHAR closing = 0;
        uint64_t focusToken = 0;
    };
    std::vector<PairedPunctuationEntry> _pairedPunctuationStack;
    // 日语空格「変換」：Server 已经开始转换的那段组字（Global/JapaneseConversionPolicy.h）。
    Global::JapaneseConversionMark _japaneseConversion;
    struct CreatingWordRestoreEntry
    {
        std::string consumedRaw;
        std::wstring previousWord;
    };
    std::vector<CreatingWordRestoreEntry> _creatingWordRestoreHistory;
    struct ApplicationKeyReplay
    {
        ITfContext *context = nullptr;
        UINT marker = 0;
        UINT virtualKey = 0;
        uint64_t focusToken = 0;
        uint64_t focusGeneration = 0;
        ULONGLONG deadline = 0;
        HWND foregroundWindow = nullptr;
        bool downSent = false;
        bool upSent = false;
        bool downObserved = false;
    };
    ApplicationKeyReplay _applicationKeyReplay;
    int _pendingPairedCaretDelta = 0;
    uint64_t _pendingPairedCaretFocusToken = 0;
    ULONGLONG _pendingPairedCaretDeadline = 0;
    bool _pairedCaretRetryTimerActive = false;

    ITfDocumentMgr *_pDocMgrLastFocused;

    ITfContext *_pContext;

    ITfCompartment *_pSIPIMEOnOffCompartment;
    DWORD _dwSIPIMEOnOffCompartmentSinkCookie;

    HWND _msgWndHandle;
    HKEY _themeRegKey;
    HANDLE _themeRegEvent;
    std::thread *_pThemeWatcherThread;
    std::atomic<bool> _stopThemeWatcher;
    std::thread *_pIpcThread;
    std::atomic<HANDLE> _hToTsfWorkerThreadPipe;
    std::atomic<UINT> _workerPipeGeneration;
    HANDLE _ipcStopEvent;
    std::atomic<bool> _shouldStopIpcThread;
    // 宿主线程独占。连接失败的退避定时器到期前，合并同一焦点上的重连请求。
    bool _ipcReconnectTimerArmed = false;
    UINT _ipcReconnectDelayMs;
    UINT _ipcConsecutiveFailures;
    std::mutex _pendingCommitCandidateMutex;
    WorkerCandidateCommit _pendingContinuationFailure;
    std::map<UINT, WorkerCandidateCommit> _pendingServerCommitMessages;
    std::map<UINT, WorkerCompartmentSwitch> _pendingWorkerSwitchMessages;
    std::map<UINT, AsyncKeyRequest> _pendingAsyncKeyMessages;
    std::atomic<bool> _workerCommitReady;
    std::atomic<uint64_t> _expectedWorkerFocusToken;
    std::atomic<uint64_t> _acknowledgedWorkerFocusToken;
    std::atomic<uint32_t> _workerServerCapabilities{0};
    std::atomic<uint64_t> _compositionEpoch;
    // 较新的实际编辑作废旧提交的剩余定位步骤；只排队、尚未获得写锁的键不推进。
    uint64_t _editorOperationSerial = 0;
    std::wstring _voiceCompositionAssemble;
    UINT _voiceCompositionAssembleMsg = 0;
    wchar_t _voiceCompositionAssembleGeneration = 0;
    bool _voiceCompositionAssembleActive = false;
    bool _voiceCompositionActive = false;
    // Set while _TerminateComposition ends a composition itself, so a re-entrant OnCompositionTerminated can tell that ending from one the application made.
    bool _terminatingOwnComposition = false;
    std::atomic<bool> _localSessionResetPending;
    std::atomic<UINT> _localSessionResetToken;
    bool _localResetEditSessionQueued;
    UINT _queuedLocalResetToken;
    bool _focusResetPending;
    bool _activationRequired;
    bool _focusLostToWindowsTextInputHost;
    bool _focusLossDeferPending;
    bool _hasPendingServerCandidate;
    UINT _pendingServerCandidateMsgType;
    std::wstring _pendingServerCandidateString;
    std::deque<CCandidateListUIPresenter *> _pendingCandidatePresenterCleanup;
    msime::tsf::WubiCommitOwner _wubiCommitOwner;
    msime::tsf::PreferenceBarrier _preferenceBarrier;
    std::atomic<bool> _preferenceNotificationPending{false};
    std::deque<FanyImePreferencePipe::Transition> _preferenceTransitions;
    ULONGLONG _preferenceTransitionStarted = 0;
    std::deque<DeferredKeyDown> _deferredKeyDowns;
    std::deque<DeferredKeyDown> _deferredAppliedPrefix;
    DeferredKeyDown _deferredKeyInFlight;
    bool _hasDeferredKeyInFlight;
    uint64_t _deferredKeyReplayToken;
    uint64_t _nextDeferredKeyReplayToken;
    bool _deferredKeyProjectionValid;
    bool _deferredKeyClassificationPending = false;
    bool _deferredProjectedImeOpen;
    bool _deferredProjectedPunctuationOpen;
    bool _deferredProjectedDoubleSingleByteOpen;
    size_t _deferredProjectedInputLength;
    std::wstring _deferredProjectedRawInput;
    size_t _deferredProjectedCaret;
    bool _deferredProjectedCandidateActive;
    bool _deferredProjectedUnicodeMode;
    bool _deferredProjectedUrlMode;
    bool _deferredProjectedPhraseActive;
    bool _deferredProjectedKoreanHanjaListOpen;
    bool _deferredProjectedOrdinaryComposition;
    uint64_t _deferredKeyFocusGeneration;
    bool _deferredKeyDrainPosted;
    bool _serverUnavailableFallbackActive;
    std::unique_ptr<msime::tsf::TsfCrashCapture> _crashCapture;

    // True while the current Backspace hold began inside a composition.
    bool _backspaceHoldArmed;

    // Bare Shift/Ctrl toggle arming (Weasel-style: release within timeout).
    bool _shiftHotkeyArmed;
    bool _ctrlHotkeyArmed;
    BYTE _tsfShiftDownMask = 0;
    bool _tsfShiftOverlapped = false;
    bool _bareShiftChordCancelled = false;
    // RDP 切换后可能残留远程会话释放的修饰键位，直到本地再次观察到该键。
    std::uint32_t _staleModifierMaskAfterFocusLoss;
    std::chrono::steady_clock::time_point _modifierHotkeyExpire;
    // 单按 Caps Lock 切换中英文的判定，三个桌面宿主共用一套规则（shared/input/CapsLockTap.h）。
    msime::input::CapsLockTap _capsLockTap;
    // 「打开云剪贴板」快捷键按偏好快照解码一次：快照换了才重新解码，平时按下只比较主键和修饰键。
    std::shared_ptr<const msime::tsf::HostConfiguration> _cloudClipboardChordSource;
    Global::CloudClipboardChord _cloudClipboardChord;

    HHOOK _bareShiftHook;
    BYTE _bareShiftDownMask;
    bool _bareShiftOverlapped = false;
    bool _bareShiftArmed;
    UINT _bareShiftSequence;
    UINT _bareShiftHandledSequence;
    uint64_t _bareShiftFocusGeneration;
    ULONGLONG _bareShiftExpireTick;

    LONG _refCount;

    // Support the search integration
    ITfFnSearchCandidateProvider *_pITfFnSearchCandidateProvider;
};
