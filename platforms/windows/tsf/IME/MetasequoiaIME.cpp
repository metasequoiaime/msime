#include "../../common/GameCompatProfile.h"
#include "../../common/RegistryString.h"
#include "../../common/HostOnlineCandidateSync.h"
#include "../../common/WubiCandidateSelectionPolicy.h"
#include "../../common/PreservedEnglishPunctuation.h"
#include "Private.h"
#include "Globals.h"
#include "MetasequoiaIME.h"
#include "../Global/CandidateUiModePolicy.h"
#include "quick_phrase_cursor_pipe.h"
#include "QuickPhraseCursorReply.h"
#include "ipc_negotiation.h"
#include "CandidateListUIPresenter.h"
#include "CompositionProcessorEngine.h"
#include "Compartment.h"
#include "Define.h"
#include <debugapi.h>
#include <namedpipeapi.h>
#include <winnt.h>
#include <winuser.h>
#include <Windows.h>
#include <shellapi.h>
#include <algorithm>
#include <atomic>
#include <string>
#include <vector>
#include "FanyLog.h"
#include "Ipc.h"
#include "KeyPressStatisticsQueue.h"
#include "CommonUtils.h"
#include "Global/FanyDefines.h"
#include "../Global/CandidateNavigationPolicy.h"
#include "Utils/FanyUtils.h"
#include "../Utils/PerfTimer.h"
#include "../HostConfiguration.h"
#include "../ModulePath.h"
#include "../TsfHostImports.h"
// The TSF sources use the Windows SDK max macro under MSVC; the Engine contract calls std::numeric_limits<...>::max(), which that macro would rewrite.
#pragma push_macro("max")
#undef max
#include "keyboard_composition_pipe.h"
#include "candidate_continuation_pipe.h"
#pragma pop_macro("max")

#pragma comment(lib, "Shell32.lib")
#pragma comment(lib, "Ole32.lib")

namespace
{
constexpr UINT REFRESH_LANG_BAR_THEME_DELAY_MS = 150;
constexpr UINT CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS = 50;
constexpr UINT CONNECT_NAMEDPIPE_MAX_RETRY_INTERVAL_MS = 2000;
constexpr UINT IPC_FAILURES_BEFORE_SERVER_LAUNCH = 6;
constexpr UINT SERVER_LAUNCH_RECONNECT_DELAY_MS = 500;
// 互斥量带版本后缀、注册表键按版本取（shared/contracts/msime_edition.h）：TIP 只认、只拉起自己版本的 Server。full 也带后缀，不带后缀的名字属于 msime-windows。
constexpr wchar_t SERVER_MUTEX_NAME[] = L"Local\\MetasequoiaImeServer_SingleInstance" MSIME_EDITION_NAME_SUFFIX;
constexpr wchar_t SERVER_LAUNCH_MUTEX_NAME[] = L"Local\\MetasequoiaImeServer.Launch" MSIME_EDITION_NAME_SUFFIX;
constexpr wchar_t INSTALL_REGISTRY_KEY[] = MSIME_EDITION_REGISTRY_KEY;
constexpr wchar_t WORKER_WINDOW_CLASS[] = L"MetasequoiaIMEWorkerWnd" MSIME_EDITION_NAME_SUFFIX;
constexpr wchar_t SERVER_PATH_REGISTRY_VALUE[] = L"ServerPath";
std::atomic<UINT> nextWindowMessageToken{0};
std::atomic<bool> serverLaunchInFlight{false};

// 诊断日志里拼「1」或「0」时，`L"x=" + (cond ? L"1" : L"0")` 两边都是指针，会变成指针加。
// 统一走这个函数，返回 std::wstring，和左右两侧的 wstring 串接。
inline std::wstring BoolFlag(bool value)
{
    return value ? L"1" : L"0";
}

bool IsServerAlreadyRunning()
{
    HANDLE mutex = OpenMutexW(SYNCHRONIZE, FALSE, SERVER_MUTEX_NAME);
    if (mutex)
    {
        CloseHandle(mutex);
        return true;
    }

    // uiAccess can put the Server at a different integrity level. Access
    // denied still proves that the named mutex exists.
    return GetLastError() == ERROR_ACCESS_DENIED;
}

std::wstring ReadServerPath()
{
    return msime::windows::read_registry_string_64(
        HKEY_LOCAL_MACHINE, INSTALL_REGISTRY_KEY, SERVER_PATH_REGISTRY_VALUE);
}

bool LaunchServerIfNeeded()
{
    if (IsServerAlreadyRunning())
    {
        return true;
    }

    HANDLE launchMutex = CreateMutexW(nullptr, TRUE, SERVER_LAUNCH_MUTEX_NAME);
    if (!launchMutex)
    {
        // Another integrity level may own the launch gate.
        return GetLastError() == ERROR_ACCESS_DENIED;
    }
    if (GetLastError() == ERROR_ALREADY_EXISTS)
    {
        CloseHandle(launchMutex);
        return true;
    }

    const std::wstring serverPath = ReadServerPath();
    if (serverPath.empty() || GetFileAttributesW(serverPath.c_str()) == INVALID_FILE_ATTRIBUTES)
    {
        if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            QueueTsfDiagnosticLog(L"[msime]: Server path is unavailable; cannot revive Server.");
        }
        ReleaseMutex(launchMutex);
        CloseHandle(launchMutex);
        return false;
    }

    const size_t separator = serverPath.find_last_of(L"\\/");
    const std::wstring workingDirectory =
        separator == std::wstring::npos ? std::wstring{} : serverPath.substr(0, separator);
    const HINSTANCE result =
        ShellExecuteW(nullptr, L"open", serverPath.c_str(), L"--production",
                      workingDirectory.empty() ? nullptr : workingDirectory.c_str(), SW_SHOWNOACTIVATE);
    const bool launched = reinterpret_cast<INT_PTR>(result) > 32;
    ReleaseMutex(launchMutex);
    CloseHandle(launchMutex);
    return launched;
}

DWORD WINAPI ServerLaunchThreadProc(LPVOID parameter)
{
    const HRESULT comInit = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED | COINIT_DISABLE_OLE1DDE);
    LaunchServerIfNeeded();
    if (SUCCEEDED(comInit))
    {
        CoUninitialize();
    }
    serverLaunchInFlight.store(false, std::memory_order_release);
    // The reference taken in RequestServerLaunch keeps the TIP mapped even if
    // the host deactivates it while the shell is still resolving the Server.
    FreeLibraryAndExitThread(static_cast<HMODULE>(parameter), 0);
    return 0;
}

// Starting the uiAccess Server goes through the shell, which can block for
// seconds. Every caller here is on the host's TSF/UI thread, where a stall
// freezes the application's message pump and makes cross-apartment calls into
// this TIP (ITfLangBarItemButton::GetIcon among them) fail. Hand the launch to
// a throwaway thread and let the reconnect timer discover the Server.
//
// Returns true when the Server is running or a launch is under way.
bool RequestServerLaunch()
{
    if (IsServerAlreadyRunning())
    {
        return true;
    }
    if (serverLaunchInFlight.exchange(true, std::memory_order_acq_rel))
    {
        return true;
    }

    HMODULE selfModule = nullptr;
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS, reinterpret_cast<LPCWSTR>(&ServerLaunchThreadProc),
                            &selfModule))
    {
        serverLaunchInFlight.store(false, std::memory_order_release);
        return false;
    }

    const HANDLE launchThread = CreateThread(nullptr, 0, ServerLaunchThreadProc, selfModule, 0, nullptr);
    if (!launchThread)
    {
        FreeLibrary(selfModule);
        serverLaunchInFlight.store(false, std::memory_order_release);
        return false;
    }
    CloseHandle(launchThread);
    return true;
}

UINT NextWindowMessageToken()
{
    UINT token = 0;
    do
    {
        token = nextWindowMessageToken.fetch_add(1, std::memory_order_relaxed) + 1;
    } while (token == 0);
    return token;
}

void SendCurrentImeStatusSnapshot(CMetasequoiaIME *pIME, bool assertsFocusOwnership = false)
{
    if (!Global::g_connected || !pIME || !pIME->GetCompositionProcessorEngine() || !pIME->_GetThreadMgr())
    {
        // Distinct from the drop inside the pipe layer: the compartments are
        // never even read here, so no value was available to resend later.
        return;
    }

    if (assertsFocusOwnership)
    {
        // The claim makes the Server re-route to this client, so it must be
        // backed by the one authority that cannot be held by two threads at
        // once. Document focus alone is not enough: an app may call SetFocus
        // on a background thread manager.
        BOOL hasThreadFocus = FALSE;
        if (FAILED(pIME->_GetThreadMgr()->IsThreadFocus(&hasThreadFocus)) || !hasThreadFocus)
        {
            return;
        }
    }

    // 焦点换到另一个字段（包括密码框）时这里会被调到：属性随快照一起报，Server 在进入密码框时就停掉背景音乐，不必等一个永远不会到来的按键。
    pIME->_NoteFieldTraitsForServer();
    CCompositionProcessorEngine *engine = pIME->GetCompositionProcessorEngine();
    SendIMEStatusSnapshotToUIProcessViaNamedPipe(
        engine->GetIMEMode(pIME->_GetThreadMgr(), pIME->_GetClientId()),
        engine->GetDoubleSingleByteMode(pIME->_GetThreadMgr(), pIME->_GetClientId()),
        engine->GetPunctuationMode(pIME->_GetThreadMgr(), pIME->_GetClientId()), assertsFocusOwnership);
}

class CPunctuationCommitEditSession : public CEditSessionBase
{
  public:
    CPunctuationCommitEditSession(CMetasequoiaIME *pTextService, ITfContext *pContext, UINT code, WCHAR wch,
                                  uint64_t requestId, LARGE_INTEGER requestStartQpc, std::wstring prefetchedText,
                                  uint64_t focusToken, uint64_t compositionEpoch, uint64_t deferredReplayToken,
                                  std::optional<std::size_t> cursorSuffix)
        : CEditSessionBase(pTextService, pContext), _code(code), _wch(wch), _requestId(requestId),
          _requestStartQpc(requestStartQpc), _prefetchedText(std::move(prefetchedText)), _focusToken(focusToken),
          _compositionEpoch(compositionEpoch), _deferredReplayToken(deferredReplayToken), _cursorSuffix(cursorSuffix)
    {
        if (_requestStartQpc.QuadPart == 0)
        {
            QueryPerformanceCounter(&_requestStartQpc);
        }
    }

    STDMETHODIMP DoEditSession(TfEditCookie ec) override
    {
        struct Completion
        {
            CMetasequoiaIME *textService;
            uint64_t token;
            bool applied = false;
            ~Completion()
            {
                if (textService && token != 0)
                {
                    if (applied)
                    {
                        textService->_CompleteDeferredKeyReplay(token);
                    }
                    else
                    {
                        textService->_RetryDeferredKeyReplay(token);
                    }
                }
            }
        } completion{_pTextService, _deferredReplayToken, false};

        if (!_pTextService->_IsFocusSessionCurrent(_focusToken, _pContext) ||
            !_pTextService->_IsCompositionEpochCurrent(_compositionEpoch))
        {
            return S_FALSE;
        }
        PerfTimer timer;
        _pTextService->_BeginEditorOperation();
        HRESULT hr = _cursorSuffix
            ? _pTextService->_CommitServerExactText(ec, _pContext, _prefetchedText, _cursorSuffix)
            : _pTextService->_HandleCompositionPunctuation(ec, _pContext, _code, _wch, _requestId, _prefetchedText);
        completion.applied = hr == S_OK;
        LARGE_INTEGER freq = {};
        LARGE_INTEGER nowQpc = {};
        QueryPerformanceFrequency(&freq);
        QueryPerformanceCounter(&nowQpc);
        const double queueElapsedMs = static_cast<double>(nowQpc.QuadPart - _requestStartQpc.QuadPart) * 1000.0 /
                                      static_cast<double>(freq.QuadPart);
        return hr;
    }

  private:
    UINT _code;
    WCHAR _wch;
    uint64_t _requestId;
    LARGE_INTEGER _requestStartQpc;
    std::wstring _prefetchedText;
    uint64_t _focusToken;
    uint64_t _compositionEpoch;
    uint64_t _deferredReplayToken;
    std::optional<std::size_t> _cursorSuffix;
};

class CCommitCandidateAndContinueEditSession : public CEditSessionBase
{
  public:
    CCommitCandidateAndContinueEditSession(CMetasequoiaIME *pTextService, ITfContext *pContext, std::wstring payload,
                                           uint64_t focusToken, uint64_t compositionEpoch,
                                           uint64_t replayToken, uint64_t generation, std::optional<std::size_t> cursorSuffix)
        : CEditSessionBase(pTextService, pContext), _payload(std::move(payload)), _focusToken(focusToken),
          _compositionEpoch(compositionEpoch), _replayToken(replayToken), _generation(generation), _cursorSuffix(cursorSuffix)
    {
    }

    STDMETHODIMP DoEditSession(TfEditCookie ec) override
    {
        if (!_pTextService->_IsFocusSessionCurrent(_focusToken, _pContext) ||
            !_pTextService->_IsCompositionEpochCurrent(_compositionEpoch))
        {
            return S_FALSE;
        }
        if (!_pTextService->_IsWubiWorkerEditCurrent(_replayToken, _generation, _pContext)) return S_FALSE;
        _pTextService->_BeginEditorOperation();
        const HRESULT result = _pTextService->_HandleCommitCandidateAndContinue(ec, _pContext, _payload, _cursorSuffix);
        if (_replayToken) _pTextService->_FinishWubiWorkerEdit(_replayToken, result == S_OK);
        return result;
    }

  private:
    std::wstring _payload;
    uint64_t _focusToken;
    uint64_t _compositionEpoch;
    uint64_t _replayToken, _generation;
    std::optional<std::size_t> _cursorSuffix;
};

class CDeferredApplicationTextEditSession : public CEditSessionBase
{
  public:
    CDeferredApplicationTextEditSession(CMetasequoiaIME *pTextService, ITfContext *pContext, WCHAR wch,
                                        uint64_t focusToken, uint64_t focusGeneration, uint64_t replayToken,
                                        HWND foregroundWindow)
        : CEditSessionBase(pTextService, pContext), _wch(wch), _focusToken(focusToken),
          _focusGeneration(focusGeneration), _replayToken(replayToken), _foregroundWindow(foregroundWindow)
    {
    }

    STDMETHODIMP DoEditSession(TfEditCookie ec) override
    {
        if (!_pTextService->_IsDeferredApplicationTextCurrent(
                _replayToken, _focusGeneration, _pContext, _foregroundWindow, _focusToken))
        {
            _pTextService->_RetryDeferredKeyReplay(_replayToken);
            return S_FALSE;
        }

        TF_SELECTION selection = {};
        ULONG fetched = 0;
        bool textApplied = false;
        HRESULT hr = _pContext->GetSelection(ec, TF_DEFAULT_SELECTION, 1, &selection, &fetched);
        if (SUCCEEDED(hr) && fetched == 1 && selection.range)
        {
            // GetSelection 也会重入；写入前再次核验原槽与前台，失效后不能回退成应用插字。
            if (!_pTextService->_IsDeferredApplicationTextCurrent(
                _replayToken, _focusGeneration, _pContext, _foregroundWindow, _focusToken))
            {
                selection.range->Release();
                _pTextService->_RetryDeferredKeyReplay(_replayToken);
                return S_FALSE;
            }
            hr = selection.range->SetText(ec, 0, &_wch, 1);
            if (SUCCEEDED(hr))
            {
                // SetText is the irreversible operation.  A subsequent
                // selection-placement failure must not retry the character,
                // otherwise the application receives it twice.
                textApplied = true;
                // 回放的按键到这里才真正进文档：前文影子按这个顺序记，入队时记账会把后面
                // 排队的字当成前文（屏障里连打 `.` `1` 就是这么错的）。
                _pTextService->_NoteSmartPunctuationDocumentText(_wch);
                selection.range->Collapse(ec, TF_ANCHOR_END);
                hr = _pContext->SetSelection(ec, 1, &selection);
            }
            selection.range->Release();
        }
        else if (SUCCEEDED(hr))
        {
            hr = E_FAIL;
        }

        if (textApplied)
        {
            _pTextService->_CompleteDeferredKeyReplay(_replayToken);
        }
        else
        {
            _pTextService->_RetryDeferredKeyReplay(_replayToken);
        }
        return hr;
    }

  private:
    WCHAR _wch;
    uint64_t _focusToken;
    uint64_t _focusGeneration;
    uint64_t _replayToken;
    HWND _foregroundWindow;
};

} // namespace

//+---------------------------------------------------------------------------
//
// CreateInstance
//
//----------------------------------------------------------------------------

/* static */
HRESULT CMetasequoiaIME::CreateInstance(_In_ IUnknown *pUnkOuter, REFIID riid, _Outptr_ void **ppvObj)
{
    CMetasequoiaIME *pMetasequoiaIME = nullptr;
    HRESULT hr = S_OK;

    if (ppvObj == nullptr)
    {
        return E_INVALIDARG;
    }

    *ppvObj = nullptr;

    if (nullptr != pUnkOuter)
    {
        return CLASS_E_NOAGGREGATION;
    }

    pMetasequoiaIME = new (std::nothrow) CMetasequoiaIME();
    if (pMetasequoiaIME == nullptr)
    {
        return E_OUTOFMEMORY;
    }

    hr = pMetasequoiaIME->QueryInterface(riid, ppvObj);

    pMetasequoiaIME->Release();

    return hr;
}

//+---------------------------------------------------------------------------
//
// ctor
//
//----------------------------------------------------------------------------

CMetasequoiaIME::CMetasequoiaIME()
{
    DllAddRef();

    _pThreadMgr = nullptr;

    _threadMgrEventSinkCookie = TF_INVALID_COOKIE;

    _pTextEditSinkContext = nullptr;
    _textEditSinkCookie = TF_INVALID_COOKIE;

    _activeLanguageProfileNotifySinkCookie = TF_INVALID_COOKIE;

    _dwThreadFocusSinkCookie = TF_INVALID_COOKIE;

    _pComposition = nullptr;

    _pCompositionProcessorEngine = nullptr;

    _candidateMode = CANDIDATE_NONE;
    _pCandidateListUIPresenter = nullptr;
    _isCandidateWithWildcard = FALSE;

    _pDocMgrLastFocused = nullptr;

    _pSIPIMEOnOffCompartment = nullptr;
    _dwSIPIMEOnOffCompartmentSinkCookie = 0;
    _msgWndHandle = nullptr;
    _themeRegKey = nullptr;
    _themeRegEvent = nullptr;
    _pThemeWatcherThread = nullptr;
    _stopThemeWatcher = false;

    _pContext = nullptr;

    _refCount = 1;
    _pITfFnSearchCandidateProvider = nullptr;

    _msgWndHandle = nullptr;
    _pIpcThread = nullptr;
    _hToTsfWorkerThreadPipe.store(nullptr);
    _workerPipeGeneration.store(0);
    _ipcStopEvent = nullptr;
    _shouldStopIpcThread = false;
    _ipcReconnectDelayMs = CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS;
    _ipcConsecutiveFailures = 0;
    _workerCommitReady.store(false);
    _expectedWorkerFocusToken.store(0);
    _acknowledgedWorkerFocusToken.store(0);
    _compositionEpoch.store(1);
    _voiceCompositionAssemble.clear();
    _voiceCompositionAssembleMsg = 0;
    _voiceCompositionAssembleGeneration = 0;
    _voiceCompositionAssembleActive = false;
    _voiceCompositionActive = false;
    _localSessionResetPending.store(false);
    _localSessionResetToken.store(0);
    _localResetEditSessionQueued = false;
    _queuedLocalResetToken = 0;
    _focusResetPending = false;
    _activationRequired = false;
    _focusLostToWindowsTextInputHost = false;
    _focusLossDeferPending = false;
    _hasPendingServerCandidate = false;
    _pendingServerCandidateMsgType = Global::DataFromServerMsgType::OutofRange;
    _hasDeferredKeyInFlight = false;
    _deferredKeyReplayToken = 0;
    _nextDeferredKeyReplayToken = 0;
    _deferredKeyProjectionValid = false;
    _deferredProjectedImeOpen = false;
    _deferredProjectedPunctuationOpen = false;
    _deferredProjectedDoubleSingleByteOpen = false;
    _deferredProjectedInputLength = 0;
    _deferredProjectedRawInput.clear();
    _deferredProjectedCaret = 0;
    _deferredProjectedCandidateActive = false;
    _deferredProjectedUnicodeMode = false;
    _deferredProjectedUrlMode = false;
    _deferredProjectedPhraseActive = false;
    _deferredProjectedKoreanHanjaListOpen = false;
    _deferredProjectedOrdinaryComposition = true;
    _deferredKeyFocusGeneration = 1;
    _deferredKeyDrainPosted = false;
    _serverUnavailableFallbackActive = false;
    _backspaceHoldArmed = false;
    _passthroughStatsVirtualKey = 0;
    _passthroughStatsMessageTime = 0;
    _shiftHotkeyArmed = false;
    _ctrlHotkeyArmed = false;
    _staleModifierMaskAfterFocusLoss = 0;
    _modifierHotkeyExpire = {};
    _bareShiftHook = nullptr;
    _bareShiftDownMask = 0;
    _bareShiftArmed = false;
    _bareShiftSequence = 0;
    _bareShiftHandledSequence = 0;
    _bareShiftFocusGeneration = 0;
    _bareShiftExpireTick = 0;
}

thread_local CMetasequoiaIME *CMetasequoiaIME::_bareShiftHookOwner = nullptr;

//+---------------------------------------------------------------------------
//
// dtor
//
//----------------------------------------------------------------------------

CMetasequoiaIME::~CMetasequoiaIME()
{
    _crashCapture.reset();
    _UninitBareShiftKeyboardHook();
    _ClearDeferredKeyDowns();
    // Deactivate normally owns the unbind.  Keep this owner-aware fallback for
    // partial activation failures without allowing a delayed old service
    // destructor to clear a newer service's TLS bindings.
    UnbindNamedpipeFocusState(this);
    if (_pCandidateListUIPresenter)
    {
        delete _pCandidateListUIPresenter;
        _pCandidateListUIPresenter = nullptr;
    }
    _DrainPendingCandidatePresenterCleanup();

    /* 处理线程的清理 */
    if (_pIpcThread)
    {
        _shouldStopIpcThread.store(true);
        if (_ipcStopEvent)
        {
            SetEvent(_ipcStopEvent);
        }
        HANDLE workerPipe = _hToTsfWorkerThreadPipe.load();
        if (workerPipe && workerPipe != INVALID_HANDLE_VALUE)
        {
            CancelIoEx(workerPipe, nullptr);
        }
        if (_pIpcThread->joinable())
        {
            _pIpcThread->join();
        }
        delete _pIpcThread;
        _pIpcThread = nullptr;
    }
    if (_ipcStopEvent)
    {
        CloseHandle(_ipcStopEvent);
        _ipcStopEvent = nullptr;
    }
    // Last, so DllCanUnloadNow cannot report idle while the IPC thread is still joining.
    DllRelease();
}

HRESULT CMetasequoiaIME::_RequestDeferredApplicationTextEditSession(_In_ ITfContext *pContext, WCHAR wch,
                                                                    uint64_t expectedFocusToken,
                                                                    uint64_t expectedFocusGeneration,
                                                                    uint64_t deferredReplayToken)
{
    if (pContext == nullptr || wch == L'\0' || deferredReplayToken == 0)
    {
        _CompleteDeferredKeyReplay(deferredReplayToken);
        return E_INVALIDARG;
    }

    CDeferredApplicationTextEditSession *editSession = new (std::nothrow) CDeferredApplicationTextEditSession(
        this, pContext, wch, expectedFocusToken, expectedFocusGeneration, deferredReplayToken,
        _deferredKeyInFlight.foregroundWindow);
    if (editSession == nullptr)
    {
        _RetryDeferredKeyReplay(deferredReplayToken);
        return E_OUTOFMEMORY;
    }

    HRESULT editSessionHr = E_FAIL;
    const HRESULT requestHr =
        pContext->RequestEditSession(_tfClientId, editSession, TF_ES_ASYNCDONTCARE | TF_ES_READWRITE, &editSessionHr);
    editSession->Release();
    if (FAILED(requestHr) || FAILED(editSessionHr))
    {
        _RetryDeferredKeyReplay(deferredReplayToken);
    }
    return FAILED(requestHr) ? requestHr : editSessionHr;
}

HRESULT CMetasequoiaIME::_RequestDirectPunctuationEditSession(_In_ ITfContext *pContext, UINT code, WCHAR wch,
                                                              uint64_t requestId, std::wstring prefetchedText,
                                                              uint64_t expectedFocusToken,
                                                              uint64_t expectedCompositionEpoch,
                                                              uint64_t deferredReplayToken,
                                                              std::optional<std::size_t> cursorSuffix)
{
    if (pContext == nullptr)
    {
        return E_INVALIDARG;
    }

    LARGE_INTEGER requestStartQpc = {};
    QueryPerformanceCounter(&requestStartQpc);

    CPunctuationCommitEditSession *pEditSession = new (std::nothrow) CPunctuationCommitEditSession(
        this, pContext, code, wch, requestId, requestStartQpc, std::move(prefetchedText),
        expectedFocusToken != 0 ? expectedFocusToken : _CaptureFocusSessionToken(),
        expectedCompositionEpoch != 0 ? expectedCompositionEpoch : _CaptureCompositionEpoch(), deferredReplayToken, cursorSuffix);
    if (pEditSession == nullptr)
    {
        _RetryDeferredKeyReplay(deferredReplayToken);
        return E_OUTOFMEMORY;
    }

    HRESULT editSessionHr = E_FAIL;
    PerfTimer requestTimer;
    HRESULT requestHr =
        pContext->RequestEditSession(_tfClientId, pEditSession, TF_ES_ASYNCDONTCARE | TF_ES_READWRITE, &editSessionHr);
    pEditSession->Release();
    if (FAILED(requestHr) || FAILED(editSessionHr))
    {
        _RetryDeferredKeyReplay(deferredReplayToken);
    }
    return FAILED(requestHr) ? requestHr : editSessionHr;
}

void CMetasequoiaIME::_QueuePendingServerCandidate(UINT msgType, _In_z_ const WCHAR *pCandidateString)
{
    std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
    _hasPendingServerCandidate = true;
    _pendingServerCandidateMsgType = msgType;
    _pendingServerCandidateString = pCandidateString ? pCandidateString : L"";
}

bool CMetasequoiaIME::_TakePendingServerCandidate(_Out_ UINT *pMsgType, _Out_ std::wstring *pCandidateString)
{
    if (pMsgType == nullptr || pCandidateString == nullptr)
    {
        return false;
    }

    std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
    if (!_hasPendingServerCandidate)
    {
        return false;
    }

    *pMsgType = _pendingServerCandidateMsgType;
    pCandidateString->swap(_pendingServerCandidateString);
    _hasPendingServerCandidate = false;
    _pendingServerCandidateMsgType = Global::DataFromServerMsgType::OutofRange;
    return true;
}

bool CMetasequoiaIME::_PostAsyncKeyRequest(UINT message, UINT code, WCHAR wch, uint64_t requestId,
                                           std::wstring prefetchedText, uint64_t expectedFocusToken,
                                           uint64_t expectedCompositionEpoch, uint64_t deferredReplayToken,
                                           std::optional<std::size_t> cursorSuffix)
{
    switch (message)
    {
    case WM_AsyncServerCandidateKey:
    case WM_AsyncFinalizeCandidate:
    case WM_AsyncPunctuationCommit:
    case WM_AsyncNumberCandidateCommit:
        break;
    default:
        _RetryDeferredKeyReplay(deferredReplayToken);
        return false;
    }

    constexpr size_t maxPendingAsyncKeys = 64;
    const uint64_t focusToken = expectedFocusToken != 0 ? expectedFocusToken : _CaptureFocusSessionToken();
    const uint64_t compositionEpoch =
        expectedCompositionEpoch != 0 ? expectedCompositionEpoch : _CaptureCompositionEpoch();
    const HWND ownerWindow = _msgWndHandle;
    if (focusToken == 0 || !ownerWindow || !IsWindow(ownerWindow))
    {
        if (deferredReplayToken != 0)
        {
            _RetryDeferredKeyReplay(deferredReplayToken);
        }
        else
        {
            MarkNamedpipeSessionDirtyForOwner(this);
        }
        return false;
    }

    UINT token = 0;
    {
        std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
        if (_pendingAsyncKeyMessages.size() < maxPendingAsyncKeys)
        {
            do
            {
                token = NextWindowMessageToken();
            } while (token == 0 || _pendingAsyncKeyMessages.count(token) != 0);
            _pendingAsyncKeyMessages.emplace(token, AsyncKeyRequest{message, code, wch, requestId, focusToken,
                                                                    compositionEpoch, deferredReplayToken,
                                                                    std::move(prefetchedText), cursorSuffix});
        }
    }
    if (token == 0)
    {
        if (deferredReplayToken != 0)
        {
            _RetryDeferredKeyReplay(deferredReplayToken);
        }
        else
        {
            MarkNamedpipeSessionDirtyForOwner(this);
        }
        return false;
    }
    if (!PostMessage(ownerWindow, message, static_cast<WPARAM>(token), 0))
    {
        {
            std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
            _pendingAsyncKeyMessages.erase(token);
        }
        if (deferredReplayToken != 0)
        {
            _RetryDeferredKeyReplay(deferredReplayToken);
        }
        else
        {
            MarkNamedpipeSessionDirtyForOwner(this);
        }
        return false;
    }
    return true;
}

bool CMetasequoiaIME::_PostServerCandidateCommit(_In_z_ const WCHAR *candidateText, std::optional<std::size_t> cursorSuffix)
{
    return _PostServerTextDelivery(WM_CommitCandidate, candidateText, 0, 0, cursorSuffix);
}

bool CMetasequoiaIME::_PostServerCandidateCommitAndContinue(_In_z_ const WCHAR *payload, std::optional<std::size_t> cursorSuffix)
{
    return _PostServerTextDelivery(WM_CommitCandidateAndContinue, payload, 0, 0, cursorSuffix);
}

bool CMetasequoiaIME::_PostServerInsertText(_In_z_ const WCHAR *text)
{
    return _PostServerTextDelivery(WM_InsertText, text);
}

void CMetasequoiaIME::_ResetVoiceCompositionAssemble()
{
    _voiceCompositionAssemble.clear();
    _voiceCompositionAssembleMsg = 0;
    _voiceCompositionAssembleGeneration = 0;
    _voiceCompositionAssembleActive = false;
}

void CMetasequoiaIME::_AssembleVoiceCompositionFrame(const FanyImeNamedpipeDataToTsfWorkerThread &buf)
{
    const FanyImeVoiceCompositionPipe::Frame frame = FanyImeVoiceCompositionPipe::ParseFrame(buf.data);
    if (!frame.valid)
    {
        _ResetVoiceCompositionAssemble();
        return;
    }

    if (frame.first)
    {
        _voiceCompositionAssemble.clear();
        _voiceCompositionAssembleMsg = buf.msg_type;
        _voiceCompositionAssembleGeneration = frame.generation;
        _voiceCompositionAssembleActive = true;
    }
    else if (!_voiceCompositionAssembleActive || frame.generation != _voiceCompositionAssembleGeneration ||
             buf.msg_type != _voiceCompositionAssembleMsg)
    {
        _ResetVoiceCompositionAssemble();
        return;
    }

    if (_voiceCompositionAssemble.size() + frame.chunk.size() > FanyImeVoiceCompositionPipe::kMaxSnapshotChars)
    {
        _ResetVoiceCompositionAssemble();
        return;
    }
    _voiceCompositionAssemble.append(frame.chunk);

    if (!frame.last)
    {
        return;
    }

    const UINT windowMessage = buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CommitVoiceComposition
                                   ? WM_CommitVoiceComposition
                                   : WM_UpdateVoiceComposition;
    const std::wstring snapshot = std::move(_voiceCompositionAssemble);
    _ResetVoiceCompositionAssemble();
    if (_workerCommitReady.load(std::memory_order_acquire))
    {
        _PostServerTextDelivery(windowMessage, snapshot.c_str());
    }
}

void CMetasequoiaIME::_PostCandidateContinuationFailure(uint64_t focus, uint64_t epoch)
{
    // 单独保留一个有界故障槽，正常载荷队列满时仍能请求重置；旧 owner 的失败不能重置新组字。
    if (!focus || !epoch) return;
    {
        std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
        if (_expectedWorkerFocusToken.load(std::memory_order_acquire) != focus ||
            !_IsCompositionEpochCurrent(epoch)) return;
        _pendingContinuationFailure = WorkerCandidateCommit{L"", focus, epoch};
    }
    // 消息队列满时由 UI 线程既有的偏好定时器消费该槽，不从 worker 创建窗口定时器。
    PostMessage(_msgWndHandle, WM_CandidateContinuationFailed, 0, 0);
}

void CMetasequoiaIME::_ConsumeCandidateContinuationFailure()
{
    WorkerCandidateCommit failed;
    {
        std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
        failed = std::move(_pendingContinuationFailure);
        _pendingContinuationFailure = {};
    }
    if (_IsFocusSessionCurrent(failed.focusToken) && _IsCompositionEpochCurrent(failed.compositionEpoch))
        MarkNamedpipeSessionDirtyForOwner(this);
}

void CMetasequoiaIME::_DispatchServerText(WPARAM wParam, KEYSTROKE_FUNCTION function)
{
    WorkerCandidateCommit request;
    if (!_TakeServerCandidateCommit(static_cast<UINT>(wParam), request))
    {
        return;
    }
    if (!_IsFocusSessionCurrent(request.focusToken) || !_IsCompositionEpochCurrent(request.compositionEpoch))
    {
        return;
    }
    HRESULT dispatchResult = E_FAIL;
    ITfDocumentMgr *pDocMgrFocus = nullptr;
    ITfContext *pContext = nullptr;
    if (SUCCEEDED(_GetThreadMgr()->GetFocus(&pDocMgrFocus)) && pDocMgrFocus)
    {
        if (SUCCEEDED(pDocMgrFocus->GetTop(&pContext)) && pContext)
        {
            _KEYSTROKE_STATE KeystrokeState;
            KeystrokeState.Category = CATEGORY_COMPOSING;
            KeystrokeState.Function = function;
            dispatchResult = _InvokeKeyHandler(pContext, 0, 0, 0, KeystrokeState, FANY_IME_UNSOLICITED_REQUEST_ID,
                              std::move(request.text), 0, request.compositionEpoch, request.focusToken);
            pContext->Release();
        }
        pDocMgrFocus->Release();
    }
    if ((function == FUNCTION_CANDIDATE_CONTINUATION || function == FUNCTION_HOST_ONLINE_CANDIDATES) && dispatchResult != S_OK && dispatchResult != TF_S_ASYNC &&
        _IsFocusSessionCurrent(request.focusToken) && _IsCompositionEpochCurrent(request.compositionEpoch))
        MarkNamedpipeSessionDirtyForOwner(this);
}

bool CMetasequoiaIME::_PostServerTextDelivery(UINT windowMessage, _In_z_ const WCHAR *text,
                                             uint64_t expectedFocus, uint64_t expectedEpoch,
                                             std::optional<std::size_t> cursorSuffix)
{
    constexpr size_t maxPendingServerCommits = 64;
    if (!_workerCommitReady.load(std::memory_order_acquire) ||
        _localSessionResetPending.load(std::memory_order_acquire) ||
        _acknowledgedWorkerFocusToken.load(std::memory_order_acquire) == 0)
    {
        return false;
    }
    const HWND ownerWindow = _msgWndHandle;
    if (!ownerWindow || !IsWindow(ownerWindow))
    {
        return false;
    }

    UINT token = 0;
    const uint64_t focusToken = _expectedWorkerFocusToken.load(std::memory_order_acquire);
    const uint64_t compositionEpoch = _CaptureCompositionEpoch();
    if ((expectedFocus && expectedFocus != focusToken) || (expectedEpoch && expectedEpoch != compositionEpoch))
        return false;
    {
        std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
        if (!_workerCommitReady.load(std::memory_order_relaxed) ||
            _localSessionResetPending.load(std::memory_order_relaxed) || focusToken == 0 ||
            _expectedWorkerFocusToken.load(std::memory_order_relaxed) != focusToken ||
            _acknowledgedWorkerFocusToken.load(std::memory_order_relaxed) != focusToken ||
            !_IsCompositionEpochCurrent(compositionEpoch) ||
            _pendingServerCommitMessages.size() >= maxPendingServerCommits)
        {
            return false;
        }
        do
        {
            token = NextWindowMessageToken();
        } while (token == 0 || _pendingServerCommitMessages.count(token) != 0);
        _pendingServerCommitMessages.emplace(token,
                                             WorkerCandidateCommit{text ? text : L"", focusToken, compositionEpoch, cursorSuffix});
    }

    if (!PostMessage(ownerWindow, windowMessage, static_cast<WPARAM>(token), 0))
    {
        std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
        _pendingServerCommitMessages.erase(token);
        if (!expectedFocus) PostMessage(ownerWindow, WM_IpcSessionDirty, 0, 0);
        return false;
    }
    return true;
}

bool CMetasequoiaIME::_PeekServerCandidateCommit(UINT token, _Out_ WorkerCandidateCommit &request)
{
    std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
    const auto entry = _pendingServerCommitMessages.find(token);
    if (entry == _pendingServerCommitMessages.end()) return false;
    request = entry->second;
    return true;
}

bool CMetasequoiaIME::_TakeServerCandidateCommit(UINT token, _Out_ WorkerCandidateCommit &request)
{
    std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
    const auto entry = _pendingServerCommitMessages.find(token);
    if (entry == _pendingServerCommitMessages.end())
    {
        return false;
    }
    request = std::move(entry->second);
    _pendingServerCommitMessages.erase(entry);
    return true;
}

bool CMetasequoiaIME::_PostWorkerCompartmentSwitch(UINT messageType, uint64_t focusToken)
{
    constexpr size_t maxPendingSwitches = 64;
    const bool keyboardCancel = messageType == FanyImeWorkerReplyType::CancelKeyboardComposition;
    if ((!keyboardCancel && (messageType < Global::DataToTsfWorkerThreadMsgType::SwitchToEnglish ||
                            messageType > Global::DataToTsfWorkerThreadMsgType::SwitchToHalfwidth)) ||
        focusToken == 0 ||
        !_workerCommitReady.load(std::memory_order_acquire) ||
        _localSessionResetPending.load(std::memory_order_acquire) ||
        _expectedWorkerFocusToken.load(std::memory_order_acquire) != focusToken ||
        _acknowledgedWorkerFocusToken.load(std::memory_order_acquire) != focusToken)
    {
        return false;
    }

    const HWND ownerWindow = _msgWndHandle;
    if (!ownerWindow || !IsWindow(ownerWindow))
    {
        return false;
    }

    UINT token = 0;
    {
        std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
        if (!_workerCommitReady.load(std::memory_order_relaxed) ||
            _localSessionResetPending.load(std::memory_order_relaxed) ||
            _expectedWorkerFocusToken.load(std::memory_order_relaxed) != focusToken ||
            _acknowledgedWorkerFocusToken.load(std::memory_order_relaxed) != focusToken ||
            _pendingWorkerSwitchMessages.size() >= maxPendingSwitches)
        {
            return false;
        }
        do
        {
            token = NextWindowMessageToken();
        } while (token == 0 || _pendingWorkerSwitchMessages.count(token) != 0);
        _pendingWorkerSwitchMessages.emplace(
            token, WorkerCompartmentSwitch{messageType, focusToken, _CaptureCompositionEpoch()});
    }

    if (!PostMessage(ownerWindow, keyboardCancel ? WM_CancelKeyboardComposition : WM_CheckGlobalCompartment,
                     static_cast<WPARAM>(token), 0))
    {
        std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
        _pendingWorkerSwitchMessages.erase(token);
        return false;
    }
    return true;
}

bool CMetasequoiaIME::_TakeWorkerCompartmentSwitch(UINT token, _Out_ WorkerCompartmentSwitch &request)
{
    std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
    const auto entry = _pendingWorkerSwitchMessages.find(token);
    if (entry == _pendingWorkerSwitchMessages.end())
    {
        return false;
    }
    request = entry->second;
    _pendingWorkerSwitchMessages.erase(entry);
    return true;
}

bool CMetasequoiaIME::_TakeAsyncKeyRequest(UINT message, UINT token, _Out_ AsyncKeyRequest &request)
{
    std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
    const auto entry = _pendingAsyncKeyMessages.find(token);
    if (entry == _pendingAsyncKeyMessages.end() || entry->second.message != message)
    {
        return false;
    }
    request = std::move(entry->second);
    _pendingAsyncKeyMessages.erase(entry);
    return true;
}

void CMetasequoiaIME::_ClearAsyncKeyRequests()
{
    std::vector<uint64_t> deferredReplayTokens;
    {
        std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
        deferredReplayTokens.reserve(_pendingAsyncKeyMessages.size());
        for (const auto &entry : _pendingAsyncKeyMessages)
        {
            if (entry.second.deferredReplayToken != 0)
            {
                deferredReplayTokens.push_back(entry.second.deferredReplayToken);
            }
        }
        _pendingAsyncKeyMessages.clear();
    }
    for (uint64_t replayToken : deferredReplayTokens)
    {
        _RetryDeferredKeyReplay(replayToken);
    }
}

bool CMetasequoiaIME::_IsWubiWorkerEditCurrent(uint64_t token, uint64_t generation, ITfContext *context) const
{
    if (!token)
    {
        auto *host = _pCompositionProcessorEngine ? _pCompositionProcessorEngine->GetHostEngineAdapter() : nullptr;
        return !host || !host->valid();
    }
    return _wubiCommitOwner.editing(token) && _IsDeferredKeyReplayCurrent(token, generation, context);
}

bool CMetasequoiaIME::_FinishWubiLocalEdit(uint64_t token, bool applied)
{
    if (!_wubiCommitOwner.current(token)) return false;
    if (!applied)
    {
        if (_wubiCommitOwner.applied()) { _FinishWubiWorkerEdit(token, false); return true; }
        _wubiCommitOwner.clear();
        return false;
    }
    if (!_wubiCommitOwner.finish_local())
    {
        if (_wubiCommitOwner.has_early_worker()) { _FinishWubiWorkerEdit(token, false); return true; }
        _wubiCommitOwner.clear();
        return false;
    }
    const UINT message = _wubiCommitOwner.take_early_worker();
    // 仅投递，不在原编辑会话的析构阶段嵌套请求写锁。
    if (message && !PostMessage(_msgWndHandle, WM_CommitCandidateAndContinue, message, 0))
        _FinishWubiWorkerEdit(token, false);
    return true;
}

void CMetasequoiaIME::_FinishWubiWorkerEdit(uint64_t token, bool applied)
{
    if (!_wubiCommitOwner.current(token)) return;
    _wubiCommitOwner.clear();
    if (applied) _CompleteDeferredKeyReplay(token);
    else
    {
        _ClearDeferredKeyDowns();
        MarkNamedpipeSessionDirtyForOwner(this);
    }
}

void CMetasequoiaIME::_PollWubiCommit()
{
    if (_wubiCommitOwner.expired(GetTickCount64()))
        _FinishWubiWorkerEdit(_wubiCommitOwner.token(), false);
}

void CMetasequoiaIME::_ClearPendingIpcRequests()
{
    // 已推进的字符不能重放；尚未推进的槽仍由原有发送/编辑失败回调恢复。
    if (_wubiCommitOwner.applied()) _ClearDeferredKeyDowns();
    else _wubiCommitOwner.clear();
    _ClearAsyncKeyRequests();
    ResetNamedpipeReplyState();

    std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
    _pendingServerCommitMessages.clear();
    _pendingContinuationFailure = {};
    _pendingWorkerSwitchMessages.clear();
    _pendingServerCandidateString.clear();
    _hasPendingServerCandidate = false;
    _pendingServerCandidateMsgType = Global::DataFromServerMsgType::OutofRange;
}

uint64_t CMetasequoiaIME::_CaptureFocusSessionToken() const
{
    return _expectedWorkerFocusToken.load(std::memory_order_acquire);
}

bool CMetasequoiaIME::_IsFocusSessionCurrent(uint64_t focusToken, _In_opt_ ITfContext *expectedContext) const
{
    if (focusToken == 0 || !Global::g_connected ||
        _expectedWorkerFocusToken.load(std::memory_order_acquire) != focusToken ||
        _acknowledgedWorkerFocusToken.load(std::memory_order_acquire) != focusToken ||
        !_workerCommitReady.load(std::memory_order_acquire) ||
        _localSessionResetPending.load(std::memory_order_acquire))
    {
        return false;
    }
    if (expectedContext == nullptr)
    {
        return true;
    }
    if (_pThreadMgr == nullptr)
    {
        return false;
    }

    ITfDocumentMgr *documentMgr = nullptr;
    ITfContext *topContext = nullptr;
    bool matches = false;
    if (SUCCEEDED(_pThreadMgr->GetFocus(&documentMgr)) && documentMgr)
    {
        if (SUCCEEDED(documentMgr->GetTop(&topContext)) && topContext)
        {
            matches = topContext == expectedContext;
            topContext->Release();
        }
        documentMgr->Release();
    }
    return matches;
}

uint64_t CMetasequoiaIME::_CaptureCompositionEpoch() const
{
    return _compositionEpoch.load(std::memory_order_acquire);
}

bool CMetasequoiaIME::_IsCompositionEpochCurrent(uint64_t compositionEpoch) const
{
    return compositionEpoch != 0 && _compositionEpoch.load(std::memory_order_acquire) == compositionEpoch;
}

bool CMetasequoiaIME::_IsCompositionCurrent(_In_opt_ ITfComposition *expectedComposition) const
{
    return expectedComposition != nullptr && _pComposition == expectedComposition;
}

bool CMetasequoiaIME::_IsLocalSessionResetCurrent(UINT resetToken) const
{
    return resetToken != 0 && _localResetEditSessionQueued && _queuedLocalResetToken == resetToken &&
           _localSessionResetPending.load(std::memory_order_acquire) &&
           _localSessionResetToken.load(std::memory_order_acquire) == resetToken;
}

void CMetasequoiaIME::_CompleteLocalSessionReset(UINT resetToken)
{
    if (!_localResetEditSessionQueued || _queuedLocalResetToken != resetToken)
    {
        return;
    }
    _localResetEditSessionQueued = false;
    _queuedLocalResetToken = 0;

    const UINT currentToken = _localSessionResetToken.load(std::memory_order_acquire);
    if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
    {
        QueueTsfDiagnosticLog(L"[msime][local-reset] complete stage=enter token=" + std::to_wstring(resetToken) +
                              L" current=" + std::to_wstring(currentToken) + L" composing=" +
                              BoolFlag(_IsComposing()) + L" presenter=" +
                              BoolFlag(_pCandidateListUIPresenter != nullptr));
    }
    if (_localSessionResetPending.load(std::memory_order_acquire) && currentToken != resetToken)
    {
        // A focus loss superseded an already-granted dirty reset.  The old
        // cancel has finished; process the exact newer token before reopening
        // the key path.
        if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            QueueTsfDiagnosticLog(L"[msime][local-reset] complete stage=superseded token=" +
                                  std::to_wstring(resetToken) + L" current=" + std::to_wstring(currentToken));
        }
        _RequestLocalSessionReset(nullptr, currentToken);
        return;
    }
    if (currentToken == resetToken && !_IsComposing() && _pCandidateListUIPresenter == nullptr)
    {
        if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            QueueTsfDiagnosticLog(L"[msime][local-reset] complete stage=cleared token=" +
                                  std::to_wstring(resetToken));
        }
        _localSessionResetPending.store(false, std::memory_order_release);
    }
    else if (currentToken == resetToken && _localSessionResetPending.load(std::memory_order_acquire))
    {
        // A granted edit session can still fail inside the key-state handler.
        // Do not reopen the transport while the old local composition or
        // presenter survives; retire this queue slot and retry the exact token.
        // 组字或候选窗还活着就不清标志，重排定时器重试取消；结合 token 日志定位未完成的取消，
        // 不能仅凭反复 blocked 就认定普通按键与重置互相等待（#9519）。
        if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            QueueTsfDiagnosticLog(L"[msime][local-reset] complete stage=blocked token=" +
                                  std::to_wstring(resetToken) + L" composing=" +
                                  BoolFlag(_IsComposing()) + L" presenter=" +
                                  BoolFlag(_pCandidateListUIPresenter != nullptr) + L" connected=" +
                                  BoolFlag(Global::g_connected));
        }
        if (Global::g_connected && _msgWndHandle && IsWindow(_msgWndHandle))
        {
            _ipcReconnectDelayMs = CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS;
            SetTimer(_msgWndHandle, TIMER_CONNECT_ALL_NAMEDPIPE, _ipcReconnectDelayMs, nullptr);
        }
        return;
    }
    if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
    {
        QueueTsfDiagnosticLog(L"[msime][local-reset] complete stage=drained token=" +
                              std::to_wstring(resetToken) + L" connected=" +
                              BoolFlag(Global::g_connected));
    }
    if (Global::g_connected && _msgWndHandle && IsWindow(_msgWndHandle))
    {
        PostMessage(_msgWndHandle, WM_IpcReconnect, 0, 0);
        _ScheduleDeferredKeyDownDrain();
    }
}

void CMetasequoiaIME::_RequestLocalSessionReset(_In_opt_ ITfContext *preferredContext, UINT resetToken)
{
    if (resetToken == 0 || _localSessionResetToken.load(std::memory_order_acquire) != resetToken ||
        !_localSessionResetPending.load(std::memory_order_acquire))
    {
        return;
    }
    _workerCommitReady.store(false, std::memory_order_release);
    _ClearApplicationKeyReplay();
    _ClearPendingIpcRequests();

    if (_localResetEditSessionQueued)
    {
        // 重置的取消编辑会话已经排过一次，等它回来之前不再排。日志留着这条，好看出是不是卡在这里。
        if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            QueueTsfDiagnosticLog(L"[msime][local-reset] request-skipped stage=edit-session-queued token=" +
                                  std::to_wstring(resetToken) + L" composing=" +
                                  BoolFlag(_IsComposing()) + L" presenter=" +
                                  BoolFlag(_pCandidateListUIPresenter != nullptr));
        }
        return;
    }

    const bool needsCancel = _IsComposing() || _pCandidateListUIPresenter != nullptr;
    if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
    {
        QueueTsfDiagnosticLog(L"[msime][local-reset] request stage=begin token=" + std::to_wstring(resetToken) +
                              L" composing=" + BoolFlag(_IsComposing()) + L" presenter=" +
                              BoolFlag(_pCandidateListUIPresenter != nullptr) + L" needs_cancel=" +
                              BoolFlag(needsCancel));
    }
    if (!needsCancel)
    {
        if (_localSessionResetToken.load(std::memory_order_acquire) == resetToken)
        {
            _localSessionResetPending.store(false, std::memory_order_release);
        }
        if (Global::g_connected && _msgWndHandle && IsWindow(_msgWndHandle))
        {
            PostMessage(_msgWndHandle, WM_IpcReconnect, 0, 0);
            _ScheduleDeferredKeyDownDrain();
        }
        return;
    }

    ITfContext *resetContext = preferredContext;
    if (resetContext)
    {
        resetContext->AddRef();
    }
    else if (_pContext)
    {
        resetContext = _pContext;
        resetContext->AddRef();
    }
    else if (_pThreadMgr)
    {
        ITfDocumentMgr *documentMgr = nullptr;
        if (SUCCEEDED(_pThreadMgr->GetFocus(&documentMgr)) && documentMgr)
        {
            documentMgr->GetTop(&resetContext);
            documentMgr->Release();
        }
    }

    if (resetContext)
    {
        _KEYSTROKE_STATE keyState = {};
        keyState.Category = CATEGORY_COMPOSING;
        // 韩文音节、注音转换、越南文词和藏文音节串是用户已经写下的文字（scheme::CommitsOnBlur），所以离开上下文时上屏它们，其他组字则被丢弃。
        keyState.Function =
            msime::windows::scheme::CommitsOnBlur(Global::InputModeScheme.load(std::memory_order_relaxed))
                ? FUNCTION_COMMIT_SYLLABLE
                : FUNCTION_CANCEL;
        _localResetEditSessionQueued = true;
        _queuedLocalResetToken = resetToken;
        const HRESULT resetRequestHr =
            _InvokeKeyHandler(resetContext, 0, L'\0', 0, keyState, FANY_IME_NO_REQUEST_ID, {}, resetToken);
        if (FAILED(resetRequestHr) && _localResetEditSessionQueued && _queuedLocalResetToken == resetToken)
        {
            // The edit session was not accepted and therefore cannot retire
            // its queue slot. Keep the exact reset gate closed and retry from
            // the reconnect timer; reopening IPC here could bind the old
            // local composition to a new server focus token.
            _localResetEditSessionQueued = false;
            _queuedLocalResetToken = 0;
            if (Global::g_connected && _msgWndHandle && IsWindow(_msgWndHandle))
            {
                _ipcReconnectDelayMs = CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS;
                SetTimer(_msgWndHandle, TIMER_CONNECT_ALL_NAMEDPIPE, _ipcReconnectDelayMs, nullptr);
            }
        }
        resetContext->Release();
        return;
    }

    // No context remains capable of granting an edit session. At least tear
    // down the local presenter so a stale candidate cannot commit later.
    _DeleteCandidateList(TRUE, nullptr);
    if (_localSessionResetToken.load(std::memory_order_acquire) == resetToken)
    {
        _localSessionResetPending.store(false, std::memory_order_release);
    }
    if (Global::g_connected && _msgWndHandle && IsWindow(_msgWndHandle))
    {
        PostMessage(_msgWndHandle, WM_IpcReconnect, 0, 0);
        _ScheduleDeferredKeyDownDrain();
    }
}

void CMetasequoiaIME::_ScheduleCandidatePresenterCleanup(_In_ CCandidateListUIPresenter *pPresenter)
{
    if (pPresenter == nullptr)
    {
        return;
    }

    pPresenter->_PrepareForAsyncCleanup();
    _pendingCandidatePresenterCleanup.push_back(pPresenter);

    if (_msgWndHandle)
    {
        PostMessage(_msgWndHandle, WM_CleanupCandidatePresenter, 0, 0);
    }
}

void CMetasequoiaIME::_DrainPendingCandidatePresenterCleanup()
{
    PerfTimer timer;
    size_t cleanedCount = 0;
    while (!_pendingCandidatePresenterCleanup.empty())
    {
        CCandidateListUIPresenter *pPresenter = _pendingCandidatePresenterCleanup.front();
        _pendingCandidatePresenterCleanup.pop_front();
        if (pPresenter)
        {
            PerfTimer deleteTimer;
            delete pPresenter;
            ++cleanedCount;
        }
    }
}

//+---------------------------------------------------------------------------
//
// QueryInterface
//
//----------------------------------------------------------------------------

STDAPI CMetasequoiaIME::QueryInterface(REFIID riid, _Outptr_ void **ppvObj)
{
    if (ppvObj == nullptr)
    {
        return E_INVALIDARG;
    }

    *ppvObj = nullptr;

    if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_ITfTextInputProcessor))
    {
        *ppvObj = (ITfTextInputProcessor *)this;
    }
    else if (IsEqualIID(riid, IID_ITfTextInputProcessorEx))
    {
        *ppvObj = (ITfTextInputProcessorEx *)this;
    }
    else if (IsEqualIID(riid, IID_ITfThreadMgrEventSink))
    {
        *ppvObj = (ITfThreadMgrEventSink *)this;
    }
    else if (IsEqualIID(riid, IID_ITfTextEditSink))
    {
        *ppvObj = (ITfTextEditSink *)this;
    }
    else if (IsEqualIID(riid, IID_ITfKeyEventSink))
    {
        *ppvObj = (ITfKeyEventSink *)this;
    }
    else if (IsEqualIID(riid, IID_ITfActiveLanguageProfileNotifySink))
    {
        *ppvObj = (ITfActiveLanguageProfileNotifySink *)this;
    }
    else if (IsEqualIID(riid, IID_ITfCompositionSink))
    {
        *ppvObj = (ITfCompositionSink *)this;
    }
    else if (IsEqualIID(riid, IID_ITfDisplayAttributeProvider))
    {
        *ppvObj = (ITfDisplayAttributeProvider *)this;
    }
    else if (IsEqualIID(riid, IID_ITfThreadFocusSink))
    {
        *ppvObj = (ITfThreadFocusSink *)this;
    }
    else if (IsEqualIID(riid, IID_ITfFunctionProvider))
    {
        *ppvObj = (ITfFunctionProvider *)this;
    }
    else if (IsEqualIID(riid, IID_ITfFunction))
    {
        *ppvObj = (ITfFunction *)this;
    }
    else if (IsEqualIID(riid, IID_ITfFnGetPreferredTouchKeyboardLayout))
    {
        *ppvObj = (ITfFnGetPreferredTouchKeyboardLayout *)this;
    }

    if (*ppvObj)
    {
        AddRef();
        return S_OK;
    }

    return E_NOINTERFACE;
}

//+---------------------------------------------------------------------------
//
// AddRef
//
//----------------------------------------------------------------------------

STDAPI_(ULONG) CMetasequoiaIME::AddRef()
{
    return ++_refCount;
}

//+---------------------------------------------------------------------------
//
// Release
//
//----------------------------------------------------------------------------

STDAPI_(ULONG) CMetasequoiaIME::Release()
{
    LONG cr = --_refCount;

    assert(_refCount >= 0);

    if (_refCount == 0)
    {
        delete this;
    }

    return cr;
}

//+---------------------------------------------------------------------------
//
// ITfTextInputProcessorEx::ActivateEx
//
//----------------------------------------------------------------------------

STDAPI CMetasequoiaIME::ActivateEx(ITfThreadMgr *pThreadMgr, TfClientId tfClientId, DWORD dwFlags)
{
    const HRESULT hostImports = msime::tsf::LoadHostImports();
    if (FAILED(hostImports)) return hostImports;

    try {
        _crashCapture = std::make_unique<msime::tsf::TsfCrashCapture>();
    } catch (...) {
        _crashCapture.reset();
    }
    BOOL hasThreadFocus = FALSE;
    HRESULT threadFocusResult = E_FAIL;
    ITfDocumentMgr *pDocMgrFocus = nullptr;

    _pThreadMgr = pThreadMgr;
    _pThreadMgr->AddRef();

    _tfClientId = tfClientId;
    _dwActivateFlags = dwFlags;
    // TF_TMF_IMMERSIVEMODE 不是 ActivateEx 的输入标志，只能从 ThreadMgr 的运行时状态读取。
    if (ITfThreadMgrEx *pThreadMgrEx = nullptr;
        SUCCEEDED(_pThreadMgr->QueryInterface(IID_ITfThreadMgrEx, (void **)&pThreadMgrEx)))
    {
        DWORD activeFlags = 0;
        if (SUCCEEDED(pThreadMgrEx->GetActiveFlags(&activeFlags)))
        {
            _dwActivateFlags |= activeFlags & TF_TMF_IMMERSIVEMODE;
        }
        pThreadMgrEx->Release();
    }
    // 进程名要早于下面的游戏候选窗判定。改用 GetModuleFileNameW，不再像 CommonUtils 的 GetCurrentProcessName 那样对自身开一个带 PROCESS_VM_READ 的句柄。
    {
        const std::wstring modulePath = msime::tsf::ReadModulePath(
            [](wchar_t *buffer, unsigned capacity) { return GetModuleFileNameW(nullptr, buffer, capacity); });
        Global::current_process_name = std::wstring(Global::ProcessBaseName(modulePath));
    }
    msime::tsf::initialize_host_configuration();
    // 游戏声明 UILess 却不画候选时改由水杉画：判定结果决定下面要不要向 Server 报 UILess，必须先算。偏好读取失败时不强制。
    {
        Global::CandidateOverlayDecision decision;
        if (const auto compatibility = FanyUtils::ReadConfiguredGameCompatibility())
        {
            decision.preferencesRead = true;
            decision.enabled = compatibility->overlay;
            decision.overlayProcesses = compatibility->overlay_processes;
            decision.excludedProcesses = compatibility->excluded_processes;
        }
        decision.facts = Global::ReadCandidateOverlayFacts(_IsUiLessMode() != FALSE);
        decision.facts.compatibleProfile = msime::windows::game_profile::enabled();
        Global::ForceOverlayCandidate =
            Global::ShouldForceCandidateOverlay(decision.enabled, decision.facts, Global::current_process_name,
                                                decision.overlayProcesses, decision.excludedProcesses);
        Global::GameOverlayDecision = std::move(decision);
    }
    // 强制叠加时不报 UILess：ClientActivated 的 keycode 为 0，Server 不锁存 UILess，也不抑制显示。
    Global::HostUiLessMode = Global::ShouldReportHostUiLess(_IsUiLessMode() != FALSE, _IsStoreAppMode() != FALSE,
                                                            Global::ForceOverlayCandidate);
    Global::CandidateUiLessMode = false;
    if (Global::ForceOverlayCandidate)
    {
        // 明确告诉 Server 还没有锚点，不发初值 (100,100)。
        Global::Point[0] = 0;
        Global::Point[1] = Global::INVALID_Y;
    }
    // Match Weasel's activation-time recovery: switching to this TIP is an
    // explicit user request, so revive a missing Server immediately. Merely
    // focusing another text box still uses reconnect-only behavior.
    _ipcReconnectTimerArmed = false;
    _WakeServerIfNeeded();
    _focusResetPending = false;
    _activationRequired = false;
    _focusLossDeferPending = false;
    _workerCommitReady.store(false, std::memory_order_release);
    _acknowledgedWorkerFocusToken.store(0, std::memory_order_release);
    _localSessionResetPending.store(false, std::memory_order_release);
    _localResetEditSessionQueued = false;
    _queuedLocalResetToken = 0;
    BindNamedpipeFocusState(this, &_focusResetPending, &_activationRequired, &_expectedWorkerFocusToken,
                            &_localSessionResetPending, &_localSessionResetToken, &_workerCommitReady,
                            &_acknowledgedWorkerFocusToken, &_hToTsfWorkerThreadPipe, &_workerPipeGeneration,
                            &_workerServerCapabilities);

    /*
    std::wstring processName = FanyUtils::GetCurrentProcessName();
    if (Global::VSCodeSeries.find(processName) != Global::VSCodeSeries.end())
    {
        Global::IsVSCodeLike = true;
    }
    */

    if (!_InitThreadMgrEventSink())
    {
        goto ExitError;
    }

    // Register generic window class for message-only window
    {
        WNDCLASSEX wcex = {};
        wcex.cbSize = sizeof(WNDCLASSEX);
        wcex.lpfnWndProc = CMetasequoiaIME_WindowProc;
        wcex.hInstance = Global::dllInstanceHandle;
        wcex.lpszClassName = WORKER_WINDOW_CLASS;
        wcex.cbWndExtra = sizeof(LONG_PTR);
        RegisterClassEx(&wcex);
    }

    _msgWndHandle = CreateWindowEx( //
        0,                          //
        WORKER_WINDOW_CLASS,        //
        WORKER_WINDOW_CLASS,        //
        0, 0, 0, 0, 0,              //
        HWND_MESSAGE,               //
        nullptr,                    //
        Global::dllInstanceHandle,  //
        this);
    if (!_msgWndHandle)
    {
        goto ExitError;
    }
    SetWindowLongPtr(_msgWndHandle, GWLP_USERDATA, (LONG_PTR)this);
    Global::msgWndHandle = _msgWndHandle;
    _StartThemeRegistryWatcher();

    threadFocusResult = _pThreadMgr->IsThreadFocus(&hasThreadFocus);
    // Preserve the historical eager-connect behavior if a host cannot report
    // focus. Otherwise an already-focused activation could remain offline
    // forever because no later focus callback is guaranteed.
    Global::g_connected = SUCCEEDED(threadFocusResult) ? hasThreadFocus != FALSE : true;
    if (Global::g_connected)
    {
        RequireNamedpipeFocusActivation();
    }

    /* 创建 IPC 线程 */
    _ipcStopEvent = CreateEventW(nullptr, TRUE, FALSE, nullptr);
    if (!_ipcStopEvent)
    {
        goto ExitError;
    }
    _shouldStopIpcThread.store(false);
    _pIpcThread = new std::thread(IpcWorkerThread, this);

    if (Global::g_connected)
    {
        PostMessage(_msgWndHandle, WM_ConnectNamedpipe, 0, 0);
    }

    if (SUCCEEDED(_pThreadMgr->GetFocus(&pDocMgrFocus)) && (pDocMgrFocus != nullptr))
    {
        _InitTextEditSink(pDocMgrFocus);
        pDocMgrFocus->Release();
    }

    if (!_InitKeyEventSink())
    {
        goto ExitError;
    }

    if (!_InitActiveLanguageProfileNotifySink())
    {
        goto ExitError;
    }

    if (!_InitThreadFocusSink())
    {
        goto ExitError;
    }

    if (!_InitDisplayAttributeGuidAtom())
    {
        goto ExitError;
    }

    if (!_InitFunctionProviderSink())
    {
        goto ExitError;
    }

    if (!_AddTextProcessorEngine())
    {
        goto ExitError;
    }

    Global::CapsLockEnabled.store(msime::input::caps_lock_enabled_from_key_state(GetKeyState(VK_CAPITAL)),
                                  std::memory_order_relaxed);

    // Apply configured default CN/EN whenever switching back to this IME
    _pCompositionProcessorEngine->InitializeMetasequoiaIMECompartment(pThreadMgr, tfClientId);
    {
        ITfDocumentMgr *document = nullptr;
        if (SUCCEEDED(pThreadMgr->GetFocus(&document)))
        {
            _SyncHostDocumentFocus(document);
            if (document) document->Release();
        }
    }
    _InitBareShiftKeyboardHook();

    // The first connect timer can run before the engine exists. Re-arm after
    // compartment initialization so an already-focused activation always
    // replays both ownership and a complete status snapshot.
    if (Global::g_connected)
    {
        PostMessage(_msgWndHandle, WM_ThreadFocus, 0, 0);
    }

    // TSF lifecycle is published on the epoch-checked Main pipe. The Server
    // uses terminal activation/deactivation to reconcile floating-toolbar
    // visibility and status snapshots to update its displayed mode.

    return S_OK;

ExitError:
    Deactivate();
    return E_FAIL;
}

//+---------------------------------------------------------------------------
//
// ITfTextInputProcessorEx::Deactivate
//
//----------------------------------------------------------------------------

STDAPI CMetasequoiaIME::Deactivate()
{
    _crashCapture.reset();
    // The flush runs on the thread pool under its own loader reference, so it survives this tip going away. It is deliberately not waited for: TSF calls Deactivate the same way for a profile switch as for a closing thread and gives no exit signal to tell them apart, so a wait would stall every ordinary deactivation. A process that exits before the drain finishes loses at most the presses since the last focus-loss flush, capped by the 256-press and 30-second triggers.
    FlushKeyPressStatistics();
    _SyncHostContextFocus(nullptr);
    _UninitBareShiftKeyboardHook();
    Global::HostUiLessMode = false;
    Global::CandidateUiLessMode = false;
    Global::ForceOverlayCandidate = false;
    Global::GameOverlayDecision = {};
    // Send this synchronously before destroying the message window. OnKill can
    // queue the same lifecycle event, but that queued message may never run
    // during a rapid TIP deactivation; the server treats duplicates as idempotent.
    const uint64_t deactivatedFocusToken = _expectedWorkerFocusToken.load(std::memory_order_acquire);
    Global::g_connected = false;
    _workerCommitReady.store(false, std::memory_order_release);
    BeginNamedpipeLocalSessionReset(); // invalidate queued dirty-reset messages
    _localSessionResetPending.store(false, std::memory_order_release);
    _localResetEditSessionQueued = false;
    _queuedLocalResetToken = 0;
    _ClearDeferredKeyDowns();
    MarkNamedpipeFocusLost();
    FlushNamedpipeImeDeactivation(deactivatedFocusToken);
    _ClearPendingIpcRequests();

    // 注销此输入法时，向 server 端发送一个注销的消息
    // 注销不要给消息窗口发送消息，而是直接在这里处理
    // SendIMEDeactivationEventToUIProcessViaNamedPipe();

    // ClientDeactivated closes the Server-side input session and hides the
    // toolbar because the TIP itself is going away. A temporary thread-focus
    // loss uses ClientSuspended instead and deliberately keeps it visible.

    /* 清理 IPC 线程 */
    _shouldStopIpcThread.store(true);
    if (_ipcStopEvent)
    {
        SetEvent(_ipcStopEvent);
    }
    HANDLE workerPipe = _hToTsfWorkerThreadPipe.load();
    if (workerPipe && workerPipe != INVALID_HANDLE_VALUE)
    {
        CancelIoEx(workerPipe, nullptr);
    }
    if (_pIpcThread && _pIpcThread->joinable())
    {
        _pIpcThread->join();
        delete _pIpcThread;
        _pIpcThread = nullptr;
    }
    _hToTsfWorkerThreadPipe.store(nullptr);
    InvalidateNamedpipeWorkerGeneration();
    // The worker no longer has an outstanding OVERLAPPED operation, so the
    // UI thread can now close all three handles safely.
    CloseIpc();
    if (_ipcStopEvent)
    {
        CloseHandle(_ipcStopEvent);
        _ipcStopEvent = nullptr;
    }
    // Stop callbacks from the previously focused top context before tearing
    // down the engine and thread manager. Context stack changes can otherwise
    // re-enter a half-deactivated service.
    _InitTextEditSink(nullptr);
    // 连接已经关了，Server 那边随焦点一起清掉联想；这里只放掉手里的区间和上下文。
    _ForgetPrediction();
    // TODO: 去掉共享内存，只保留命名管道
    // CloseNamedpipe();

    ITfContext *pContext = _pContext;
    if (_pContext)
    {
        pContext->AddRef();
        _EndComposition(_pContext, _pComposition, true);
    }

    if (_pCandidateListUIPresenter)
    {
        delete _pCandidateListUIPresenter;
        _pCandidateListUIPresenter = nullptr;

        _candidateMode = CANDIDATE_NONE;
        _isCandidateWithWildcard = FALSE;
    }

    if (pContext)
    {
        pContext->Release();
    }

    _DrainPendingCandidatePresenterCleanup();

    if (_pCompositionProcessorEngine)
    {
        delete _pCompositionProcessorEngine;
        _pCompositionProcessorEngine = nullptr;
    }
    // 宿主会话跟引擎一起没了，屏障不能再说「这个修订已经套过」：下次激活建的是新会话（PreferenceBarrier::forget_applied）。
    _preferenceBarrier.forget_applied();

    _UninitFunctionProviderSink();

    _UninitThreadFocusSink();

    _UninitActiveLanguageProfileNotifySink();

    _UninitKeyEventSink();

    _UninitThreadMgrEventSink();

    CCompartment CompartmentKeyboardOpen(_pThreadMgr, _tfClientId, GUID_COMPARTMENT_KEYBOARD_OPENCLOSE);
    CompartmentKeyboardOpen._ClearCompartment();

    CCompartment CompartmentDoubleSingleByte(_pThreadMgr, _tfClientId,
                                             Global::MetasequoiaIMEGuidCompartmentDoubleSingleByte);
    CompartmentDoubleSingleByte._ClearCompartment();

    CCompartment CompartmentPunctuation(_pThreadMgr, _tfClientId, Global::MetasequoiaIMEGuidCompartmentPunctuation);
    CompartmentPunctuation._ClearCompartment();

    if (_pThreadMgr != nullptr)
    {
        _pThreadMgr->Release();
        _pThreadMgr = nullptr;
    }

    _tfClientId = TF_CLIENTID_NULL;

    if (_pDocMgrLastFocused)
    {
        _pDocMgrLastFocused->Release();
        _pDocMgrLastFocused = nullptr;
    }

    /* 清理消息窗口 */
    _StopThemeRegistryWatcher();
    if (_msgWndHandle)
    {
        KillTimer(_msgWndHandle, TIMER_CONNECT_ALL_NAMEDPIPE);
        KillTimer(_msgWndHandle, TIMER_CONNECT_TO_TSF_NAMEDPIPE);
        KillTimer(_msgWndHandle, TIMER_REFRESH_LANG_BAR_THEME);
        KillTimer(_msgWndHandle, TIMER_DEFERRED_FOCUS_LOSS);
        KillTimer(_msgWndHandle, TIMER_FOCUS_STATUS_RESEND);
        KillTimer(_msgWndHandle, TIMER_REFRESH_HOST_PREFERENCES);
        _CancelPairedPunctuationCaretMove();
        DestroyWindow(_msgWndHandle);
        if (Global::msgWndHandle == _msgWndHandle)
        {
            Global::msgWndHandle = nullptr;
        }
        _msgWndHandle = nullptr;
    }
    UnregisterClass(WORKER_WINDOW_CLASS, Global::dllInstanceHandle);

    UnbindNamedpipeFocusState(this);
    _focusResetPending = false;
    _activationRequired = false;
    _focusLossDeferPending = false;

    return S_OK;
}

//+---------------------------------------------------------------------------
//
// IpcWorkerThread
// 从 Server 端接收消息
//
//----------------------------------------------------------------------------
void CMetasequoiaIME::IpcWorkerThread(CMetasequoiaIME *pIME)
{
    FanyImeCandidateContinuationPipe::Assembler continuation;
    msime::windows::HostOnlineAssembler online;
    UINT continuationPipeGeneration = 0;
    const auto notifyDisconnected = [pIME, &continuation, &online](HANDLE disconnectedPipe, UINT disconnectedGeneration) {
        continuation.reset();
        online.reset();
        if (disconnectedGeneration == 0 ||
            pIME->_workerPipeGeneration.load(std::memory_order_acquire) != disconnectedGeneration)
        {
            return;
        }
        // Close the first-key window immediately on the reader thread.  The UI
        // message may be delayed, fail to post, or race a replacement handle.
        pIME->_workerCommitReady.store(false, std::memory_order_release);
        pIME->_acknowledgedWorkerFocusToken.store(0, std::memory_order_release);
        pIME->_ResetVoiceCompositionAssemble();
        HANDLE expected = disconnectedPipe;
        if (pIME->_hToTsfWorkerThreadPipe.compare_exchange_strong(expected, nullptr))
        {
            const HWND ownerWindow = pIME->_msgWndHandle;
            if (ownerWindow && IsWindow(ownerWindow))
            {
                PostMessage(ownerWindow, WM_IpcWorkerDisconnected, reinterpret_cast<WPARAM>(disconnectedPipe),
                            static_cast<LPARAM>(disconnectedGeneration));
            }
        }
    };

    while (!pIME->_shouldStopIpcThread.load())
    {
        HANDLE workerPipe = pIME->_hToTsfWorkerThreadPipe.load(std::memory_order_acquire);
        const UINT workerGeneration = pIME->_workerPipeGeneration.load(std::memory_order_acquire);
        if (!workerPipe || workerPipe == INVALID_HANDLE_VALUE)
        {
            if (pIME->_ipcStopEvent && WaitForSingleObject(pIME->_ipcStopEvent, 50) == WAIT_OBJECT_0)
            {
                return;
            }
            continue;
        }

        DWORD bytesRead = 0;
        FanyImeNamedpipeDataToTsfWorkerThread buf = {};
        OVERLAPPED overlapped = {};
        overlapped.hEvent = CreateEventW(nullptr, TRUE, FALSE, nullptr);
        if (!overlapped.hEvent)
        {
            notifyDisconnected(workerPipe, workerGeneration);
            continue;
        }

        BOOL readResult = ReadFile(workerPipe, &buf, sizeof(buf), &bytesRead, &overlapped);
        if (!readResult && GetLastError() == ERROR_IO_PENDING)
        {
            HANDLE waitHandles[] = {pIME->_ipcStopEvent, overlapped.hEvent};
            const DWORD waitResult = WaitForMultipleObjects(2, waitHandles, FALSE, INFINITE);
            if (waitResult == WAIT_OBJECT_0)
            {
                CancelIoEx(workerPipe, &overlapped);
                GetOverlappedResult(workerPipe, &overlapped, &bytesRead, TRUE);
                CloseHandle(overlapped.hEvent);
                return;
            }
            if (waitResult == WAIT_OBJECT_0 + 1)
            {
                readResult = GetOverlappedResult(workerPipe, &overlapped, &bytesRead, FALSE);
            }
            else
            {
                // WAIT_FAILED and every unexpected result must drain the
                // pending operation before this stack OVERLAPPED is destroyed.
                CancelIoEx(workerPipe, &overlapped);
                GetOverlappedResult(workerPipe, &overlapped, &bytesRead, TRUE);
                readResult = FALSE;
            }
        }
        CloseHandle(overlapped.hEvent);

        // Transport errors tear down the pipe. Unknown future opcodes and
        // soft-invalid config payloads are ignored so protocol additions cannot
        // freeze every host process that loads this TIP.
        if (!readResult || bytesRead != sizeof(buf))
        {
            if (pIME->_shouldStopIpcThread.load())
            {
                return;
            }
            notifyDisconnected(workerPipe, workerGeneration);
            continue;
        }
        if (pIME->_workerPipeGeneration.load(std::memory_order_acquire) != workerGeneration)
        {
            continuation.reset();
            online.reset();
            continue;
        }
        if (continuationPipeGeneration != workerGeneration)
        {
            continuation.reset();
            online.reset();
            continuationPipeGeneration = workerGeneration;
        }
        if (buf.msg_type == FanyImeWorkerReplyType::HostOnlineCandidates)
        {
            if (continuation.active())
                pIME->_PostCandidateContinuationFailure(continuation.focus(), continuation.epoch());
            continuation.reset();
            const auto focus = pIME->_expectedWorkerFocusToken.load(std::memory_order_acquire);
            if (!pIME->_workerCommitReady.load(std::memory_order_acquire) || !focus ||
                pIME->_acknowledgedWorkerFocusToken.load(std::memory_order_acquire) != focus ||
                pIME->_localSessionResetPending.load(std::memory_order_acquire))
            {
                online.reset();
                continue;
            }
            const auto epoch = pIME->_CaptureCompositionEpoch();
            if (auto completed = online.accept(buf.data, std::size(buf.data), focus, epoch))
            {
                const std::wstring payload(completed->text.begin(), completed->text.end());
                if (!pIME->_PostServerTextDelivery(WM_HostOnlineCandidates, payload.c_str(), completed->focus, completed->epoch))
                    pIME->_PostCandidateContinuationFailure(completed->focus, completed->epoch);
            }
            else if (const auto owner = online.failed_owner())
                pIME->_PostCandidateContinuationFailure(owner->focus, owner->epoch);
            continue;
        }
        if (online.active()) pIME->_PostCandidateContinuationFailure(online.focus(), online.epoch());
        online.reset();
        if (buf.msg_type == FanyImeWorkerReplyType::CandidateContinuation)
        {
            const auto focus = pIME->_expectedWorkerFocusToken.load(std::memory_order_acquire);
            if (!pIME->_workerCommitReady.load(std::memory_order_acquire) || !focus ||
                pIME->_acknowledgedWorkerFocusToken.load(std::memory_order_acquire) != focus ||
                pIME->_localSessionResetPending.load(std::memory_order_acquire))
            {
                continuation.reset();
                continue;
            }
            const auto epoch = pIME->_CaptureCompositionEpoch();
            if (auto completed = continuation.accept(buf.data, std::size(buf.data), focus, epoch))
            {
                const std::wstring payload(completed->text.begin(), completed->text.end());
                if (!pIME->_PostServerTextDelivery(WM_CandidateContinuation, payload.c_str(),
                                                  completed->focus, completed->epoch))
                    pIME->_PostCandidateContinuationFailure(completed->focus, completed->epoch);
            }
            else if (const auto owner = continuation.failed_owner())
            {
                pIME->_PostCandidateContinuationFailure(owner->focus, owner->epoch);
            }
            continue;
        }
        if (continuation.active())
            pIME->_PostCandidateContinuationFailure(continuation.focus(), continuation.epoch());
        continuation.reset();
        const auto cursorReply = msime::tsf::DecodeWorkerCursorReply(buf.msg_type, buf.data, std::size(buf.data),
            (pIME->_workerServerCapabilities.load(std::memory_order_acquire) & FanyImeProtocol::QuickPhraseCursor) != 0);
        if (!cursorReply || pIME->_workerPipeGeneration.load(std::memory_order_acquire) != workerGeneration) continue;
        const auto cursorSuffix = cursorReply->suffixUnits;
        buf.msg_type = cursorReply->messageType;
        if (buf.msg_type > Global::DataToTsfWorkerThreadMsgType::MaxKnown)
        {
            continue;
        }
        if (buf.msg_type == FanyImeWorkerReplyType::CancelKeyboardComposition)
        {
            if (const auto token = FanyImeKeyboardCompositionPipe::ParseCancel(buf))
                pIME->_PostWorkerCompartmentSwitch(buf.msg_type, *token);
            continue;
        }

        bool validFrame = true;
        if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CommitCurCandidate ||
            buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CommitCandidateAndContinue ||
            buf.msg_type == Global::DataToTsfWorkerThreadMsgType::InsertText ||
            buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CancelVoiceComposition ||
            buf.msg_type == FanyImeWorkerReplyType::UiLessCandidatesChanged)
        {
            bool hasTerminator = false;
            for (const wchar_t ch : buf.data)
            {
                if (ch == L'\0')
                {
                    hasTerminator = true;
                    break;
                }
            }
            validFrame = hasTerminator;
        }
        if (validFrame && buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PagingCommaPeriodChanged)
        {
            // Accepted forms: "0", "1", "0|raw", "1|pinyin", "0|empty".
            bool hasTerminator = false;
            for (const wchar_t ch : buf.data)
            {
                if (ch == L'\0')
                {
                    hasTerminator = true;
                    break;
                }
            }
            const bool pagingOk = buf.data[0] == L'0' || buf.data[0] == L'1';
            if (!hasTerminator || !pagingOk)
            {
                validFrame = false;
            }
            else if (buf.data[1] == L'\0')
            {
                // Paging flag without a preedit style.
            }
            else if (buf.data[1] == L'|')
            {
                validFrame = GlobalSettings::isKnownTsfPreeditStyleWide(buf.data + 2);
            }
            else
            {
                validFrame = false;
            }
        }
        if (validFrame &&
            (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::SmartPunctuationChanged ||
             buf.msg_type == Global::DataToTsfWorkerThreadMsgType::SmartPunctuationRepeatToChineseChanged ||
             buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PairedPunctuationChanged ||
             buf.msg_type == Global::DataToTsfWorkerThreadMsgType::MicrosoftShuangpinChanged ||
             buf.msg_type == Global::DataToTsfWorkerThreadMsgType::SecondThirdCandidateChanged ||
             buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CapsLockChanged ||
             buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CapsLockAsciiPunctuationChanged ||
             buf.msg_type == Global::DataToTsfWorkerThreadMsgType::TsfDiagnosticLogChanged ||
             buf.msg_type == Global::DataToTsfWorkerThreadMsgType::DedicatedEnglishChanged))
        {
            bool hasTerminator = false;
            for (const wchar_t ch : buf.data)
            {
                if (ch == L'\0')
                {
                    hasTerminator = true;
                    break;
                }
            }
            validFrame = hasTerminator && (buf.data[0] == L'0' || buf.data[0] == L'1') && buf.data[1] == L'\0';
        }
        // The mode code is not a boolean: Korean and the schemes after it send '2' and up, which the boolean check above would drop and leave the previous mode keyed.
        if (validFrame && buf.msg_type == FanyImeWorkerReplyType::PreferenceTransition)
            validFrame = FanyImePreferencePipe::parse(buf).has_value();
        if (validFrame && buf.msg_type == Global::DataToTsfWorkerThreadMsgType::InputModeChanged)
        {
            validFrame = msime::windows::scheme::is_input_mode_payload(buf.data, std::size(buf.data));
        }
        if (validFrame && buf.msg_type == Global::DataToTsfWorkerThreadMsgType::WubiCandidateSelectionChanged)
        {
            validFrame = buf.data[3] == L'\0' && (buf.data[0] == L'0' || buf.data[0] == L'1') &&
                msime::windows::wubi_candidate_punctuation(buf.data[1]) &&
                msime::windows::wubi_candidate_punctuation(buf.data[2]) && buf.data[1] != buf.data[2];
        }
        if (validFrame && buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PunctuationMarksChanged)
        {
            // "q<0|1>b<0|1>"，后面紧跟结束符。
            validFrame = buf.data[0] == L'q' && (buf.data[1] == L'0' || buf.data[1] == L'1') && buf.data[2] == L'b' &&
                         (buf.data[3] == L'0' || buf.data[3] == L'1') && buf.data[4] == L'\0';
        }
        if (validFrame && buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PreserveEnglishPunctuationChanged)
        {
            std::uint32_t preserved = 0;
            validFrame = msime::windows::parse_preserved_english(buf.data, std::size(buf.data), preserved);
        }
        if (validFrame && buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PunctuationLockChanged)
        {
            bool hasTerminator = false;
            for (const wchar_t ch : buf.data)
            {
                if (ch == L'\0')
                {
                    hasTerminator = true;
                    break;
                }
            }
            const bool validLock = buf.data[0] == L'0' || buf.data[0] == L'1' || buf.data[0] == L'2';
            const bool directPolicyPayload = buf.data[1] == L'|' && buf.data[2] == L's' &&
                                             (buf.data[3] == L'0' || buf.data[3] == L'1') &&
                                             buf.data[4] == L'd' &&
                                             (buf.data[5] == L'0' || buf.data[5] == L'1') &&
                                             buf.data[6] == L'l' &&
                                             (buf.data[7] == L'0' || buf.data[7] == L'1') &&
                                             buf.data[8] == L'\0';
            validFrame = hasTerminator && validLock && directPolicyPayload;
        }
        if (validFrame && (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::UpdateVoiceComposition ||
                           buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CommitVoiceComposition))
        {
            validFrame = FanyImeVoiceCompositionPipe::ParseFrame(buf.data).valid;
        }
        if (validFrame && buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PipeReady)
        {
            // The registration ACK is normally consumed before this handle is
            // published. Ignore a defensive duplicate only when well formed.
            validFrame = buf.data[0] == L'\0';
        }
        uint64_t focusToken = 0;
        if (validFrame && buf.msg_type == Global::DataToTsfWorkerThreadMsgType::FocusSessionReady)
        {
            bool hasTerminator = false;
            for (const wchar_t ch : buf.data)
            {
                if (ch == L'\0')
                {
                    hasTerminator = true;
                    break;
                }
            }
            wchar_t *end = nullptr;
            if (hasTerminator && buf.data[0] != L'\0')
            {
                focusToken = _wcstoui64(buf.data, &end, 10);
            }
            // Token 0 parses but can never satisfy the nonzero focus barrier below. Treat it as a harmless stale frame instead of tearing down the healthy worker pipe.
            validFrame = hasTerminator && buf.data[0] != L'\0' && end && *end == L'\0';
        }

        if (!validFrame)
        {
            if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::UpdateVoiceComposition ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CommitVoiceComposition ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CancelVoiceComposition)
            {
                pIME->_ResetVoiceCompositionAssemble();
            }
            // Soft config/control frames: drop without killing the worker pipe.
            if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PagingCommaPeriodChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::SmartPunctuationChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::SmartPunctuationRepeatToChineseChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PairedPunctuationChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::MicrosoftShuangpinChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::SecondThirdCandidateChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::InputModeChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CapsLockChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CapsLockAsciiPunctuationChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::TsfDiagnosticLogChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::DedicatedEnglishChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PunctuationLockChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PunctuationMarksChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PreserveEnglishPunctuationChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::WubiCandidateSelectionChanged ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PipeReady ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::FocusSessionReady ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::UpdateVoiceComposition ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CommitVoiceComposition ||
                buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CancelVoiceComposition)
            {
                continue;
            }
            if (pIME->_shouldStopIpcThread.load())
            {
                return;
            }
            notifyDisconnected(workerPipe, workerGeneration);
            continue;
        }

        const bool isVoiceSnapshot = buf.msg_type == Global::DataToTsfWorkerThreadMsgType::UpdateVoiceComposition ||
                                     buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CommitVoiceComposition;
        if (!isVoiceSnapshot)
        {
            pIME->_ResetVoiceCompositionAssemble();
        }

        if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::FocusSessionReady)
        {
            const uint64_t expectedToken = pIME->_expectedWorkerFocusToken.load(std::memory_order_acquire);
            if (expectedToken != 0 && focusToken == expectedToken)
            {
                pIME->_acknowledgedWorkerFocusToken.store(focusToken, std::memory_order_release);
                pIME->_workerCommitReady.store(true, std::memory_order_release);
            }
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CommitCurCandidate)
        {
            if (pIME->_workerCommitReady.load(std::memory_order_acquire))
            {
                pIME->_PostServerCandidateCommit(buf.data, cursorSuffix);
            }
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CommitCandidateAndContinue)
        {
            if (pIME->_workerCommitReady.load(std::memory_order_acquire))
            {
                pIME->_PostServerCandidateCommitAndContinue(buf.data, cursorSuffix);
            }
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::InsertText)
        {
            if (pIME->_workerCommitReady.load(std::memory_order_acquire))
            {
                pIME->_PostServerInsertText(buf.data);
            }
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::UpdateVoiceComposition ||
                 buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CommitVoiceComposition)
        {
            pIME->_AssembleVoiceCompositionFrame(buf);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CancelVoiceComposition)
        {
            if (pIME->_workerCommitReady.load(std::memory_order_acquire))
            {
                pIME->_PostServerTextDelivery(WM_CancelVoiceComposition, L"");
            }
        }
        else if (buf.msg_type >= Global::DataToTsfWorkerThreadMsgType::SwitchToEnglish &&
                 buf.msg_type <= Global::DataToTsfWorkerThreadMsgType::SwitchToHalfwidth)
        {
            const uint64_t focusToken = pIME->_expectedWorkerFocusToken.load(std::memory_order_acquire);
            pIME->_PostWorkerCompartmentSwitch(buf.msg_type, focusToken);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PagingCommaPeriodChanged)
        {
            const bool enabled = buf.data[0] == L'1';
            Global::PagingCommaPeriodEnabled.store(enabled, std::memory_order_relaxed);
            if (buf.data[1] == L'|')
            {
                GlobalSettings::setTsfPreeditStyleFromWide(buf.data + 2);
            }
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::SmartPunctuationChanged)
        {
            Global::SmartPunctuationEnabled.store(buf.data[0] == L'1', std::memory_order_relaxed);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::SmartPunctuationRepeatToChineseChanged)
        {
            Global::SmartPunctuationRepeatToChineseEnabled.store(buf.data[0] == L'1', std::memory_order_relaxed);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PairedPunctuationChanged)
        {
            Global::PairedPunctuationEnabled.store(buf.data[0] == L'1', std::memory_order_relaxed);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::MicrosoftShuangpinChanged)
        {
            Global::MicrosoftShuangpinEnabled.store(buf.data[0] == L'1', std::memory_order_relaxed);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::SecondThirdCandidateChanged)
        {
            Global::SecondThirdCandidateEnabled.store(buf.data[0] == L'1', std::memory_order_relaxed);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::WubiCandidateSelectionChanged)
        {
            Global::WubiCandidateKeys.store(msime::windows::parse_wubi_candidate_keys(buf.data, std::size(buf.data)),
                                           std::memory_order_relaxed);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PunctuationMarksChanged)
        {
            // 上面已校验为 "q<0|1>b<0|1>"。
            Global::CornerQuotes.store(buf.data[1] == L'1', std::memory_order_relaxed);
            Global::HollowBrackets.store(buf.data[3] == L'1', std::memory_order_relaxed);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PreserveEnglishPunctuationChanged)
        {
            // 上面已校验为 "p" 加契约里的键。
            std::uint32_t preserved = 0;
            msime::windows::parse_preserved_english(buf.data, std::size(buf.data), preserved);
            Global::PreservedEnglishPunctuation.store(preserved, std::memory_order_relaxed);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CapsLockAsciiPunctuationChanged)
        {
            Global::CapsLockAsciiPunctuationEnabled.store(buf.data[0] == L'1', std::memory_order_relaxed);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::LocalModeTriggersChanged)
        {
            const auto triggers = Global::ParseLocalModeTriggers(buf.data, std::size(buf.data));
            Global::ExpressionModeEnabled.store(triggers.expression, std::memory_order_relaxed);
            Global::CommandModeEnabled.store(triggers.command, std::memory_order_relaxed);
            Global::MentionModeEnabled.store(triggers.mention, std::memory_order_relaxed);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::DedicatedEnglishChanged)
        {
            Global::DedicatedEnglish.server(buf.data[0] == L'1');
        }
        else if (buf.msg_type == FanyImeWorkerReplyType::PreferenceTransition)
        {
            const auto transition = FanyImePreferencePipe::parse(buf);
            if (transition) {
                std::lock_guard<std::mutex> lock(pIME->_pendingCommitCandidateMutex);
                // 广播只保留最新修订；请求回执必须保留完整身份，不在 worker 改动引擎。
                auto &pending = pIME->_preferenceTransitions;
                if (transition->request == 0 && !pending.empty() && pending.back().request == 0) {
                    if (transition->revision >= pending.back().revision) pending.back() = *transition;
                } else if (pending.size() < 64) pending.push_back(*transition);
                else {
                    pIME->_workerCommitReady.store(false, std::memory_order_release);
                }
                pIME->_preferenceNotificationPending.store(true, std::memory_order_release);
            }
            if (!PostMessage(pIME->_msgWndHandle, WM_ApplyPreferenceTransition, 0, 0)) {
                // 窗口消息暂满时保留邮箱，既有偏好定时器仍会消费；不传裸指针。
                msime::tsf::invalidate_host_configuration();
            }
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::InputModeChanged)
        {
            msime::tsf::invalidate_host_configuration();
            Global::InputModeScheme.store(
                msime::windows::scheme::mode_scheme(msime::windows::scheme::input_mode_from_code(buf.data[0])),
                std::memory_order_relaxed);
            Global::InputModeIndicator.store(msime::windows::scheme::input_mode_code(
                                                 msime::windows::scheme::input_mode_from_code(buf.data[0])),
                                             std::memory_order_relaxed);
            const HWND ownerWindow = pIME->_msgWndHandle;
            if (ownerWindow && IsWindow(ownerWindow))
            {
                PostMessage(ownerWindow, WM_RefreshLanguageBarTheme, 0, 0);
            }
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::TsfDiagnosticLogChanged)
        {
            Global::TsfDiagnosticLogEnabled.store(buf.data[0] == L'1', std::memory_order_relaxed);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::PunctuationLockChanged)
        {
            int lock = Global::PunctuationLock::Follow;
            if (buf.data[0] == L'1')
            {
                lock = Global::PunctuationLock::AlwaysChinese;
            }
            else if (buf.data[0] == L'2')
            {
                lock = Global::PunctuationLock::AlwaysEnglish;
            }
            Global::PunctuationLockMode.store(lock, std::memory_order_relaxed);
            // The frame was validated above as "<lock>|s<0|1>d<0|1>l<0|1>".
            Global::SmartPunctuationSpaceConvertEnabled.store(buf.data[3] == L'1', std::memory_order_relaxed);
            Global::SmartPunctuationDirectDigitEnabled.store(buf.data[5] == L'1', std::memory_order_relaxed);
            Global::SmartPunctuationDirectLetterEnabled.store(buf.data[7] == L'1', std::memory_order_relaxed);
            const HWND ownerWindow = pIME->_msgWndHandle;
            if (ownerWindow && IsWindow(ownerWindow))
            {
                PostMessage(ownerWindow, WM_ApplyPunctuationLock, 0, 0);
            }
        }
        else if (buf.msg_type == FanyImeWorkerReplyType::UiLessCandidatesChanged)
        {
            pIME->_PostServerTextDelivery(WM_ApplyUiLessCandidates, buf.data);
        }
        else if (buf.msg_type == Global::DataToTsfWorkerThreadMsgType::CapsLockChanged)
        {
            Global::CapsLockEnabled.store(buf.data[0] == L'1', std::memory_order_relaxed);
            const HWND ownerWindow = pIME->_msgWndHandle;
            if (ownerWindow && IsWindow(ownerWindow))
            {
                PostMessage(ownerWindow, WM_RefreshLanguageBarTheme, 1, 0);
            }
        }
    }
}

//+---------------------------------------------------------------------------
//
// Theme registry watcher / language bar icon refresh
//
//----------------------------------------------------------------------------

void CMetasequoiaIME::_RefreshLanguageBarThemeIcons()
{
    CCompositionProcessorEngine *pEngine = GetCompositionProcessorEngine();
    if (pEngine)
    {
        if (auto *host = pEngine->GetHostEngineAdapter(); host && host->valid())
        {
            std::string ignored, error;
            (void)host->caps_lock(Global::CapsLockEnabled.load(std::memory_order_relaxed), &ignored, &error);
        }
        pEngine->RefreshLanguageBarIcons();
    }
}

void CMetasequoiaIME::_RequestLanguageBarCapsIconRefresh()
{
    if (_msgWndHandle && IsWindow(_msgWndHandle))
    {
        PostMessage(_msgWndHandle, WM_RefreshLanguageBarTheme, 1, 0);
    }
}

void CMetasequoiaIME::_StartThemeRegistryWatcher()
{
    if (_pThemeWatcherThread)
    {
        return;
    }

    if (RegOpenKeyExW(HKEY_CURRENT_USER, L"Software\\Microsoft\\Windows\\CurrentVersion\\Themes\\Personalize", 0,
                      KEY_NOTIFY, &_themeRegKey) != ERROR_SUCCESS)
    {
        return;
    }

    _themeRegEvent = CreateEventW(nullptr, TRUE, FALSE, nullptr);
    if (!_themeRegEvent)
    {
        RegCloseKey(_themeRegKey);
        _themeRegKey = nullptr;
        return;
    }

    if (RegNotifyChangeKeyValue(_themeRegKey, FALSE, REG_NOTIFY_CHANGE_LAST_SET, _themeRegEvent, TRUE) != ERROR_SUCCESS)
    {
        CloseHandle(_themeRegEvent);
        _themeRegEvent = nullptr;
        RegCloseKey(_themeRegKey);
        _themeRegKey = nullptr;
        return;
    }

    _stopThemeWatcher.store(false);
    _pThemeWatcherThread = new (std::nothrow) std::thread([this]() {
        while (!_stopThemeWatcher.load(std::memory_order_acquire))
        {
            const DWORD wait = WaitForSingleObject(_themeRegEvent, INFINITE);
            if (_stopThemeWatcher.load(std::memory_order_acquire))
            {
                break;
            }
            if (wait != WAIT_OBJECT_0)
            {
                continue;
            }
            if (_stopThemeWatcher.load(std::memory_order_acquire))
            {
                break;
            }

            ResetEvent(_themeRegEvent);
            RegNotifyChangeKeyValue(_themeRegKey, FALSE, REG_NOTIFY_CHANGE_LAST_SET, _themeRegEvent, TRUE);

            const HWND ownerWindow = _msgWndHandle;
            if (ownerWindow && IsWindow(ownerWindow))
            {
                PostMessage(ownerWindow, WM_RefreshLanguageBarTheme, 0, 0);
            }
        }
    });

    if (!_pThemeWatcherThread)
    {
        CloseHandle(_themeRegEvent);
        _themeRegEvent = nullptr;
        RegCloseKey(_themeRegKey);
        _themeRegKey = nullptr;
    }
}

void CMetasequoiaIME::_StopThemeRegistryWatcher()
{
    _stopThemeWatcher.store(true, std::memory_order_release);
    if (_themeRegEvent)
    {
        SetEvent(_themeRegEvent);
    }

    if (_pThemeWatcherThread)
    {
        if (_pThemeWatcherThread->joinable())
        {
            _pThemeWatcherThread->join();
        }
        delete _pThemeWatcherThread;
        _pThemeWatcherThread = nullptr;
    }

    if (_themeRegEvent)
    {
        CloseHandle(_themeRegEvent);
        _themeRegEvent = nullptr;
    }

    if (_themeRegKey)
    {
        RegCloseKey(_themeRegKey);
        _themeRegKey = nullptr;
    }

    _stopThemeWatcher.store(false, std::memory_order_release);
}

//+---------------------------------------------------------------------------
//
// _WakeServerIfNeeded
//
//----------------------------------------------------------------------------
void CMetasequoiaIME::_WakeServerIfNeeded()
{
    if (_IsSecureMode() || _IsComLess() || IsServerAlreadyRunning())
        return;
    if (!RequestServerLaunch())
        return;

    _ipcConsecutiveFailures = 0;
    if (Global::g_connected && _msgWndHandle && IsWindow(_msgWndHandle))
    {
        _ipcReconnectDelayMs = SERVER_LAUNCH_RECONNECT_DELAY_MS;
        SetTimer(_msgWndHandle, TIMER_CONNECT_ALL_NAMEDPIPE, _ipcReconnectDelayMs, nullptr);
    }
}

//+---------------------------------------------------------------------------
//
// _NoteKeyEventIpcFailure
//
//----------------------------------------------------------------------------
void CMetasequoiaIME::_NoteKeyEventIpcFailure()
{
    // Only a real keystroke counts as evidence that the user wants the Server
    // back. The background reconnect timer must never revive it on its own,
    // otherwise merely focusing a text box resurrects a deliberately killed
    // Server.
    if (++_ipcConsecutiveFailures < IPC_FAILURES_BEFORE_SERVER_LAUNCH)
    {
        return;
    }

    _ipcConsecutiveFailures = 0;
    if (IsServerAlreadyRunning())
    {
        // A live Server that has merely lost its focus session is recovered by
        // the ordinary reconnect timer. Do not disturb that schedule.
        return;
    }
    if (_IsSecureMode() || _IsComLess() || !RequestServerLaunch())
    {
        return;
    }
    if (Global::g_connected && _msgWndHandle && IsWindow(_msgWndHandle))
    {
        _ipcReconnectDelayMs = SERVER_LAUNCH_RECONNECT_DELAY_MS;
        SetTimer(_msgWndHandle, TIMER_CONNECT_ALL_NAMEDPIPE, _ipcReconnectDelayMs, nullptr);
    }
}

//+---------------------------------------------------------------------------
//
// CMetasequoiaIME_WindowProc
//
//----------------------------------------------------------------------------
bool CMetasequoiaIME::_ApplyHostPreferences(
    const std::shared_ptr<const msime::tsf::HostConfiguration> &configuration)
{
    auto *engine = GetCompositionProcessorEngine();
    if (!configuration || configuration->revision < _preferenceBarrier.applied() ||
        configuration->preferenceSnapshot.empty() || !engine || !engine->GetHostEngineAdapter() ||
        !engine->GetHostEngineAdapter()->valid()) return false;
    auto *host = engine->GetHostEngineAdapter();
    const auto hostScheme = [host]() -> int {
        std::string raw, error;
        msime::tsf::EngineResult result;
        return host->view(&raw, &error) &&
                       msime::tsf::EngineSessionAdapter::parse_result(raw, &result, &error)
                   ? static_cast<int>(result.view.scheme) : -1;
    };
    // 切换会结束音节型方案；保留原偏好定时器通过 edit session 上屏的路径。
    const int composingScheme = _IsComposing() && _pContext ? hostScheme() : -1;
    std::string ignored, error;
    if (!host->update_preferences(configuration->preferenceSnapshot, &ignored, &error)) return false;
    if (msime::windows::scheme::CommitsOnBlur(composingScheme) && hostScheme() != composingScheme &&
        _IsComposing() && _pContext) {
        _KEYSTROKE_STATE keyState = {};
        keyState.Category = CATEGORY_COMPOSING;
        keyState.Function = FUNCTION_COMMIT_SYLLABLE;
        (void)_InvokeKeyHandler(_pContext, 0, L'\0', 0, keyState, FANY_IME_NO_REQUEST_ID);
    }
    return true;
}

void CMetasequoiaIME::_PollPreferenceTransition()
{
    std::deque<FanyImePreferencePipe::Transition> pending;
    {
        std::lock_guard<std::mutex> lock(_pendingCommitCandidateMutex);
        pending.swap(_preferenceTransitions);
        _preferenceNotificationPending.store(false, std::memory_order_release);
    }
    if (!SupportsOrderedPreferences()) {
        if (_preferenceBarrier.active()) {
            _preferenceBarrier.reset();
            KillTimer(_msgWndHandle, TIMER_PREFERENCE_TRANSITION);
            _preferenceTransitionStarted = 0;
            _ScheduleDeferredKeyDownDrain();
        }
        return;
    }
    for (const auto &transition : pending) {
        const bool wasActive = _preferenceBarrier.active();
        if (_preferenceBarrier.receive(transition, _expectedWorkerFocusToken.load(std::memory_order_acquire)) &&
            _preferenceBarrier.active() && !wasActive) _preferenceTransitionStarted = GetTickCount64();
    }
    if (!_preferenceBarrier.active()) {
        if (!pending.empty()) _ScheduleDeferredKeyDownDrain();
        return;
    }
    if (_preferenceTransitionStarted == 0) _preferenceTransitionStarted = GetTickCount64();
    if (GetTickCount64() - _preferenceTransitionStarted >= 2000) {
        // 放弃这一次有序切换，而不是留着屏障等下一次轮询。屏障不清、计时不归零时，
        // `WM_ApplyPreferenceTransition` 和 500ms 的偏好刷新每来一次都仍然判定「已经超时」，
        // 于是每来一次就 MarkNamedpipeSessionDirty 一次：新激活令牌、关掉反向下行管道、
        // 重连，而重连中的会话又让这次应用配置继续失败——超时和重连互为因果，停不下来。
        // 会话稳定的下一次通知还会重新开始一次屏障，不需要靠反复重连去救。
        KillTimer(_msgWndHandle, TIMER_PREFERENCE_TRANSITION);
        _preferenceBarrier.reset();
        _preferenceTransitionStarted = 0;
        MarkNamedpipeSessionDirtyForOwner(this);
        _ScheduleDeferredKeyDownDrain();
        return;
    }
    SetTimer(_msgWndHandle, TIMER_PREFERENCE_TRANSITION, 10, nullptr);
    if (_preferenceBarrier.awaiting_reply() || _wubiCommitOwner.active() || _hasDeferredKeyInFlight) return;
    const auto configuration = msime::tsf::cached_host_configuration();
    auto *engine = GetCompositionProcessorEngine();
    if (!configuration || configuration->revision < _preferenceBarrier.target() ||
        configuration->preferenceSnapshot.empty() || !engine || !engine->GetHostEngineAdapter() ||
        !engine->GetHostEngineAdapter()->valid()) {
        // 没有可应用的对象：配置还没读进来，或者这次焦点还没把引擎会话建起来。留着屏障只会
        // 把 10ms 轮询一直拖到两秒后判超时，而且在 500ms 的偏好刷新里 `active()` 一挡，
        // 宿主会话重建和按键补发都进不来。放弃这一次有序切换，下一次通知重新开始。
        KillTimer(_msgWndHandle, TIMER_PREFERENCE_TRANSITION);
        _preferenceBarrier.reset();
        _preferenceTransitionStarted = 0;
        msime::tsf::invalidate_host_configuration();
        _ScheduleDeferredKeyDownDrain();
        return;
    }
    const auto focusGeneration = _deferredKeyFocusGeneration;
    if (!_ApplyHostPreferences(configuration)) {
        msime::tsf::invalidate_host_configuration();
        return;
    }
    if (focusGeneration != _deferredKeyFocusGeneration || !_preferenceBarrier.complete(configuration->revision)) return;
    // 模式必须从刚应用的同一份快照计算，不能再读一次可能已更新的全局缓存。
    const auto &preferences = configuration->preferences;
    const auto mode = msime::windows::scheme::input_mode(msime::windows::scheme::effective_scheme(
        preferences.value("scheme", std::string("quanpin")),
        preferences.value("last_chinese_scheme", std::string("quanpin")), configuration->dictionaries));
    Global::InputModeScheme.store(msime::windows::scheme::mode_scheme(mode), std::memory_order_relaxed);
    Global::InputModeIndicator.store(msime::windows::scheme::input_mode_code(mode), std::memory_order_relaxed);
    KillTimer(_msgWndHandle, TIMER_PREFERENCE_TRANSITION);
    _preferenceTransitionStarted = 0;
    PostMessage(_msgWndHandle, WM_RefreshLanguageBarTheme, 0, 0);
    _ScheduleDeferredKeyDownDrain();
}

LRESULT CALLBACK CMetasequoiaIME_WindowProc(HWND hWnd, UINT message, WPARAM wParam, LPARAM lParam)
{
    CMetasequoiaIME *pIME = (CMetasequoiaIME *)GetWindowLongPtr(hWnd, GWLP_USERDATA);
    if (!pIME)
    {
        return DefWindowProc(hWnd, message, wParam, lParam);
    }

    switch (message)
    {
    case WM_COPYDATA: {
        const auto *data = reinterpret_cast<const COPYDATASTRUCT *>(lParam);
        if (!data || data->dwData != msime::panel_key::CopyDataId ||
            data->cbData != sizeof(msime::panel_key::Request) || !data->lpData)
            return FALSE;
        // 系统封送内存只在消息处理期间有效，先复制且不回写。
        msime::panel_key::Request request;
        memcpy(&request, data->lpData, sizeof(request));
        return pIME->_HandleGroupedPanelKey(request) ? TRUE : FALSE;
    }
    case WM_CancelKeyboardComposition: {
        CMetasequoiaIME::WorkerCompartmentSwitch request;
        if (pIME->_TakeWorkerCompartmentSwitch(static_cast<UINT>(wParam), request) &&
            request.messageType == FanyImeWorkerReplyType::CancelKeyboardComposition)
            pIME->_RequestKeyboardCancellation(request.focusToken, request.compositionEpoch);
        break;
    }
    case WM_BareShiftRelease:
        pIME->_HandleHookedBareShiftRelease(static_cast<UINT>(wParam), LOWORD(lParam), HIWORD(lParam));
        return 0;

    case WM_CheckGlobalCompartment: {
        CMetasequoiaIME::WorkerCompartmentSwitch request;
        if (!pIME->_TakeWorkerCompartmentSwitch(static_cast<UINT>(wParam), request))
        {
            break;
        }
        if (!pIME->_IsFocusSessionCurrent(request.focusToken))
        {
            // The Server already moved the toolbar to the value it asked for,
            // so a rejection here leaves the two indicators disagreeing.
            break;
        }

        if (request.messageType == Global::DataToTsfWorkerThreadMsgType::SwitchToEnglish)
        {
            if (pIME->_IsComposing() || pIME->_pCandidateListUIPresenter != nullptr)
            {
                ITfDocumentMgr *documentMgr = nullptr;
                ITfContext *context = nullptr;
                if (SUCCEEDED(pIME->_GetThreadMgr()->GetFocus(&documentMgr)) && documentMgr)
                {
                    if (SUCCEEDED(documentMgr->GetTop(&context)) && context)
                    {
                        _KEYSTROKE_STATE keyState = {};
                        keyState.Category = CATEGORY_COMPOSING;
                        keyState.Function = FUNCTION_TOGGLE_IME_MODE;
                        if (FAILED(pIME->_InvokeKeyHandler(context, 0, L'\0', 0, keyState, FANY_IME_NO_REQUEST_ID, {},
                                                           0, request.compositionEpoch, request.focusToken)))
                        {
                            MarkNamedpipeSessionDirtyForOwner(pIME);
                        }
                        context->Release();
                    }
                    documentMgr->Release();
                }
            }
            pIME->GetCompositionProcessorEngine()->SetIMEMode(pIME->_GetThreadMgr(), pIME->_GetClientId(), FALSE);
        }
        else if (request.messageType == Global::DataToTsfWorkerThreadMsgType::SwitchToChinese)
        {
            pIME->GetCompositionProcessorEngine()->SetIMEMode(pIME->_GetThreadMgr(), pIME->_GetClientId(), TRUE);
        }
        else if (request.messageType == Global::DataToTsfWorkerThreadMsgType::SwitchToPuncEn ||
                 request.messageType == Global::DataToTsfWorkerThreadMsgType::SwitchToPuncCn)
        {
            auto *engine = pIME->GetCompositionProcessorEngine();
            const BOOL before = engine->GetPunctuationMode(pIME->_GetThreadMgr(), pIME->_GetClientId());
            engine->SetPunctuationMode(pIME->_GetThreadMgr(), pIME->_GetClientId(),
                request.messageType == Global::DataToTsfWorkerThreadMsgType::SwitchToPuncCn);
            const BOOL current = engine->GetPunctuationMode(pIME->_GetThreadMgr(), pIME->_GetClientId());
            // 工具栏和托盘的显式请求：只在实际改变后发事件，配置加载仍只报快照。
            if (current != before) SendPuncSwitchEventToUIProcessViaNamedPipe(current);
        }
        else if (request.messageType == Global::DataToTsfWorkerThreadMsgType::SwitchToFullwidth ||
                 request.messageType == Global::DataToTsfWorkerThreadMsgType::SwitchToHalfwidth)
        {
            auto *engine = pIME->GetCompositionProcessorEngine();
            const BOOL before = engine->GetDoubleSingleByteMode(pIME->_GetThreadMgr(), pIME->_GetClientId());
            engine->SetDoubleSingleByteMode(pIME->_GetThreadMgr(), pIME->_GetClientId(),
                request.messageType == Global::DataToTsfWorkerThreadMsgType::SwitchToFullwidth);
            const BOOL current = engine->GetDoubleSingleByteMode(pIME->_GetThreadMgr(), pIME->_GetClientId());
            if (current != before) SendDoubleSingleByteSwitchEventToUIProcessViaNamedPipe(current);
        }
        // Read all three compartments after applying the exact worker command.
        // Sending a complete ordered snapshot prevents two queued status WMs
        // from each observing/overwriting a different partial state.
        SendCurrentImeStatusSnapshot(pIME);
        break;
    }
    case WM_ConnectNamedpipe: {
        if (Global::g_connected)
        {
            // 新焦点不等上一个窗口的退避。投递失败时保留原定时器兜底。
            if (PostMessage(hWnd, WM_IpcReconnect, 0, 0))
            {
                KillTimer(hWnd, TIMER_CONNECT_ALL_NAMEDPIPE);
                pIME->_ipcReconnectTimerArmed = false;
            }
        }
        break;
    }
    case WM_DisconnectNamedpipe: {
        if (Global::g_connected)
        {
            // A newer OnSetThreadFocus already superseded this queued kill.
            // Never let a stale focus-loss message deactivate the recovered
            // client (the Win+. round-trip can produce exactly this ordering).
            break;
        }
        KillTimer(hWnd, TIMER_CONNECT_ALL_NAMEDPIPE);
        KillTimer(hWnd, TIMER_CONNECT_TO_TSF_NAMEDPIPE);
        pIME->_ipcReconnectTimerArmed = false;
        FlushNamedpipeFocusSessionReset();
        pIME->_ipcReconnectDelayMs = CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS;
        pIME->_ipcConsecutiveFailures = 0;
        break;
    }
    case WM_ConnectToTsfNamedpipe: {
        SetTimer(hWnd, TIMER_CONNECT_TO_TSF_NAMEDPIPE, CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS, nullptr);
        break;
    }
    case WM_IpcWorkerDisconnected: {
        // The worker posts this only after its OVERLAPPED read has completed,
        // so it is now safe for the UI thread to close and recreate all pipes.
        const HANDLE disconnectedPipe = reinterpret_cast<HANDLE>(wParam);
        const UINT disconnectedGeneration = static_cast<UINT>(lParam);
        if (!disconnectedPipe || disconnectedGeneration == 0 ||
            disconnectedGeneration != pIME->_workerPipeGeneration.load(std::memory_order_acquire) ||
            disconnectedPipe != GetToTsfWorkerThreadNamedpipe() ||
            pIME->_hToTsfWorkerThreadPipe.load(std::memory_order_acquire) != nullptr)
        {
            // A delayed notification from an older registration must not tear
            // down handles opened by a newer reconnect attempt.
            break;
        }
        pIME->_workerCommitReady.store(false, std::memory_order_release);
        // Preserve the visible raw composition before the transport reset
        // cancels the local TSF text store.  If a key arrived after the reader
        // thread closed Ready but before this message ran, its queued item
        // remains behind this checkpoint.
        pIME->_ArmDeferredRecoveryForTransport(pIME->_pContext);
        MarkNamedpipeSessionDirtyForOwner(pIME);
        CloseNamedpipe();
        if (Global::g_connected && !pIME->_ipcReconnectTimerArmed)
        {
            pIME->_ipcReconnectDelayMs = CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS;
            pIME->_ipcReconnectTimerArmed =
                SetTimer(hWnd, TIMER_CONNECT_ALL_NAMEDPIPE, pIME->_ipcReconnectDelayMs, nullptr) != 0;
        }
        break;
    }
    case WM_IpcSessionDirty: {
        const UINT resetToken = static_cast<UINT>(wParam);
        if (resetToken == 0)
        {
            // Worker-thread callbacks cannot access the UI thread's TLS IPC
            // binding.  Let the owner thread allocate and post an exact reset
            // token here.
            MarkNamedpipeSessionDirtyForOwner(pIME);
        }
        else
        {
            pIME->_RequestLocalSessionReset(nullptr, resetToken);
        }
        break;
    }
    case WM_IpcReconnect: {
        // 回执超时会触发本地重置，重置完成又投递本消息。已经排了重试就等定时器，
        // 否则每条消息都在宿主线程上等满一次回执预算，下一条又绕过退避。
        if (Global::g_connected && !pIME->_ipcReconnectTimerArmed)
        {
            const bool resetPending = pIME->_localSessionResetPending.load(std::memory_order_acquire);
            // 重连要重发 ClientActivated：先记下此刻的字段属性，让它排在激活前面，Server 激活会话时用的是这一次的属性。
            pIME->_NoteFieldTraitsForServer();
            const bool activated = !resetPending && EnsureNamedpipeFocusSessionActivated();
            if (activated)
            {
                KillTimer(hWnd, TIMER_CONNECT_ALL_NAMEDPIPE);
                pIME->_ipcReconnectDelayMs = CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS;
                pIME->_ipcConsecutiveFailures = 0;
                pIME->_TryLeaveServerUnavailableFallback();
                SendCurrentImeStatusSnapshot(pIME);
                pIME->_ScheduleDeferredKeyDownDrain();
                break;
            }
            pIME->_ipcReconnectDelayMs = CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS;
            pIME->_ipcReconnectTimerArmed =
                SetTimer(hWnd, TIMER_CONNECT_ALL_NAMEDPIPE, pIME->_ipcReconnectDelayMs, nullptr) != 0;
        }
        break;
    }
    case WM_ApplyPreferenceTransition:
        pIME->_PollPreferenceTransition();
        break;
    case WM_TIMER: {
        if (wParam == TIMER_PAIRED_PUNCTUATION_CARET)
        {
            pIME->_RunPairedPunctuationCaretMove();
            break;
        }
        if (wParam == TIMER_PREFERENCE_TRANSITION) {
            pIME->_PollPreferenceTransition();
            break;
        }
        if (wParam == TIMER_REFRESH_HOST_PREFERENCES)
        {
            pIME->_PollApplicationKeyReplay();
            pIME->_ConsumeCandidateContinuationFailure();
            pIME->_PollWubiCommit();
            pIME->_PollPreferenceTransition();
            if (pIME->_preferenceBarrier.active()) break;
            // 已推进的视图在 worker 恢复余码前不可被偏好刷新换掉。
            if (pIME->_wubiCommitOwner.active()) break;
            msime::tsf::refresh_host_configuration();
            const auto configuration = msime::tsf::cached_host_configuration();
            // 设置窗口新增词条、导入或清除学习数据时放开宿主会话，让出词库锁；维护结束后重建（#9434）。会话放开期间焦点变化没有记下来，所以按线程此刻的焦点文档告诉新会话。
            if (auto *engine = pIME->GetCompositionProcessorEngine();
                engine && engine->RefreshHostSessionForDictionaryMaintenance(pIME->_IsComposing() != FALSE))
            {
                ITfDocumentMgr *focusedDocument = nullptr;
                if (pIME->_pThreadMgr && FAILED(pIME->_pThreadMgr->GetFocus(&focusedDocument)))
                    focusedDocument = nullptr;
                pIME->_hostFocusState = {};
                pIME->_SyncHostDocumentFocus(focusedDocument);
                if (focusedDocument)
                    focusedDocument->Release();
            }
            if (SupportsOrderedPreferences()) {
                if (configuration && configuration->revision > pIME->_preferenceBarrier.applied()) {
                    pIME->_preferenceBarrier.receive({configuration->revision, 0, 0, 0},
                        pIME->_expectedWorkerFocusToken.load(std::memory_order_acquire));
                    pIME->_PollPreferenceTransition();
                }
            } else {
                (void)pIME->_ApplyHostPreferences(configuration);
            }
            break;
        }
        if (wParam == TIMER_DEFERRED_FOCUS_LOSS)
        {
            KillTimer(hWnd, TIMER_DEFERRED_FOCUS_LOSS);
            pIME->_focusLossDeferPending = false;
            pIME->_SyncHostContextFocus(nullptr);
            if (Global::g_connected)
            {
                // The document focus did not return within the deferral
                // window, so this is a real focus loss (app switch), not a
                // transient in-app route change (Excel cell-edit entry).
                MarkNamedpipeFocusLost();
                Global::g_connected = false;
                PostMessage(hWnd, WM_DisconnectNamedpipe, 0, 0);
            }
            break;
        }
        if (wParam == TIMER_FOCUS_STATUS_RESEND)
        {
            KillTimer(hWnd, TIMER_FOCUS_STATUS_RESEND);
            SendCurrentImeStatusSnapshot(pIME, true);
            break;
        }
        if (wParam == TIMER_CONNECT_ALL_NAMEDPIPE)
        {
            pIME->_ipcReconnectTimerArmed = false;
            // 如果用户已经切换走了，就不用继续重试
            if (!Global::g_connected)
            {
                KillTimer(hWnd, TIMER_CONNECT_ALL_NAMEDPIPE);
                pIME->_ipcConsecutiveFailures = 0;
                break;
            }

            if (pIME->_localSessionResetPending.load(std::memory_order_acquire))
            {
                const UINT resetToken = pIME->_localSessionResetToken.load(std::memory_order_acquire);
                pIME->_RequestLocalSessionReset(nullptr, resetToken);
                if (pIME->_localSessionResetPending.load(std::memory_order_acquire))
                {
                    pIME->_ipcReconnectDelayMs =
                        min(pIME->_ipcReconnectDelayMs * 2, CONNECT_NAMEDPIPE_MAX_RETRY_INTERVAL_MS);
                    pIME->_ipcReconnectTimerArmed =
                        SetTimer(hWnd, TIMER_CONNECT_ALL_NAMEDPIPE, pIME->_ipcReconnectDelayMs, nullptr) != 0;
                    break;
                }
            }

            // 同上：激活之前先记下字段属性。
            pIME->_NoteFieldTraitsForServer();
            if (EnsureNamedpipeFocusSessionActivated())
            {
                KillTimer(hWnd, TIMER_CONNECT_ALL_NAMEDPIPE);
                pIME->_ipcReconnectDelayMs = CONNECT_NAMEDPIPE_RETRY_INTERVAL_MS;
                pIME->_ipcConsecutiveFailures = 0;
                pIME->_TryLeaveServerUnavailableFallback();
                SendCurrentImeStatusSnapshot(pIME);
                pIME->_ScheduleDeferredKeyDownDrain();
                break;
            }
            // Keep retrying while this TSF thread owns UI focus. The server
            // can be restarted independently of the host application.
            pIME->_ipcReconnectDelayMs = min(pIME->_ipcReconnectDelayMs * 2, CONNECT_NAMEDPIPE_MAX_RETRY_INTERVAL_MS);
            pIME->_ipcReconnectTimerArmed =
                SetTimer(hWnd, TIMER_CONNECT_ALL_NAMEDPIPE, pIME->_ipcReconnectDelayMs, nullptr) != 0;
            break;
        }

        if (wParam == TIMER_CONNECT_TO_TSF_NAMEDPIPE)
        {
            if (ConnectToTsfNamedpipe())
            {
                KillTimer(hWnd, TIMER_CONNECT_TO_TSF_NAMEDPIPE);
                break;
            }
            break;
        }

        if (wParam == TIMER_REFRESH_LANG_BAR_THEME)
        {
            KillTimer(hWnd, TIMER_REFRESH_LANG_BAR_THEME);
            pIME->_RefreshLanguageBarThemeIcons();
            break;
        }
        break;
    }
    case WM_ThreadFocus: {
        // Win7 的旧编辑器可能只在激活后通知线程焦点，而不重发已存在的文档焦点。
        // 延后到这里重新读取当前线程与文档，仅补上尚未建立的连接；活动会话不换代。
        if (!Global::g_connected && IsNamedpipeFocusStateOwner(pIME))
        {
            BOOL focused = FALSE;
            auto *thread = pIME->_GetThreadMgr();
            ITfDocumentMgr *document = nullptr;
            if (thread && SUCCEEDED(thread->IsThreadFocus(&focused)) && focused &&
                SUCCEEDED(thread->GetFocus(&document)) && document)
            {
                if (SUCCEEDED(thread->IsThreadFocus(&focused)) && focused &&
                    IsNamedpipeFocusStateOwner(pIME) && !Global::g_connected)
                    pIME->OnSetFocus(document, nullptr);
                document->Release();
            }
        }
        // Some Chromium/Electron window switches surface only as thread-focus
        // changes. Refresh this thread's cached TSF language-bar item even when
        // there was no document-focus transition.
        pIME->_RefreshLanguageBarThemeIcons();
        SendCurrentImeStatusSnapshot(pIME);
        break;
    }
    case WM_DrainDeferredKeyDown: {
        pIME->_DrainOneDeferredKeyDown();
        break;
    }
    case WM_UpdateIMEStatus: {
        // 中英切换结束上屏后联想。
        pIME->_DismissPrediction();
        SendCurrentImeStatusSnapshot(pIME);
        break;
    }
    case WM_UpdateDoubleSingleByte: {
        SendCurrentImeStatusSnapshot(pIME);
        break;
    }
    case WM_UpdatePuncMode: {
        SendCurrentImeStatusSnapshot(pIME);
        break;
    }
    case WM_CommitCandidate: {
        CMetasequoiaIME::WorkerCandidateCommit request;
        if (!pIME->_TakeServerCandidateCommit(static_cast<UINT>(wParam), request))
        {
            break;
        }
        if (!pIME->_IsFocusSessionCurrent(request.focusToken) ||
            !pIME->_IsCompositionEpochCurrent(request.compositionEpoch))
        {
            break;
        }
        ITfDocumentMgr *pDocMgrFocus = nullptr;
        ITfContext *pContext = nullptr;

        if (SUCCEEDED(pIME->_GetThreadMgr()->GetFocus(&pDocMgrFocus)) && pDocMgrFocus)
        {
            if (SUCCEEDED(pDocMgrFocus->GetTop(&pContext)) && pContext)
            {
                _KEYSTROKE_STATE KeystrokeState;
                KeystrokeState.Category = CATEGORY_CANDIDATE;
                KeystrokeState.Function = FUNCTION_FINALIZE_CANDIDATELIST;
                pIME->_InvokeKeyHandler(pContext, 0, 0, 0, KeystrokeState, FANY_IME_UNSOLICITED_REQUEST_ID,
                                        std::move(request.text), 0, request.compositionEpoch, request.focusToken, 0, request.cursorSuffix);
                pContext->Release();
            }
            pDocMgrFocus->Release();
        }
        break;
    }
    case WM_CommitCandidateAndContinue: {
        CMetasequoiaIME::WorkerCandidateCommit request;
        // 旧窗口消息不拥有当前槽，先核验载荷与代次，再接触本地阶段状态。
        if (!pIME->_PeekServerCandidateCommit(static_cast<UINT>(wParam), request)) break;
        if (!pIME->_IsFocusSessionCurrent(request.focusToken) ||
            !pIME->_IsCompositionEpochCurrent(request.compositionEpoch))
        {
            pIME->_TakeServerCandidateCommit(static_cast<UINT>(wParam), request);
            break;
        }
        const uint64_t replayToken = pIME->_wubiCommitOwner.token();
        const uint64_t generation = pIME->_deferredKeyFocusGeneration;
        if (!replayToken && !pIME->_IsWubiWorkerEditCurrent(0, generation, nullptr))
        {
            pIME->_TakeServerCandidateCommit(static_cast<UINT>(wParam), request);
            break;
        }
        if (replayToken)
        {
            const auto action = pIME->_wubiCommitOwner.worker(static_cast<UINT>(wParam));
            if (action == msime::tsf::WubiCommitOwner::Worker::Early) break;
            if (action != msime::tsf::WubiCommitOwner::Worker::Ready)
            {
                pIME->_FinishWubiWorkerEdit(replayToken, false);
                break;
            }
        }
        if (!pIME->_TakeServerCandidateCommit(static_cast<UINT>(wParam), request))
        {
            pIME->_FinishWubiWorkerEdit(replayToken, false);
            break;
        }
        ITfDocumentMgr *document = nullptr;
        ITfContext *context = nullptr;
        HRESULT dispatch = E_FAIL, editResult = E_FAIL;
        if (replayToken && pIME->_IsDeferredKeyReplayCurrent(replayToken, generation, nullptr))
        {
            context = pIME->_deferredKeyInFlight.context;
            context->AddRef();
        }
        else if (!replayToken && SUCCEEDED(pIME->_GetThreadMgr()->GetFocus(&document)) && document)
            document->GetTop(&context);
        if (document) document->Release();
        if (context)
        {
            auto *edit = new (std::nothrow) CCommitCandidateAndContinueEditSession(
                pIME, context, std::move(request.text), request.focusToken, request.compositionEpoch,
                replayToken, generation, request.cursorSuffix);
            if (edit)
            {
                dispatch = context->RequestEditSession(pIME->_tfClientId, edit,
                    TF_ES_ASYNCDONTCARE | TF_ES_READWRITE, &editResult);
                edit->Release();
            }
            context->Release();
        }
        if (FAILED(dispatch) || (editResult != S_OK && editResult != TF_S_ASYNC))
            pIME->_FinishWubiWorkerEdit(replayToken, false);
        break;
    }
    case WM_InsertText: {
        CMetasequoiaIME::WorkerCandidateCommit request;
        if (!pIME->_TakeServerCandidateCommit(static_cast<UINT>(wParam), request))
        {
            break;
        }
        if (!pIME->_IsFocusSessionCurrent(request.focusToken) ||
            !pIME->_IsCompositionEpochCurrent(request.compositionEpoch))
        {
            break;
        }
        ITfDocumentMgr *pDocMgrFocus = nullptr;
        ITfContext *pContext = nullptr;

        if (SUCCEEDED(pIME->_GetThreadMgr()->GetFocus(&pDocMgrFocus)) && pDocMgrFocus)
        {
            if (SUCCEEDED(pDocMgrFocus->GetTop(&pContext)) && pContext)
            {
                _KEYSTROKE_STATE KeystrokeState;
                KeystrokeState.Category = CATEGORY_COMPOSING;
                KeystrokeState.Function = FUNCTION_INSERT_TEXT;
                pIME->_InvokeKeyHandler(pContext, 0, 0, 0, KeystrokeState, FANY_IME_UNSOLICITED_REQUEST_ID,
                                        std::move(request.text), 0, request.compositionEpoch, request.focusToken);
                pContext->Release();
            }
            pDocMgrFocus->Release();
        }
        break;
    }
    case WM_CandidateContinuationFailed:
        pIME->_ConsumeCandidateContinuationFailure();
        break;
    case WM_ApplyCapsLockEdge:
        pIME->_ApplyCapsLockEdge(msime::input::caps_lock_enabled_from_key_state(GetKeyState(VK_CAPITAL)));
        break;
    case WM_HostOnlineCandidates:
        pIME->_DispatchServerText(wParam, FUNCTION_HOST_ONLINE_CANDIDATES);
        break;
    case WM_CandidateContinuation:
        pIME->_DispatchServerText(wParam, FUNCTION_CANDIDATE_CONTINUATION);
        break;
    case WM_UpdateVoiceComposition:
        pIME->_DispatchServerText(wParam, FUNCTION_UPDATE_VOICE_COMPOSITION);
        break;
    case WM_CommitVoiceComposition:
        pIME->_DispatchServerText(wParam, FUNCTION_COMMIT_VOICE_COMPOSITION);
        break;
    case WM_CancelVoiceComposition:
        pIME->_DispatchServerText(wParam, FUNCTION_CANCEL_VOICE_COMPOSITION);
        break;
    case WM_AsyncFinalizeCandidate: {
        CMetasequoiaIME::AsyncKeyRequest request;
        if (!pIME->_TakeAsyncKeyRequest(WM_AsyncFinalizeCandidate, static_cast<UINT>(wParam), request))
        {
            break;
        }
        if (!pIME->_IsFocusSessionCurrent(request.focusToken) ||
            !pIME->_IsCompositionEpochCurrent(request.compositionEpoch))
        {
            pIME->_RetryDeferredKeyReplay(request.deferredReplayToken);
            break;
        }
        PerfTimer timer;
        ITfDocumentMgr *pDocMgrFocus = nullptr;
        ITfContext *pContext = nullptr;

        bool handedOffReplay = false;
        if (SUCCEEDED(pIME->_GetThreadMgr()->GetFocus(&pDocMgrFocus)) && pDocMgrFocus)
        {
            if (SUCCEEDED(pDocMgrFocus->GetTop(&pContext)) && pContext)
            {
                _KEYSTROKE_STATE KeystrokeState;
                KeystrokeState.Category = CATEGORY_CANDIDATE;
                KeystrokeState.Function = FUNCTION_FINALIZE_CANDIDATELIST;
                pIME->_InvokeKeyHandler(pContext, request.code, request.wch, 0, KeystrokeState, request.requestId, {},
                                        0, request.compositionEpoch, request.focusToken, request.deferredReplayToken);
                handedOffReplay = true;
                pContext->Release();
            }
            pDocMgrFocus->Release();
        }
        if (!handedOffReplay)
        {
            pIME->_RetryDeferredKeyReplay(request.deferredReplayToken);
        }
        break;
    }
    case WM_AsyncPunctuationCommit: {
        CMetasequoiaIME::AsyncKeyRequest request;
        if (!pIME->_TakeAsyncKeyRequest(WM_AsyncPunctuationCommit, static_cast<UINT>(wParam), request))
        {
            break;
        }
        if (!pIME->_IsFocusSessionCurrent(request.focusToken) ||
            !pIME->_IsCompositionEpochCurrent(request.compositionEpoch))
        {
            pIME->_RetryDeferredKeyReplay(request.deferredReplayToken);
            break;
        }
        PerfTimer timer;
        ITfDocumentMgr *pDocMgrFocus = nullptr;
        ITfContext *pContext = nullptr;
        const UINT code = request.code;
        const WCHAR wch = request.wch;

        bool handedOffReplay = false;
        if (SUCCEEDED(pIME->_GetThreadMgr()->GetFocus(&pDocMgrFocus)) && pDocMgrFocus)
        {
            if (SUCCEEDED(pDocMgrFocus->GetTop(&pContext)) && pContext)
            {
                const bool useDirectPunctuationSession =
                    pIME->_candidateMode == CANDIDATE_NONE && !pIME->_IsComposing();
                if (useDirectPunctuationSession)
                {
                    pIME->_RequestDirectPunctuationEditSession(pContext, code, wch, request.requestId,
                                                               std::move(request.prefetchedText), request.focusToken,
                                                               request.compositionEpoch, request.deferredReplayToken, request.cursorSuffix);
                    handedOffReplay = true;
                }
                else
                {
                    _KEYSTROKE_STATE KeystrokeState;
                    KeystrokeState.Category = CATEGORY_COMPOSING;
                    KeystrokeState.Function = FUNCTION_PUNCTUATION;
                    pIME->_InvokeKeyHandler(pContext, code, wch, 0, KeystrokeState, request.requestId,
                                            std::move(request.prefetchedText), 0, request.compositionEpoch,
                                            request.focusToken, request.deferredReplayToken, request.cursorSuffix);
                    handedOffReplay = true;
                }
                pContext->Release();
            }
            pDocMgrFocus->Release();
        }
        if (!handedOffReplay)
        {
            pIME->_RetryDeferredKeyReplay(request.deferredReplayToken);
        }
        break;
    }
    case WM_ApplyUiLessCandidates: {
        CMetasequoiaIME::WorkerCandidateCommit request;
        if (!pIME->_TakeServerCandidateCommit(static_cast<UINT>(wParam), request) ||
            !pIME->_IsFocusSessionCurrent(request.focusToken) ||
            !pIME->_IsCompositionEpochCurrent(request.compositionEpoch))
            break;
        auto *presenter = pIME->_pCandidateListUIPresenter;
        if (Global::IsUiLessMode() && presenter && !presenter->_IsAsyncCleanupPending() &&
            presenter->_ApplyUiLessPayload(FanyImeUiLessPage::Parse(request.text)))
            presenter->_NotifyUiLessHost();
        break;
    }
    case WM_AsyncServerCandidateKey: {
        CMetasequoiaIME::AsyncKeyRequest request;
        if (!pIME->_TakeAsyncKeyRequest(WM_AsyncServerCandidateKey, static_cast<UINT>(wParam), request))
        {
            break;
        }
        if (!pIME->_IsFocusSessionCurrent(request.focusToken) ||
            !pIME->_IsCompositionEpochCurrent(request.compositionEpoch))
        {
            pIME->_RetryDeferredKeyReplay(request.deferredReplayToken);
            break;
        }
        const UINT code = request.code;
        const WCHAR wch = request.wch;
        FanyImeNamedpipeDataToTsf *receivedData = TryReadDataFromServerPipeWithTimeout(request.requestId);
        if (receivedData->msg_type == Global::DataFromServerMsgType::TransportUnavailable)
        {
            // Keep the existing composition intact. A transport failure is
            // not text and must never be committed to the application.
            if (request.deferredReplayToken != 0)
            {
                pIME->_RetryDeferredKeyReplay(request.deferredReplayToken);
            }
            else
            {
                MarkNamedpipeSessionDirtyForOwner(pIME);
            }
            break;
        }

        if (receivedData->msg_type >= FanyImeReplyType::NavigationIgnored &&
            receivedData->msg_type <= FanyImeReplyType::MovePageNext)
        {
            auto *engine = pIME->GetCompositionProcessorEngine();
            auto *host = engine ? engine->GetHostEngineAdapter() : nullptr;
            if (host && host->valid())
            {
                const uint32_t command = msime::windows::tsf::CandidateNavigationCommand(receivedData->msg_type);
                _KEYSTROKE_STATE state{};
                state.Category = CATEGORY_COMPOSING;
                state.Function = FUNCTION_HOST_CANDIDATE_NAVIGATION;
                bool handedOff = false;
                ITfDocumentMgr *document = nullptr;
                if (pIME->_pThreadMgr && SUCCEEDED(pIME->_pThreadMgr->GetFocus(&document)) && document)
                {
                    ITfContext *context = nullptr;
                    if (SUCCEEDED(document->GetTop(&context)) && context)
                    {
                        pIME->_InvokeKeyHandler(context, command, 0, 0, state, request.requestId, {}, 0,
                            request.compositionEpoch, request.focusToken, request.deferredReplayToken);
                        handedOff = true;
                        context->Release();
                    }
                    document->Release();
                }
                if (!handedOff) pIME->_RetryDeferredKeyReplay(request.deferredReplayToken);
                break;
            }

            // 没有宿主会话时保留旧候选窗的本地高亮；回复已经被上面的读取消费，不能再次按 requestId 取包。
            KEYSTROKE_FUNCTION keyFunction = FUNCTION_NONE;
            switch (receivedData->msg_type)
            {
            case FanyImeReplyType::MoveSelectionPrevious: keyFunction = FUNCTION_MOVE_UP; break;
            case FanyImeReplyType::MoveSelectionNext: keyFunction = FUNCTION_MOVE_DOWN; break;
            case FanyImeReplyType::MovePagePrevious: keyFunction = FUNCTION_MOVE_PAGE_UP; break;
            case FanyImeReplyType::MovePageNext: keyFunction = FUNCTION_MOVE_PAGE_DOWN; break;
            default: break;
            }
            if (keyFunction != FUNCTION_NONE)
            {
                _KEYSTROKE_STATE state{};
                state.Category = CATEGORY_CANDIDATE;
                state.Function = keyFunction;
                bool handedOff = false;
                ITfDocumentMgr *document = nullptr;
                if (pIME->_pThreadMgr && SUCCEEDED(pIME->_pThreadMgr->GetFocus(&document)) && document)
                {
                    ITfContext *context = nullptr;
                    if (SUCCEEDED(document->GetTop(&context)) && context)
                    {
                        pIME->_InvokeKeyHandler(context, 0, 0, 0, state, FANY_IME_NO_REQUEST_ID, {}, 0,
                            request.compositionEpoch, request.focusToken, request.deferredReplayToken);
                        handedOff = true;
                        context->Release();
                    }
                    document->Release();
                }
                if (!handedOff) pIME->_RetryDeferredKeyReplay(request.deferredReplayToken);
                break;
            }
        }

        if (receivedData->msg_type == Global::DataFromServerMsgType::UiLessComposition)
        {
            // 翻页和移高亮的回复就是游戏要重读的新页，不能只当成确认而丢弃。
            auto *presenter = pIME->_pCandidateListUIPresenter;
            if (Global::IsUiLessMode() && presenter && !presenter->_IsAsyncCleanupPending() &&
                presenter->_ApplyUiLessPayload(FanyImeUiLessPage::Parse(receivedData->candidate_string)))
                presenter->_NotifyUiLessHost();
            pIME->_CompleteDeferredKeyReplay(request.deferredReplayToken);
            break;
        }

        if (const auto suffix = FanyImeQuickPhraseCursorPipe::SuffixUnits(receivedData->msg_type, false)) {
            pIME->_PostAsyncKeyRequest(WM_AsyncPunctuationCommit, code, wch, request.requestId,
                receivedData->candidate_string, request.focusToken, request.compositionEpoch,
                request.deferredReplayToken, suffix);
        }
        else if (receivedData->msg_type == Global::DataFromServerMsgType::CommitExactText)
        {
            pIME->_PostAsyncKeyRequest(WM_AsyncPunctuationCommit, code, wch, request.requestId,
                                       receivedData->candidate_string, request.focusToken, request.compositionEpoch,
                                       request.deferredReplayToken);
        }
        else if (receivedData->msg_type == Global::DataFromServerMsgType::Normal)
        {
            if (wch == 0)
            {
                pIME->_CompleteDeferredKeyReplay(request.deferredReplayToken);
                break;
            }
            std::wstring commitText = receivedData->candidate_string;
            if (code == VK_DECIMAL)
            {
                commitText.append(L".");
            }
            else if (pIME->_pCompositionProcessorEngine)
            {
                const WCHAR preceding = commitText.empty() ? 0 : commitText.back();
                commitText.append(pIME->_ResolveSmartPunctuation(wch, preceding));
            }
            pIME->_PostAsyncKeyRequest(WM_AsyncPunctuationCommit, code, wch, request.requestId, std::move(commitText),
                                       request.focusToken, request.compositionEpoch, request.deferredReplayToken);
        }
        else
        {
            pIME->_CompleteDeferredKeyReplay(request.deferredReplayToken);
        }
        // 导航回复已经在上面同步宿主会话或旧候选窗。
        break;
    }
    case WM_AsyncNumberCandidateCommit: {
        CMetasequoiaIME::AsyncKeyRequest request;
        if (!pIME->_TakeAsyncKeyRequest(WM_AsyncNumberCandidateCommit, static_cast<UINT>(wParam), request))
        {
            break;
        }
        if (!pIME->_IsFocusSessionCurrent(request.focusToken) ||
            !pIME->_IsCompositionEpochCurrent(request.compositionEpoch))
        {
            pIME->_RetryDeferredKeyReplay(request.deferredReplayToken);
            break;
        }
        PerfTimer timer;
        ITfDocumentMgr *pDocMgrFocus = nullptr;
        ITfContext *pContext = nullptr;

        bool handedOffReplay = false;
        if (SUCCEEDED(pIME->_GetThreadMgr()->GetFocus(&pDocMgrFocus)) && pDocMgrFocus)
        {
            if (SUCCEEDED(pDocMgrFocus->GetTop(&pContext)) && pContext)
            {
                _KEYSTROKE_STATE KeystrokeState;
                KeystrokeState.Category = CATEGORY_CANDIDATE;
                KeystrokeState.Function = FUNCTION_SELECT_BY_NUMBER;
                pIME->_InvokeKeyHandler(pContext, request.code, request.wch, 0, KeystrokeState, request.requestId, {},
                                        0, request.compositionEpoch, request.focusToken, request.deferredReplayToken);
                handedOffReplay = true;
                pContext->Release();
            }
            pDocMgrFocus->Release();
        }
        if (!handedOffReplay)
        {
            pIME->_RetryDeferredKeyReplay(request.deferredReplayToken);
        }
        break;
    }
    case WM_CleanupCandidatePresenter: {
        pIME->_DrainPendingCandidatePresenterCleanup();
        break;
    }
    case WM_RefreshLanguageBarTheme: {
        if (wParam != 0)
        {
            pIME->_RefreshLanguageBarThemeIcons();
            break;
        }
        SetTimer(hWnd, TIMER_REFRESH_LANG_BAR_THEME, REFRESH_LANG_BAR_THEME_DELAY_MS, nullptr);
        break;
    }
    case WM_ApplyPunctuationLock: {
        CCompositionProcessorEngine *engine = pIME->GetCompositionProcessorEngine();
        if (engine && Global::IsPunctuationLocked())
        {
            engine->SetPunctuationMode(pIME->_GetThreadMgr(), pIME->_GetClientId(), TRUE);
        }
        SendCurrentImeStatusSnapshot(pIME);
        break;
    }
    case WM_ReplayKoreanSyllableKey: {
        pIME->_RunKoreanSyllableKeyReplay(static_cast<UINT>(wParam));
        break;
    }
    case WM_PairedPunctuationCaretMove: {
        const uint64_t focusToken = static_cast<uint64_t>(static_cast<uint32_t>(wParam)) |
                                    (static_cast<uint64_t>(static_cast<uint32_t>(lParam)) << 32);
        if (focusToken == 0 || focusToken != pIME->_pendingPairedCaretFocusToken)
        {
            break;
        }
        pIME->_RunPairedPunctuationCaretMove();
        break;
    }
    case WM_ReplaceRepeatedSmartPunctuation: {
        const uint64_t focusToken = static_cast<uint64_t>(static_cast<uint32_t>(wParam)) |
                                    (static_cast<uint64_t>(static_cast<uint32_t>(lParam)) << 32);
        const WCHAR replacement = pIME->_pendingSmartPunctuationReplacement;
        const WCHAR trailing = pIME->_pendingSmartPunctuationTrailing;
        const int deletes = pIME->_pendingSmartPunctuationDeletes;
        const bool requestCurrent = replacement != 0 && focusToken != 0 &&
                                    focusToken == pIME->_pendingSmartPunctuationFocusToken &&
                                    Global::SmartPunctuationRepeatToChineseEnabled.load(std::memory_order_relaxed) &&
                                    pIME->_IsFocusSessionCurrent(focusToken) &&
                                    GetForegroundWindow() == pIME->_pendingSmartPunctuationForegroundWindow &&
                                    GetTickCount64() <= pIME->_pendingSmartPunctuationDeadline;

        pIME->_pendingSmartPunctuationReplacement = 0;
        pIME->_pendingSmartPunctuationTrailing = 0;
        pIME->_pendingSmartPunctuationDeletes = 1;
        pIME->_pendingSmartPunctuationFocusToken = 0;
        pIME->_pendingSmartPunctuationForegroundWindow = nullptr;
        pIME->_pendingSmartPunctuationDeadline = 0;
        if (!requestCurrent || deletes < 1 || deletes > 2)
        {
            break;
        }

        // 先按 `deletes` 次退格，再打出替换的字；空格转换补空格时后面再跟一个空格。
        INPUT inputs[8] = {};
        UINT count = 0;
        for (int i = 0; i < deletes; ++i)
        {
            inputs[count].type = INPUT_KEYBOARD;
            inputs[count].ki.wVk = VK_BACK;
            inputs[count].ki.dwExtraInfo = SMART_PUNCTUATION_SENDINPUT_EXTRA_INFO;
            inputs[count + 1] = inputs[count];
            inputs[count + 1].ki.dwFlags = KEYEVENTF_KEYUP;
            count += 2;
        }
        const WCHAR texts[] = {replacement, trailing};
        for (const WCHAR typed : texts)
        {
            if (typed == 0)
            {
                continue;
            }
            inputs[count].type = INPUT_KEYBOARD;
            inputs[count].ki.wScan = typed;
            inputs[count].ki.dwFlags = KEYEVENTF_UNICODE;
            inputs[count].ki.dwExtraInfo = SMART_PUNCTUATION_SENDINPUT_EXTRA_INFO;
            inputs[count + 1] = inputs[count];
            inputs[count + 1].ki.dwFlags |= KEYEVENTF_KEYUP;
            count += 2;
        }

        if (SendInput(count, inputs, sizeof(INPUT)) == count)
        {
            pIME->_smartPunctuationShadowChar = trailing != 0 ? trailing : replacement;
            pIME->_smartPunctuationShadowValid = true;
        }
        else
        {
            pIME->_InvalidateSmartPunctuationShadow();
        }
        break;
    }
    case WM_SETTINGCHANGE: {
        // Registry may not be flushed yet when the broadcast arrives.
        if (lParam && _wcsicmp(reinterpret_cast<LPCWSTR>(lParam), L"ImmersiveColorSet") == 0)
        {
            SetTimer(hWnd, TIMER_REFRESH_LANG_BAR_THEME, REFRESH_LANG_BAR_THEME_DELAY_MS, nullptr);
        }
        break;
    }
    default:
        return DefWindowProc(hWnd, message, wParam, lParam);
    }
    return 0;
}

//+---------------------------------------------------------------------------
//
// ITfFunctionProvider::GetType
//
//----------------------------------------------------------------------------
HRESULT CMetasequoiaIME::GetType(__RPC__out GUID *pguid)
{
    HRESULT hr = E_INVALIDARG;
    if (pguid)
    {
        *pguid = Global::MetasequoiaIMECLSID;
        hr = S_OK;
    }
    return hr;
}

//+---------------------------------------------------------------------------
//
// ITfFunctionProvider::::GetDescription
//
//----------------------------------------------------------------------------
HRESULT CMetasequoiaIME::GetDescription(__RPC__deref_out_opt BSTR *pbstrDesc)
{
    HRESULT hr = E_INVALIDARG;
    if (pbstrDesc != nullptr)
    {
        *pbstrDesc = nullptr;
        hr = E_NOTIMPL;
    }
    return hr;
}

//+---------------------------------------------------------------------------
//
// ITfFunctionProvider::::GetFunction
//
//----------------------------------------------------------------------------
HRESULT CMetasequoiaIME::GetFunction(__RPC__in REFGUID rguid, __RPC__in REFIID riid,
                                     __RPC__deref_out_opt IUnknown **ppunk)
{
    HRESULT hr = E_NOINTERFACE;

    if ((IsEqualGUID(rguid, GUID_NULL)) && (IsEqualGUID(riid, __uuidof(ITfFnSearchCandidateProvider))))
    {
        if (_pITfFnSearchCandidateProvider != nullptr)
        {
            hr = _pITfFnSearchCandidateProvider->QueryInterface(riid, (void **)ppunk);
        }
    }
    else if (IsEqualGUID(rguid, GUID_NULL))
    {
        hr = QueryInterface(riid, (void **)ppunk);
    }

    return hr;
}

//+---------------------------------------------------------------------------
//
// ITfFunction::GetDisplayName
//
//----------------------------------------------------------------------------
HRESULT CMetasequoiaIME::GetDisplayName(_Out_ BSTR *pbstrDisplayName)
{
    HRESULT hr = E_INVALIDARG;
    if (pbstrDisplayName != nullptr)
    {
        *pbstrDisplayName = nullptr;
        hr = E_NOTIMPL;
    }
    return hr;
}

//+---------------------------------------------------------------------------
//
// ITfFnGetPreferredTouchKeyboardLayout::GetLayout
// The touch keyboard layout for the language this edition registers under (TEXTSERVICE_LANGID): the optimized Simplified Chinese Pinyin layout for the Chinese editions, the optimized Japanese layout for the Japanese edition, and the classic layout of the user's keyboard otherwise, since Windows has no optimized layout for Vietnamese or Tibetan.
//----------------------------------------------------------------------------
HRESULT CMetasequoiaIME::GetLayout(_Out_ TKBLayoutType *ptkblayoutType, _Out_ WORD *pwPreferredLayoutId)
{
    HRESULT hr = E_INVALIDARG;
    if ((ptkblayoutType != nullptr) && (pwPreferredLayoutId != nullptr))
    {
        constexpr WORD language = PRIMARYLANGID(TEXTSERVICE_LANGID);
        if constexpr (language == LANG_CHINESE)
        {
            *ptkblayoutType = TKBLT_OPTIMIZED;
            *pwPreferredLayoutId = TKBL_OPT_SIMPLIFIED_CHINESE_PINYIN;
        }
        else if constexpr (language == LANG_JAPANESE)
        {
            *ptkblayoutType = TKBLT_OPTIMIZED;
            *pwPreferredLayoutId = TKBL_OPT_JAPANESE_ABC;
        }
        else
        {
            *ptkblayoutType = TKBLT_CLASSIC;
            *pwPreferredLayoutId = TKBL_UNDEFINED;
        }
        hr = S_OK;
    }
    return hr;
}
