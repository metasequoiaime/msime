#pragma once

#include "MetasequoiaIME.h"
#include "sal.h"
#include "KeyHandlerEditSession.h"
#include "MetasequoiaIMEBaseStructure.h"
#include "Compartment.h"
#include "Define.h"
#include "../EngineSessionAdapter.h"
#include "../KeyCompositionState.h"
#include <cstdint>
#include <memory>

class CCompositionProcessorEngine
{
    friend class CMetasequoiaIME;

  public:
    enum class PreservedKeyAction
    {
        None,
        ToggleImeMode,
        ToggleDoubleSingleByteMode,
        TogglePunctuationMode
    };

    explicit CCompositionProcessorEngine(_In_ CMetasequoiaIME *pTextService);
    ~CCompositionProcessorEngine(void);

    BOOL SetupLanguageProfile(LANGID langid, REFGUID guidLanguageProfile, _In_ ITfThreadMgr *pThreadMgr,
                              TfClientId tfClientId, BOOL isSecureMode, BOOL isComLessMode);

    // Get language profile.
    GUID GetLanguageProfile(LANGID *plangid)
    {
        *plangid = _langid;
        return _guidProfile;
    }
    // Get locale
    LCID GetLocale()
    {
        return MAKELCID(_langid, SORT_DEFAULT);
    }

    BOOL IsVirtualKeyNeed(UINT uCode, _In_reads_(1) WCHAR *pwch, BOOL fComposing, CANDIDATE_MODE candidateMode,
                          BOOL hasCandidateWithWildcard, _Out_opt_ _KEYSTROKE_STATE *pKeyState);
    BOOL IsVirtualKeyNeedForFreshComposition(UINT uCode, _In_reads_(1) WCHAR *pwch,
                                             _Out_opt_ _KEYSTROKE_STATE *pKeyState);

    BOOL AddVirtualKey(WCHAR wch);
    // 宿主拥有组字时按其视图分类；旧路径才读键击缓冲，不改动任一会话。
    msime::tsf::KeyCompositionState GetKeyCompositionState() const;
    // The host Engine bridge is introduced behind this accessor so individual
    // TSF paths can migrate without duplicating composition algorithms.
    msime::tsf::EngineSessionAdapter *GetHostEngineAdapter() const noexcept
    {
        return _hostEngineAdapter.get();
    }
    // 按宿主选项建会话并立即套上偏好快照（HostSessionStart.h）：只建不套的会话停在 runtime-options.json 里的版本默认方案（#10867）。
    bool InitializeHostSession(const std::string &options, const std::string &preferenceSnapshot, std::string *error);
    // 词库维护：设置窗口或 msime-mcp 在 user_data 下写着租约时放开宿主会话（它以共享方式持有词库锁，Server 的 DictionaryQuiesce 放不开它），租约撤掉后重建（HostSessionMaintenance.h）。`composing` 为真时既不放开也不重建。返回是否重建了会话：重建的会话不知道焦点，调用方要重新告诉它。
    bool RefreshHostSessionForDictionaryMaintenance(bool composing);
    void RemoveVirtualKey(DWORD_PTR dwIndex);
    BOOL RemoveVirtualKeyBeforeCaret();
    BOOL RemoveVirtualKeyAtCaret();
    void PurgeVirtualKey();
    BOOL MoveCaret(int offset);
    DWORD_PTR GetCaretPosition() const
    {
        return _caretPosition;
    }
    void SetRenderedPreedit(std::wstring preedit, size_t prefixLength);
    DWORD_PTR GetRenderedCaretPosition() const;
    DWORD_PTR GetRenderedCaretPosition(const std::wstring &editingText, size_t caret) const;
    // 宿主会话的组字：引擎给了光标在 preedit 里的位置时用它（MapPreeditCaret 的重载）。
    DWORD_PTR GetRenderedCaretPosition(const msime::tsf::KeyCompositionState &composition) const;

    DWORD_PTR GetVirtualKeyLength()
    {
        return _keystrokeBuffer.GetLength();
    }
    CStringRange &GetKeystrokeBuffer()
    {
        return _keystrokeBuffer;
    };
    WCHAR GetVirtualKey(DWORD_PTR dwIndex);
    // Shift+U unicode input: composition buffer starts with 'U'.
    BOOL IsUnicodeModeComposition() const;
    // Shift+V expression input while the Server reports the mode on: composition buffer starts with 'V'.
    BOOL IsExpressionModeComposition() const;
    // 网址模式：AddVirtualKey 放进触发键时进入，按 Engine 的规则在删掉触发键、缓冲清空或组字结束时退出。
    BOOL IsUrlModeComposition() const
    {
        return _urlMode;
    }
    // 打开「二三候选」时，组字中的 ';' 或 '\'' 是否选第二、第三个候选（common/SecondThirdCandidatePolicy.h，与 Server 同一条规则）。
    bool IsSecondThirdCandidateKey(UINT uCode, WCHAR wch) const;

    void GetReadingStrings(                                          //
        _Inout_ CMetasequoiaImeArray<CStringRange> *pReadingStrings, //
        _Out_ BOOL *pIsWildcardIncluded                              //
    );
    void GetCandidateList(                                                //
        _Inout_ CMetasequoiaImeArray<CCandidateListItem> *pCandidateList, //
        BOOL isIncrementalWordSearch, BOOL isWildcardSearch               //
    );

    // Preserved key handler
    BOOL IsPreservedKeyEligible(REFGUID rguid);
    PreservedKeyAction GetPreservedKeyAction(REFGUID rguid) const;
    void OnPreservedKey(ITfContext *pContext, REFGUID rguid, _Out_ BOOL *pIsEaten, _In_ ITfThreadMgr *pThreadMgr,
                        TfClientId tfClientId, BOOL *pNeedToggleIMEMode, BOOL isPrevalidated = FALSE,
                        BOOL notifyServer = TRUE);
    // 中日英循环在上一次 OnPreservedKey 里定下的换方案请求（FanyImeProtocol::TrilingualCycleToJapanese / TrilingualCycleToChinese），没有时为 0。取一次就清掉，由 CMetasequoiaIME::_DispatchPreservedKey 发给 Server。
    std::uint32_t TakeTrilingualCycleRequest();
    // 按下「切换中英文」那一刻中日英循环的目标模式（common/TrilingualCycle.h 的 cycle::Mode 编号：0 中文、1 日文、2 英文），-1 表示这一键不循环、照旧二态切换：开关关着、本版本不同时提供中文方案和日语、Server 没协商到 TrilingualCycle 或不可用（`serverAvailable` 为假）。
    int TrilingualCycleTarget(BOOL open, bool composing, bool serverAvailable) const;

    // Toggle IME Mode
    void ToggleIMEMode(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId);
    void SetIMEMode(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId, BOOL bOpen);
    BOOL GetIMEMode(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId);
    // Apply CN/EN compartment change deferred until after composition commit.
    // Closing KEYBOARD_OPENCLOSE before EndComposition makes CUAS/Win32 EDIT
    // finalize the same preedit twice (Chrome/TSF-only hosts are unaffected).
    void ApplyPendingImeModeAfterCompositionCommit(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId);
    void SetPunctuationMode(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId, BOOL bOpen);
    BOOL GetPunctuationMode(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId);
    void SetDoubleSingleByteMode(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId, BOOL bOpen);
    BOOL GetDoubleSingleByteMode(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId);

    // Punctuation
    BOOL IsPunctuation(WCHAR wch);
    // 按当前的引号与方头括号样式出字（Global::CornerQuotes、Global::HollowBrackets）。
    const WCHAR *GetPunctuation(WCHAR wch);
    // Smart punctuation (rime digit_separators-style): after ASCII letters/digits,
    // keep ',' '.' ':' as ASCII instead of mapping to Chinese punctuation.
    static BOOL IsSmartAsciiPunctuationKey(WCHAR wch);
    std::wstring ResolvePunctuation(WCHAR wch, WCHAR precedingChar);
    // Paired-punctuation auto-close emits both halves of a nest pair on the
    // opening key, so the closing key never reaches GetPunctuation to decrement
    // the depth. Undo the opening's increment here to keep the completed pair
    // net-zero; otherwise every auto-closed 《》 leaves the depth at 1 and the
    // next opening resolves to the inner 〈.
    void BalanceNestPairAfterAutoClose(WCHAR openingCode);

    BOOL IsDoubleSingleByte(WCHAR wch);
    BOOL IsWildcard()
    {
        return _isWildcard;
    }
    BOOL IsDisableWildcardAtFirst()
    {
        return _isDisableWildcardAtFirst;
    }
    BOOL IsWildcardChar(WCHAR wch)
    {
        return ((IsWildcardOneChar(wch) || IsWildcardAllChar(wch)) ? TRUE : FALSE);
    }
    BOOL IsWildcardOneChar(WCHAR wch)
    {
        return (wch == L'?' ? TRUE : FALSE);
    }
    BOOL IsWildcardAllChar(WCHAR wch)
    {
        return (wch == L'*' ? TRUE : FALSE);
    }
    BOOL IsKeystrokeSort()
    {
        return _isKeystrokeSort;
    }

    // Language bar control
    void SetLanguageBarStatus(DWORD status, BOOL isSet);

    void ConversionModeCompartmentUpdated(_In_ ITfThreadMgr *pThreadMgr);

    void ShowAllLanguageBarIcons();
    void HideAllLanguageBarIcons();
    void RefreshLanguageBarIcons();

    inline CCandidateRange *GetCandidateListIndexRange()
    {
        return &_candidateListIndexRange;
    }
    inline UINT GetCandidateListPhraseModifier()
    {
        return _candidateListPhraseModifier;
    }
    inline UINT GetCandidateWindowWidth()
    {
        return _candidateWndWidth;
    }

  private:
    void InitKeyStrokeTable();
    BOOL InitLanguageBar(_In_ CLangBarItemButton *pLanguageBar, _In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId,
                         REFGUID guidCompartment);

    struct _KEYSTROKE;
    BOOL IsVirtualKeyKeystrokeComposition(UINT uCode, _Out_opt_ _KEYSTROKE_STATE *pKeyState,
                                          KEYSTROKE_FUNCTION function);
    BOOL IsVirtualKeyKeystrokeCandidate(UINT uCode, _In_ _KEYSTROKE_STATE *pKeyState, CANDIDATE_MODE candidateMode,
                                        _Out_ BOOL *pfRetCode, _In_ CMetasequoiaImeArray<_KEYSTROKE> *pKeystrokeMetric);
    BOOL IsKeystrokeRange(UINT uCode, _Out_ _KEYSTROKE_STATE *pKeyState, CANDIDATE_MODE candidateMode);

    void SetupKeystroke();
    void SetupPreserved(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId);
    void SetupConfiguration();
    void SetupLanguageBar(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId, BOOL isSecureMode);
    void SetKeystrokeTable(_Inout_ CMetasequoiaImeArray<_KEYSTROKE> *pKeystroke);
    void SetupPunctuationPair();
    // 标点表查到的字（含交替与嵌套），还没按引号与方头括号样式换字；GetPunctuation 在它之上换字。
    const WCHAR *_GetContractPunctuation(WCHAR wch);
    void CreateLanguageBarButton(DWORD dwEnable, GUID guidLangBar, _In_z_ LPCWSTR pwszDescriptionValue,
                                 _In_z_ LPCWSTR pwszTooltipValue, DWORD dwOnIconIndex, DWORD dwOffIconIndex,
                                 _Outptr_result_maybenull_ CLangBarItemButton **ppLangBarItemButton, BOOL isSecureMode);
    void SetInitialCandidateListRange();
    void InitializeMetasequoiaIMECompartment(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId);

    class XPreservedKey;
    void SetPreservedKey(const CLSID clsid, TF_PRESERVEDKEY &tfPreservedKey, _In_z_ LPCWSTR pwszDescription,
                         _Out_ XPreservedKey *pXPreservedKey);
    BOOL InitPreservedKey(_In_ XPreservedKey *pXPreservedKey, _In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId);
    BOOL CheckShiftKeyOnly(_In_ CMetasequoiaImeArray<TF_PRESERVEDKEY> *pTSFPreservedKeyTable);

    static HRESULT CompartmentCallback(_In_ void *pv, REFGUID guidCompartment);
    void PrivateCompartmentsUpdated(_In_ ITfThreadMgr *pThreadMgr);
    void KeyboardOpenCompartmentUpdated(_In_ ITfThreadMgr *pThreadMgr);
    HRESULT SetKeyboardOpenCompartment(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId, BOOL isOpen);
    void SyncPunctuationWithImeMode(_In_ ITfThreadMgr *pThreadMgr, TfClientId tfClientId, BOOL isOpen);
    void CommitCompositionOnExternalKeyboardClose();
    void ReleaseConfiguredImeModeDefense();

  private:
    struct _KEYSTROKE
    {
        UINT VirtualKey;
        UINT Modifiers;
        KEYSTROKE_FUNCTION Function;

        _KEYSTROKE()
        {
            VirtualKey = 0;
            Modifiers = 0;
            Function = FUNCTION_NONE;
        }
    };
    _KEYSTROKE _keystrokeTable[26];

    CStringRange _keystrokeBuffer;
    DWORD_PTR _caretPosition = 0;
    bool _urlMode = false;
    std::wstring _renderedPreedit;
    size_t _renderedPreeditPrefixLength = 0;

    BOOL _hasWildcardIncludedInKeystrokeBuffer;

    LANGID _langid;
    GUID _guidProfile;
    TfClientId _tfClientId;

    CMetasequoiaImeArray<_KEYSTROKE> _KeystrokeComposition;
    CMetasequoiaImeArray<_KEYSTROKE> _KeystrokeCandidate;
    CMetasequoiaImeArray<_KEYSTROKE> _KeystrokeCandidateWildcard;
    CMetasequoiaImeArray<_KEYSTROKE> _KeystrokeCandidateSymbol;
    CMetasequoiaImeArray<_KEYSTROKE> _KeystrokeSymbol;

    // Preserved key data
    class XPreservedKey
    {
      public:
        XPreservedKey();
        ~XPreservedKey();
        BOOL UninitPreservedKey(_In_ ITfThreadMgr *pThreadMgr);

      public:
        CMetasequoiaImeArray<TF_PRESERVEDKEY> TSFPreservedKeyTable;
        GUID Guid;
        LPCWSTR Description;
    };

    XPreservedKey _PreservedKey_IMEMode;
    XPreservedKey _PreservedKey_IMEMode02;
    XPreservedKey _PreservedKey_IMEMode03;
    XPreservedKey _PreservedKey_EnglishInputMode;
    XPreservedKey _PreservedKey_DoubleSingleByte;
    XPreservedKey _PreservedKey_Punctuation;

    // Punctuation data
    CMetasequoiaImeArray<CPunctuationPair> _PunctuationPair;
    CMetasequoiaImeArray<CPunctuationNestPair> _PunctuationNestPair;

    // Language bar data
    CLangBarItemButton *_pLanguageBar_IMEMode;
    CLangBarItemButton *_pLanguageBar_DoubleSingleByte;
    CLangBarItemButton *_pLanguageBar_Punctuation;

    // Compartment
    CCompartment *_pCompartmentConversion;
    CCompartmentEventSink *_pCompartmentConversionEventSink;
    CCompartmentEventSink *_pCompartmentKeyboardOpenEventSink;
    CCompartmentEventSink *_pCompartmentDoubleSingleByteEventSink;
    CCompartmentEventSink *_pCompartmentPunctuationEventSink;
    ITfThreadMgr *_pOwnerThreadMgr;
    HWND _ownerMsgWndHandle;
    CMetasequoiaIME *_pTextService;
    std::unique_ptr<msime::tsf::EngineSessionAdapter> _hostEngineAdapter;
    // 宿主会话因为词库维护被放开了，或者激活时正赶上维护没建起来；租约撤掉后由 RefreshHostSessionForDictionaryMaintenance 重建。
    bool _hostSessionAwaitsDictionaryMaintenance = false;
    BOOL _keyboardOpen;
    BOOL _keyboardOpenKnown;
    BOOL _suppressKeyboardCloseCommit;
    // After Activate applies input.default_ime_mode, Chromium (and Electron)
    // often rewrites TF_CONVERSIONMODE_* (NATIVE / SYMBOL / FULLSHAPE) while
    // focus is still on the non-editable shell. ConversionModeCompartmentUpdated
    // would then mirror those bits into OPENCLOSE and the punctuation /
    // fullwidth compartments. Defend by reasserting private state until the
    // user explicitly chooses a mode (Shift / langbar / FTB / preserved key).
    BOOL _defendConfiguredImeMode;
    BOOL _hasPendingImeModeAfterCompositionCommit;
    BOOL _pendingImeModeAfterCompositionCommit;
    std::uint32_t _trilingualCycleRequest = 0;

    // Configuration data
    BOOL _isWildcard : 1;
    BOOL _isDisableWildcardAtFirst : 1;
    BOOL _isKeystrokeSort : 1;
    BOOL _isComLessMode : 1;
    CCandidateRange _candidateListIndexRange;
    UINT _candidateListPhraseModifier;
    UINT _candidateWndWidth;

    static const int OUT_OF_FILE_INDEX = -1;
};
