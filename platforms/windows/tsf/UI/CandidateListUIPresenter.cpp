#include "../../common/CandidateSources.h"
#include "../HostServerSelection.h"
#include "../CandidateNumberDispatch.h"
#include "../../common/GameCompatProfile.h"
#include "FanyDefines.h"
#include "Globals.h"
#include "Private.h"
#include "MetasequoiaIME.h"
#include "CandidateListUIPresenter.h"
#include "../Global/CandidateUiModePolicy.h"
#include "CompositionProcessorEngine.h"
#include "MetasequoiaIMEBaseStructure.h"
#include "Define.h"
#include <algorithm>
#include <cwchar>
#include <string>
#include <utility>
#include <debugapi.h>
#include <intsafe.h>
#include <minwindef.h>
#include <winuser.h>
#include "Ipc.h"
#include "quick_phrase_cursor_pipe.h"
#include "fmt/xchar.h"
#include "../Utils/PerfTimer.h"
#include "../IPC/ReplyWaitPolicy.h"

//////////////////////////////////////////////////////////////////////
//
// CMetasequoiaIME candidate key handler methods
//
//////////////////////////////////////////////////////////////////////

const int MOVEUP_ONE = -1;
const int MOVEDOWN_ONE = 1;
const int MOVETO_TOP = 0;
const int MOVETO_BOTTOM = -1;

namespace
{
// `[game]` 诊断日志的公共部分：本次激活的游戏候选窗判定，用来经 MCP 给未知游戏归类。
std::wstring DescribeGameOverlayDecision()
{
    const auto &decision = Global::GameOverlayDecision;
    return fmt::format(
        L"process={} preferences={} overlay={} uiless={} active_uiless={} sdl2={} sdl_window={} source2={} forced={}",
        Global::current_process_name.empty() ? L"unknown" : Global::current_process_name,
        decision.preferencesRead ? L"ok" : L"unreadable", decision.enabled ? 1 : 0,
        decision.facts.hostUiLess ? 1 : 0, decision.activeFlagsUiLess ? 1 : 0, decision.facts.sdl2Loaded ? 1 : 0,
        decision.facts.sdlWindow ? 1 : 0, decision.facts.source2Loaded ? 1 : 0, Global::ForceOverlayCandidate ? 1 : 0);
}
} // namespace

//+---------------------------------------------------------------------------
//
// _HandleCandidateFinalize
//
//----------------------------------------------------------------------------

HRESULT CMetasequoiaIME::_HandleCandidateFinalize(TfEditCookie ec, _In_ ITfContext *pContext, uint64_t requestId,
                                                  const std::wstring &prefetchedText, bool spaceKey)
{
    HRESULT hr = S_OK;
    PerfTimer finalizeTimer;

    CStringRange keyStrokebuffer = _pCompositionProcessorEngine->GetKeystrokeBuffer();
    DWORD_PTR keystrokeBufLen = keyStrokebuffer.GetLength();
    DWORD_PTR candidateLen = keystrokeBufLen;
    CStringRange candidateString(keyStrokebuffer);
    const std::wstring &pendingCommitCandidate = prefetchedText;
    // 点选上屏后联想：没有组字，Server 已经在它的会话里选中，送来的文字插在光标处。
    if (!pendingCommitCandidate.empty() && !_IsComposing() && _IsPredictionVisible())
    {
        return _CommitPredictionCandidate(ec, pContext, pendingCommitCandidate);
    }
    // A host session owns the composition, and _HandleCompositionInput returns
    // before AddVirtualKey for those profiles, so the legacy keystroke buffer
    // stays empty while the user is composing. Gating the Server's reply on
    // that buffer skipped the read entirely and fell through to
    // _HandleCompleteCommitFirst, which commits whatever the composition holds
    // - the raw reading - instead of the candidate the Server had already
    // selected. _HandleCandidateFinalizeForVKReturn already asks the host
    // first; this path has to as well.
    const auto *hostEngine = _pCompositionProcessorEngine->GetHostEngineAdapter();
    const bool hostOwnsComposition = hostEngine && hostEngine->valid();
    WCHAR candidatePairedOpening = 0;
    WCHAR candidatePairedClosing = 0;

    // _pCandidateListUIPresenter would be null in uwp/metro apps
    if (nullptr == _pCandidateListUIPresenter)
    {
        // goto NoPresenter;
    }

    const bool checkedUiLessCommit = requestId == FANY_IME_UNSOLICITED_REQUEST_ID &&
                                     Global::IsUiLessMode() && SupportsCheckedUiLessSelection();
    if (candidateLen || ((hostOwnsComposition || checkedUiLessCommit) && _IsComposing()))
    {
        if (!pendingCommitCandidate.empty())
        {
            // 点选的符号候选恰好是一个左半边（如「或（）时，与按标点键一样补上右半边，光标留在两半之间。
            const WCHAR pairedClosing = _CandidateCommitPairedClosing(pendingCommitCandidate);
            std::wstring committed = pendingCommitCandidate;
            if (pairedClosing != 0)
            {
                committed.push_back(pairedClosing);
            }
            candidateString.Set(committed.c_str(), committed.length());
            PerfTimer insertTextTimer;
            hr = _InsertTextToComposition(ec, pContext, &candidateString);
            if (FAILED(hr))
            {
                hr = _AddComposingAndChar(ec, pContext, &candidateString);
            }
            if (FAILED(hr))
            {
                return hr;
            }
            // 候选窗里点选的候选是 Server 的会话选的，宿主会话还留着整段原文和候选。不丢掉的话下一个字母接着它组字，Shift 或回车还会把这段已经上屏的拼音再交出来一次（全拼：点「你好」「世界」后按 Shift 多出 nihaoshijie）。韩文汉字也是这样；Server 拒绝点注音的行，那样什么也不上屏，所以只有这样上屏的点选会走到这里。
            // 宿主会话先按文字跟着选同一个词，和空格、数字键一样一起前进，上屏后联想才会接着出来；跟不上（找不到、同形不止一个、上屏的文字不同）再丢掉它的组字。
            if (hostOwnsComposition && !_FollowServerClickInHost(pendingCommitCandidate))
            {
                (void)_CancelHostComposition();
            }

            PerfTimer completeTimer;
            _HandleCompleteCommitFirst(ec, pContext);
            _OpenCandidateCommitPair(committed.front(), pairedClosing);
            return hr;
        }

        UINT serverMsgType = Global::DataFromServerMsgType::OutofRange;
        std::wstring serverCandidateString;
        const bool hasPrefetchedServerCandidate = _TakePendingServerCandidate(&serverMsgType, &serverCandidateString);
        if (!hasPrefetchedServerCandidate)
        {
            PerfTimer pipeReadTimer;
            struct FanyImeNamedpipeDataToTsf *receivedData = TryReadDataFromServerPipeWithTimeout(requestId);
            serverMsgType = receivedData->msg_type;
            serverCandidateString = receivedData->candidate_string;
        }

        if (const auto suffix = FanyImeQuickPhraseCursorPipe::SuffixUnits(serverMsgType, false))
            return _CommitServerExactText(ec, pContext, serverCandidateString, suffix);
        if (serverMsgType == Global::DataFromServerMsgType::TransportUnavailable)
        {
            // Transport state is never candidate text.  Propagate failure so
            // the exact deferred key remains owned and is replayed only after
            // the replacement focus/session fence is ready.
            return HRESULT_FROM_WIN32(ERROR_BROKEN_PIPE);
        }
        // 只有日语方案的空格键收到导航回执才开始转换；非空格的 NavigationIgnored 与任何 OutofRange 都只保留组字，不落入下方兜底上屏原文。
        const bool japaneseSpaceKeeps = Global::JapaneseSpaceReplyKeepsComposition(
            serverMsgType, Global::InputModeScheme.load(std::memory_order_relaxed) ==
                               msime::windows::scheme::Japanese);
        switch (msime::tsf::ClassifyCandidateFinalizeNoOp(serverMsgType, spaceKey, japaneseSpaceKeeps))
        {
        case msime::tsf::CandidateFinalizeNoOp::KeepComposition:
            return hr;
        case msime::tsf::CandidateFinalizeNoOp::StartJapaneseConversion:
            _NoteJapaneseConversionStarted();
            return hr;
        case msime::tsf::CandidateFinalizeNoOp::None:
            break;
        }
        if (serverMsgType == Global::DataFromServerMsgType::Normal) // 只有正常情况下才会上屏
        {
            GlobalIme::word_for_creating_word = L"";
            _creatingWordRestoreHistory.clear();
            GlobalIme::pending_create_word_preedit.clear();
            // 宿主会话拥有组字时，空格在宿主会话里选中同一个高亮候选，和数字键一样（_HandleCandidateWorker）。以前这里只写 Server 回的文字，宿主会话从不前进：每次空格上屏的拼音都留在里面越积越长，Shift 切英文时整串上屏（打 nihao 空格、shijie 空格，再按 Shift 得到「你好世界nihaoshijie」）。
            if (hostOwnsComposition)
            {
                const HRESULT selected = _SelectHighlightedHostCandidate(ec, pContext, serverMsgType, &serverCandidateString);
                if (selected != S_FALSE)
                {
                    return selected;
                }
            }
            // 空格、数字或回车选中的符号候选恰好是一个左半边时补上右半边，上屏之后再记下这一对并移回光标（见函数末尾）。
            candidatePairedClosing = _CandidateCommitPairedClosing(serverCandidateString);
            if (candidatePairedClosing != 0)
            {
                candidatePairedOpening = serverCandidateString.front();
                serverCandidateString.push_back(candidatePairedClosing);
            }
            candidateString.Set(serverCandidateString.c_str(), serverCandidateString.length());
            PerfTimer insertTextTimer;
            hr = _InsertTextToComposition(ec, pContext, &candidateString);
            if (FAILED(hr))
            {
                hr = _AddComposingAndChar(ec, pContext, &candidateString);
            }
            if (FAILED(hr))
            {
                return hr;
            }
            // 候选窗和宿主会话对不上，上屏的是 Server 回的文字；宿主会话里的这段原文就丢掉，不让它在之后的 Shift 或回车时再出现。
            if (hostOwnsComposition)
            {
                (void)_CancelHostComposition();
            }
        }
        // 空格、数字上屏的是释义（Tab 预选的释义列、Ctrl+Enter 的释义页）：Server 已经取消了组字，回复是要原样上屏的完整文本，不补成对标点。以前这里没有这个分支，回复落到下面直接结束组字，上屏的是组字里原有的文字而不是释义。宿主会话拥有组字时，数字不经过这里，由 _HandleCandidateWorker 先读同一种回复。
        else if (serverMsgType == Global::DataFromServerMsgType::CommitExactText)
        {
            return _CommitServerExactText(ec, pContext, serverCandidateString);
        }
        /* 处理造词的逻辑 */
        else if (serverMsgType == Global::DataFromServerMsgType::NeedToCreateWord)
        {
            // 空格只选中了一段：宿主会话同样选中这一段，组字显示「已选汉字 + 剩下的拼音」。以前宿主会话没有前进，组字又显示成整段拼音（选了「你好」后是「你好nihaoshijie」），Shift 时已选的「你好」也丢了。下面按 Server 回的剩余原文重建按键缓冲的写法只对没有宿主会话的旧处理器有意义。回复是「剩下的原文\t已选的词段\t预编辑」，选哪个词由 _SelectHighlightedHostCandidate 从中取出（ServerSelectedPiece）；以前把整条载荷当作候选文字去找，永远找不到，宿主会话于是从不跟着前进。
            if (hostOwnsComposition)
            {
                const HRESULT selected = _SelectHighlightedHostCandidate(ec, pContext, serverMsgType, &serverCandidateString);
                if (selected != S_FALSE)
                {
                    return selected;
                }
            }
            std::wstring data = serverCandidateString;
            const size_t separator = data.find(L'\t');
            if (separator != std::wstring::npos)
            {
                std::wstring remainingRawInput = data.substr(0, separator);
                std::wstring rest = data.substr(separator + 1);
                const size_t secondSeparator = rest.find(L'\t');
                std::wstring curWord;
                std::wstring displayPreedit;
                if (secondSeparator == std::wstring::npos)
                {
                    curWord = rest;
                }
                else
                {
                    curWord = rest.substr(0, secondSeparator);
                    displayPreedit = rest.substr(secondSeparator + 1);
                }
                const std::wstring previousWord = GlobalIme::word_for_creating_word;
                GlobalIme::word_for_creating_word = curWord;
                if (GlobalSettings::getTsfPreeditStyle() == GlobalSettings::TsfPreeditStyle::Pinyin)
                {
                    GlobalIme::pending_create_word_preedit = displayPreedit;
                }
                else
                {
                    GlobalIme::pending_create_word_preedit.clear();
                }
                CCompositionProcessorEngine *pCompositionProcessorEngine = nullptr;
                pCompositionProcessorEngine = _pCompositionProcessorEngine;
                const std::wstring previousRaw = pCompositionProcessorEngine->GetKeystrokeBuffer().ToWString();
                if (previousRaw.size() >= remainingRawInput.size() &&
                    previousRaw.compare(previousRaw.size() - remainingRawInput.size(), remainingRawInput.size(),
                                        remainingRawInput) == 0)
                {
                    const size_t consumedLength = previousRaw.size() - remainingRawInput.size();
                    if (consumedLength > 0)
                        _creatingWordRestoreHistory.push_back(
                            {std::string(previousRaw.begin(), previousRaw.begin() + consumedLength), previousWord});
                }

                DWORD_PTR vKeyLen = pCompositionProcessorEngine->GetVirtualKeyLength();

                for (DWORD_PTR i = 0; i < vKeyLen; i++)
                {
                    DWORD_PTR curVkeyLen = pCompositionProcessorEngine->GetVirtualKeyLength();
                    if (curVkeyLen)
                    {
                        pCompositionProcessorEngine->RemoveVirtualKey(curVkeyLen - 1);
                    }
                }
                for (DWORD_PTR i = 0; i < remainingRawInput.length(); i++)
                {
                    pCompositionProcessorEngine->AddVirtualKey(remainingRawInput[i]);
                }

                if (pCompositionProcessorEngine->GetVirtualKeyLength())
                {
                    // 更新后的候选页可能已经先到达 UI 线程，重建预编辑时保留这张页。
                    _HandleCompositionInputWorker(pCompositionProcessorEngine, ec, pContext,
                                                  FANY_IME_NO_REQUEST_ID, checkedUiLessCommit);
                }
                else
                {
                    GlobalIme::pending_create_word_preedit.clear();
                    _HandleCancel(ec, pContext);
                }
            }
            return hr;
        }
    }

NoPresenter:

    PerfTimer completeTimer;
    _HandleCompleteCommitFirst(ec, pContext);
    _OpenCandidateCommitPair(candidatePairedOpening, candidatePairedClosing);

    return hr;
}

//+---------------------------------------------------------------------------
//
// _CommitServerExactText
//
//----------------------------------------------------------------------------

HRESULT CMetasequoiaIME::_CommitServerExactText(TfEditCookie ec, _In_ ITfContext *pContext, const std::wstring &text,
                                                     std::optional<std::size_t> cursorSuffix)
{
    GlobalIme::word_for_creating_word = L"";
    _creatingWordRestoreHistory.clear();
    GlobalIme::pending_create_word_preedit.clear();
    // Server 取消了它的组字；TIP 的宿主会话还留着同一段拼音和候选，不丢掉的话下一个字母会接着它组字。
    (void)_CancelHostComposition();
    if (cursorSuffix) return _CommitTextWithCursor(ec, pContext, text, *cursorSuffix);
    if (!text.empty())
    {
        CStringRange exactText;
        exactText.Set(text.c_str(), text.length());
        HRESULT hr = _InsertTextToComposition(ec, pContext, &exactText);
        if (FAILED(hr))
        {
            hr = _AddComposingAndChar(ec, pContext, &exactText);
        }
        if (FAILED(hr))
        {
            return hr;
        }
    }
    _HandleCompleteCommitFirst(ec, pContext);
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// _HandleCandidateFinalizeForVKReturn
//
//----------------------------------------------------------------------------

HRESULT CMetasequoiaIME::_HandleCandidateFinalizeForVKReturn(TfEditCookie ec, _In_ ITfContext *pContext)
{
    if (auto *host = _pCompositionProcessorEngine->GetHostEngineAdapter(); host && host->valid())
        return _HandleHostRawCommit(ec, pContext);
    HRESULT hr = S_OK;
    WCHAR committedLastChar = 0;

    CStringRange keyStrokebuffer = _pCompositionProcessorEngine->GetKeystrokeBuffer();

    // While a word is being created the preedit is 已选汉字 + 剩余原始输入 (see
    // _HandleCompositionInputWorker); the keystroke buffer only holds the
    // remaining raw part. Enter commits what the preedit shows, so the
    // already selected prefix has to be committed with it. Clearing here
    // matches the Normal branch of _HandleCandidateFinalize and mirrors the
    // Server, which drops its own creating_word state when the candidate
    // presenter teardown below sends HideCandidateWnd.
    const std::wstring commitText = GlobalIme::word_for_creating_word + keyStrokebuffer.ToWString();
    GlobalIme::word_for_creating_word.clear();
    GlobalIme::pending_create_word_preedit.clear();

    DWORD_PTR candidateLen = commitText.length();
    CStringRange candidateString;
    candidateString.Set(commitText.c_str(), candidateLen);

    if (nullptr == _pCandidateListUIPresenter)
    {
        // goto NoPresenter;
    }

    if (candidateLen)
    {
        hr = _AddComposingAndChar(ec, pContext, &candidateString);

        if (FAILED(hr))
        {
            return hr;
        }

        committedLastChar = candidateString.Get()[candidateLen - 1];
    }

NoPresenter:

    _HandleComplete(ec, pContext);

    // OnTestKeyDown invalidates the shadow for VK_RETURN because Enter usually
    // moves the caret or changes the host document. This Enter was consumed by
    // the IME, however, and committed the raw composition without moving the
    // caret. Preserve the actual last committed character for shallow text
    // stores, which cannot reliably expose it via GetText when the next smart
    // punctuation edit session runs.
    if (committedLastChar != 0)
    {
        _smartPunctuationShadowChar = committedLastChar;
        _smartPunctuationShadowValid = true;
    }

    return hr;
}

//+---------------------------------------------------------------------------
//
// _HandleCandidateConvert
//
//----------------------------------------------------------------------------

HRESULT CMetasequoiaIME::_HandleCandidateConvert(TfEditCookie ec, _In_ ITfContext *pContext, uint64_t requestId,
                                                 const std::wstring &prefetchedText)
{
    return _HandleCandidateWorker(ec, pContext, requestId, prefetchedText);
}

//+---------------------------------------------------------------------------
//
// _HandleCandidateWorker
//
//----------------------------------------------------------------------------

HRESULT CMetasequoiaIME::_HandleCandidateWorker(TfEditCookie ec, _In_ ITfContext *pContext, uint64_t requestId,
                                                const std::wstring &prefetchedText, bool localSlotSelected)
{
    HRESULT hrReturn = E_FAIL;
    DWORD_PTR candidateLen = 0;
    const WCHAR *pCandidateString = nullptr;
    CStringRange candidateString;

    if (nullptr == _pCandidateListUIPresenter && !SupportsQuickPhraseCursor())
    {
        hrReturn = S_OK;
        goto Exit;
    }

    candidateLen = _pCandidateListUIPresenter ? _pCandidateListUIPresenter->_GetSelectedCandidateString(&pCandidateString) : 0;
    if (0 == candidateLen && !SupportsQuickPhraseCursor())
    {
        hrReturn = S_FALSE;
        goto Exit;
    }

    candidateString.Set(pCandidateString, candidateLen);

    if (auto *host = _pCompositionProcessorEngine->GetHostEngineAdapter(); host && host->valid())
    {
        // 数字在预选的释义列（Tab）或 Ctrl+Enter 的释义页上是上屏释义：Server 已经取消了自己的组字，回 CommitExactText。宿主会话不知道这两种状态，所以先读这个键的回复；读不到（不中断管道，和 _HandleConversionKey 一样）或是别的回复时，照旧向宿主会话选词。以前这里不读回复，上屏的是宿主会话的候选而不是释义，Server 记下的上屏文字也和文档不一致。
        if (requestId != FANY_IME_NO_REQUEST_ID)
        {
            // Server 一定会回这个键，回复又决定上屏哪个词，只等第一级的 100ms 不够：CPU 被占满时回复晚到，读不到就什么也不上屏，Server 那边却已经选过了（#10826）。等到第二级上限，仍不拆管道。
            const FanyImeNamedpipeDataToTsf *reply =
                TryReadDataFromServerPipeWithTimeout(requestId, /*abortTransportOnTimeout=*/false, msime::windows::tsf::kServerReplyStallBudgetMs);
            if (const auto suffix = FanyImeQuickPhraseCursorPipe::SuffixUnits(reply->msg_type, false))
                return _CommitServerExactText(ec, pContext, reply->candidate_string, suffix);
            if (reply->msg_type == Global::DataFromServerMsgType::CommitExactText)
            {
                const std::wstring exactText(reply->candidate_string);
                return _CommitServerExactText(ec, pContext, exactText);
            }
            // 数字选中的是哪个词以 Server 的回复为准：候选窗是它画的，用户数的编号也是数在它那一份上。整段上屏（Normal）、只选一段（NeedToCreateWord）和什么都没选（NavigationIgnored）都算，宿主会话照着回复选，不再按自己那一页的位置选。以前只认 Normal，只选一段的回复退回宿主会话这一页上按键位置的那一项：鼠标滚轮翻过页、或两个会话的顺序已经分开时，那是另一个词。双拼的长读音翻几页之后多是只消耗前一段读音的短词，所以越翻越容易上屏错的词。
            if (msime::tsf::ServerReplyDecidesSelection(reply->msg_type))
            {
                const std::wstring serverReply(reply->candidate_string);
                const HRESULT selected = msime::tsf::CompleteServerCandidateSelection(reply->msg_type, S_OK, [&] {
                    return _SelectHighlightedHostCandidate(ec, pContext, reply->msg_type, &serverReply);
                });
                // 宿主会话里找不到这个词（同形的不止一个、繁体输出下文字对不上）时，和空格一样写 Server 已经上屏的文字并丢掉宿主会话的组字：Server 的会话已经清空，什么都不写的话文档里少了这个词，两边的组字也从此分开。
                if (selected == S_FALSE && reply->msg_type == Global::DataFromServerMsgType::Normal && !serverReply.empty())
                    return _CommitServerExactText(ec, pContext, serverReply);
                return selected;
            }
        }
        // 读不到回复时才按宿主会话这一页上按键位置的那一项选；按键位置超出了宿主会话这一页就什么都不选。Never turn a stale/failed host selection into a legacy text commit.
        if (!localSlotSelected) return S_FALSE;
        return _SelectHighlightedHostCandidate(ec, pContext);
    }

    hrReturn = _HandleCandidateFinalize(ec, pContext, requestId, prefetchedText);

Exit:
    return hrReturn;
}

//+---------------------------------------------------------------------------
//
// _SelectHighlightedHostCandidate
//
//----------------------------------------------------------------------------

HRESULT CMetasequoiaIME::_SelectHighlightedHostCandidate(TfEditCookie ec, _In_ ITfContext *pContext,
                                                         UINT serverMsgType, _In_opt_ const std::wstring *serverReply)
{
    auto *host = _pCompositionProcessorEngine ? _pCompositionProcessorEngine->GetHostEngineAdapter() : nullptr;
    if (!host || !host->valid() || !_pCandidateListUIPresenter) return S_FALSE;
    std::string viewRaw, error;
    msime::tsf::EngineResult view;
    CCandidateListItem displayed;
    if (!_pCandidateListUIPresenter->_GetSelectedEngineCandidate(&displayed) ||
        !host->view(&viewRaw, &error) ||
        !msime::tsf::EngineSessionAdapter::parse_result(viewRaw, &view, &error) ||
        !displayed.MatchesEngineView(view.view.session, view.view.generation))
        return S_FALSE;
    // 上屏哪个词由 Server 的回复决定，再按文字到宿主会话里唯一匹配着选中（选中是为了让宿主会话跟着前进，见 2026-10-16 的笔记）。候选窗是 Server 画的，用户看见和选中的就是它那一份；TIP 的宿主会话是另一个引擎会话，两边的列表会不同步，无论照抄下标还是拿本地列表自己的文字去找，上屏的都可能是用户没看见的那一个。回复里这次选的那段文字由 ServerSelectedPiece 取出：整段上屏的文字要减掉已经暂存的词段，只选一段的回复是带制表符的载荷。`serverReply` 为空（没有回复可读）时才退回本地高亮项的文字，那是旧行为。
    const std::wstring shown = serverReply ? *serverReply : displayed._ItemString.ToWString();
    std::string text;
    if (!shown.empty())
    {
        const int textSize = WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, shown.data(),
                                                 static_cast<int>(shown.size()), nullptr, 0, nullptr, nullptr);
        if (textSize <= 0) return S_FALSE;
        text.assign(static_cast<size_t>(textSize), '\0');
        if (WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, shown.data(), static_cast<int>(shown.size()),
                                text.data(), textSize, nullptr, nullptr) != textSize)
            return S_FALSE;
    }
    const std::string target =
        serverReply ? msime::tsf::ServerSelectedPiece({serverMsgType, text}, view.view.phrase_prefix) : text;
    if (target.empty()) return S_FALSE;
    // 先在宿主会话的当前页上找，找不到再到这一代的完整候选列表里找（滚轮只翻了 Server 那一页时，用户选的词在宿主会话里不在当前页上），都只认唯一的一个；同形的不止一个时不猜，交给调用方的兜底路径。
    // 占位席位（云的「☁」、旧数据里的 AI 行）占着一格和一个编号，却不是候选。引擎对它们「什么都不做但算处理过」（`crates/engine/src/session/commit.rs`，#6888），这里必须给出同样的结果：返回 S_OK 把按键吃掉，组字原样留着。退回 S_FALSE 会被调用方当成选择失败，于是去写 Server 的文字并丢掉宿主会话的组字——按一下云席位的数字键，整串拼音就被原样吐进文档了。
    std::string raw;
    switch (msime::tsf::SelectHostCandidateByText(*host, view.view, target, &raw, &error))
    {
    case msime::tsf::HostSelectionOutcome::PendingSeat:
        return S_OK;
    case msime::tsf::HostSelectionOutcome::Refused:
        return S_FALSE;
    case msime::tsf::HostSelectionOutcome::Selected:
        break;
    }
    return _ApplySelectedHostCandidate(ec, pContext, raw);
}

HRESULT CMetasequoiaIME::_SelectUiLessCandidate(TfEditCookie ec, ITfContext *pContext,
                                               const msime::tsf::UiLessCandidateSelection &candidate)
{
    if (const auto *remote = std::get_if<FanyImeUiLessSelection::Request>(&candidate))
        return SendCheckedUiLessSelection(*remote) ? S_OK : S_FALSE;
    auto *engine = GetCompositionProcessorEngine();
    auto *host = engine ? engine->GetHostEngineAdapter() : nullptr;
    std::string raw;
    if (!host || !host->select_checked(std::get<msime::tsf::EngineCandidateIdentity>(candidate), &raw, nullptr))
        return S_FALSE;
    return _ApplySelectedHostCandidate(ec, pContext, raw);
}

HRESULT CMetasequoiaIME::_ApplySelectedHostCandidate(TfEditCookie ec, ITfContext *pContext,
                                                    const std::string &raw)
{
    std::string error;
    msime::tsf::EngineResult selected;
    if (!msime::tsf::EngineSessionAdapter::parse_result(raw, &selected, &error))
        return S_FALSE;
    if (selected.has_commit && selected.commit_cursor_suffix)
        return _ApplyHostCompositionResult(ec, pContext, selected);
    if (selected.has_commit && !selected.commit.empty())
    {
        const int n = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, selected.commit.data(),
                                          static_cast<int>(selected.commit.size()), nullptr, 0);
        std::wstring commit(static_cast<size_t>(n > 0 ? n : 0), L'\0');
        if (n > 0) MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, selected.commit.data(),
                                       static_cast<int>(selected.commit.size()), commit.data(), n);
        // 和空格、回车、点选一样：数字选中的符号候选恰好是一个左半边时补上右半边，上屏之后记下这一对并把光标移回两半之间。
        const WCHAR pairedClosing = _CandidateCommitPairedClosing(commit);
        const WCHAR pairedOpening = pairedClosing != 0 ? commit.front() : L'\0';
        if (pairedClosing != 0)
        {
            commit.push_back(pairedClosing);
        }
        CStringRange selectedText;
        selectedText.Set(commit.c_str(), commit.size());
        const HRESULT hr = _AddCharAndFinalize(ec, pContext, &selectedText);
        if (FAILED(hr))
        {
            _DeleteCandidateList(FALSE, pContext);
            return hr;
        }
        // 选中的词写进组字范围后要结束组字。以前数字选词只关候选列表，TSF 组字还罩在刚上屏的词上，下一个字母开始的新组字把它整段替换掉：打 pingguo 按 1 得到「苹果」，再按 n 只剩「n」。真机上 WPF 文本框里复现，2026-09-12 的 005d8820b7 引入。
        _smartPunctuationShadowChar = commit.back();
        _smartPunctuationShadowValid = true;
        _HandleCompleteCommitFirst(ec, pContext);
        // 移回光标的是合成给应用的左方向键，要在组字结束之后再发，否则它落在还开着的组字里。
        _OpenCandidateCommitPair(pairedOpening, pairedClosing);
        return hr;
    }
    if (selected.handled)
        return _HandleCompositionInputWorker(_pCompositionProcessorEngine, ec, pContext, FANY_IME_NO_REQUEST_ID);
    return S_FALSE;
}

//+---------------------------------------------------------------------------
//
// _HandleCandidateArrowKey
//
//----------------------------------------------------------------------------

HRESULT CMetasequoiaIME::_HandleCandidateArrowKey( //
    TfEditCookie ec,                               //
    _In_ ITfContext *pContext,                     //
    _In_ KEYSTROKE_FUNCTION keyFunction,           //
    uint64_t requestId                             //
)
{
    ec;
    pContext;

    if (_pCandidateListUIPresenter == nullptr)
    {
        return S_OK;
    }

    if (auto *host = _pCompositionProcessorEngine->GetHostEngineAdapter(); host && host->valid())
    {
        // Home 键分两段（MSIME_FIRST_CANDIDATE_OR_HOME）：高亮不在首选时回到首选，已在首选时把光标移到输入串开头。宿主会话没接时照旧交给下面的旧候选列表。
        HRESULT home = S_OK;
        if (keyFunction == FUNCTION_MOVE_PAGE_TOP && _HandleHostHomeKey(ec, pContext, requestId, &home))
            return home;
        uint32_t command = UINT32_MAX;
        switch (keyFunction)
        {
        case FUNCTION_MOVE_PAGE_UP: command = MSIME_PREVIOUS_PAGE; break;
        case FUNCTION_MOVE_PAGE_DOWN: command = MSIME_NEXT_PAGE; break;
        case FUNCTION_MOVE_PAGE_BOTTOM: command = MSIME_LAST_CANDIDATE; break;
        case FUNCTION_MOVE_UP: command = MSIME_PREVIOUS_CANDIDATE; break;
        case FUNCTION_MOVE_DOWN: command = MSIME_NEXT_CANDIDATE; break;
        default: break;
        }
        if (command != UINT32_MAX)
        {
            std::string raw, error;
            if (host->command(command, &raw, &error))
            {
                msime::tsf::EngineResult result;
                if (msime::tsf::EngineSessionAdapter::parse_result(raw, &result, &error) && result.handled)
                {
                    // Rebuild the presenter from the authoritative Engine view;
                    // the legacy presenter does not know the Engine page or
                    // selection after a host dispatch.
                    return _HandleCompositionInputWorker(_pCompositionProcessorEngine, ec, pContext, requestId);
                }
            }
        }
    }

    if (Global::IsUiLessMode() && _pCandidateListUIPresenter->_ConsumeUiLessCompositionReply(requestId))
    {
        return S_OK;
    }

    if ((keyFunction == FUNCTION_MOVE_PAGE_UP) || (keyFunction == FUNCTION_MOVE_PAGE_DOWN) ||
        (keyFunction == FUNCTION_MOVE_PAGE_TOP) || (keyFunction == FUNCTION_MOVE_PAGE_BOTTOM))
    {
        if (_pCandidateListUIPresenter->_GetCount() <= 1)
        {
            return S_OK;
        }
    }

    _pCandidateListUIPresenter->AdviseUIChangedByArrowKey(keyFunction);

    return S_OK;
}

//+---------------------------------------------------------------------------
//
// _HandleCandidateSelectByNumber
//
//----------------------------------------------------------------------------

HRESULT CMetasequoiaIME::_HandleCandidateSelectByNumber(TfEditCookie ec, _In_ ITfContext *pContext, _In_ UINT uCode,
                                                        WCHAR wch, uint64_t requestId,
                                                        const std::wstring &prefetchedText)
{
    if (_pCandidateListUIPresenter)
    {
        // 宿主会话的真实一页按键的位置选，再由 _HandleCandidateWorker 向宿主会话选词；最小镜像只选第一项，上屏的候选来自 Server 的选词回复。
        const int iSelectAsNumber = _pCompositionProcessorEngine->GetCandidateListIndexRange()->GetIndex(
            uCode, wch, _pCandidateListUIPresenter->_HoldsEnginePage());
        // 包括键位超出本地分页槽数的情形：请求既已发出，仍读取 Server 的选择或无动作回执。
        return msime::tsf::DispatchCandidateNumber(iSelectAsNumber, _pCandidateListUIPresenter->_HoldsEnginePage(),
            requestId != FANY_IME_NO_REQUEST_ID, S_FALSE,
            [&](int slot) { return _pCandidateListUIPresenter->_SetSelectionInPage(slot); },
            [&] { return _HandleCandidateConvert(ec, pContext, requestId, prefetchedText); },
            [&] { return _HandleCandidateWorker(ec, pContext, requestId, prefetchedText, /*localSlotSelected=*/false); });
    }

    return S_FALSE;
}

//////////////////////////////////////////////////////////////////////
//
// CCandidateListUIPresenter class
//
//////////////////////////////////////////////////////////////////////

//+---------------------------------------------------------------------------
//
// ctor
//
//----------------------------------------------------------------------------

CCandidateListUIPresenter::CCandidateListUIPresenter(_In_ CMetasequoiaIME *pTextService, KEYSTROKE_CATEGORY Category,
                                                     _In_ CCandidateRange *pIndexRange, BOOL hideWindow)
    : CTfTextLayoutSink(pTextService), _candidateState(pIndexRange)
{
    _pIndexRange = pIndexRange;

    _Category = Category;

    _updatedFlags = 0;

    _uiElementId = (DWORD)-1;
    _isShowMode = TRUE;       // store return value from BeginUIElement
    _hideWindow = hideWindow; // Hide window flag from [Configuration] CandidateList.Phrase.HideWindow

    _pTextService = pTextService;
    _pTextService->AddRef();

    _refCount = 1;
    _candidateUiSessionActive = FALSE;
    _candidateWindowVisible = FALSE;
    _asyncCleanupPending = FALSE;
    _lastUiLessCandidatePage.clear();
    _lastUiLessGeneration = 0;
    _serverUiLessPage = 0;
    _serverUiLessFocus = 0;
}

//+---------------------------------------------------------------------------
//
// dtor
//
//----------------------------------------------------------------------------

CCandidateListUIPresenter::~CCandidateListUIPresenter()
{
    _EndCandidateList();
    _pTextService->Release();
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::IUnknown::QueryInterface
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::QueryInterface(REFIID riid, _Outptr_ void **ppvObj)
{
    if (CTfTextLayoutSink::QueryInterface(riid, ppvObj) == S_OK)
    {
        return S_OK;
    }

    if (ppvObj == nullptr)
    {
        return E_INVALIDARG;
    }

    *ppvObj = nullptr;

    if (IsEqualIID(riid, IID_ITfUIElement) || IsEqualIID(riid, IID_ITfCandidateListUIElement))
    {
        *ppvObj = (ITfCandidateListUIElement *)this;
    }
    else if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_ITfCandidateListUIElementBehavior))
    {
        *ppvObj = (ITfCandidateListUIElementBehavior *)this;
    }
    else if (IsEqualIID(riid, __uuidof(ITfIntegratableCandidateListUIElement)))
    {
        *ppvObj = (ITfIntegratableCandidateListUIElement *)this;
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
// ITfCandidateListUIElement::IUnknown::AddRef
//
//----------------------------------------------------------------------------

STDAPI_(ULONG) CCandidateListUIPresenter::AddRef()
{
    CTfTextLayoutSink::AddRef();
    return ++_refCount;
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::IUnknown::Release
//
//----------------------------------------------------------------------------

STDAPI_(ULONG) CCandidateListUIPresenter::Release()
{
    CTfTextLayoutSink::Release();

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
// ITfCandidateListUIElement::ITfUIElement::GetDescription
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::GetDescription(BSTR *pbstr)
{
    if (pbstr)
    {
        *pbstr = SysAllocString(L"Cand");
    }
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::ITfUIElement::GetGUID
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::GetGUID(GUID *pguid)
{
    *pguid = Global::MetasequoiaIMEGuidCandUIElement;
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::ITfUIElement::Show
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::Show(BOOL showCandidateWindow)
{
    if (showCandidateWindow)
    {
        if (_hideWindow || !_isShowMode)
        {
            _candidateWindowVisible = FALSE;
        }
        else
        {
            _MoveWindowToTextExt();
            if (_candidateUiSessionActive)
            {
                UpdateCandidateUiSession();
            }
            else
            {
                BeginCandidateUiSession();
            }
            _candidateWindowVisible = TRUE;
        }
    }
    else
    {
        _candidateWindowVisible = FALSE;
        _updatedFlags = TF_CLUIE_SELECTION | TF_CLUIE_CURRENTPAGE;
        _UpdateUIElement();
    }
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::ITfUIElement::IsShown
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::IsShown(BOOL *pIsShow)
{
    if (_isShowMode)
    {
        *pIsShow = _candidateWindowVisible;
    }
    else
    {
        // Host-drawn: report visible while the UI element is alive and has data.
        *pIsShow = (_uiElementId != static_cast<DWORD>(-1)) && (_candidateState.GetCount() > 0);
    }
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::GetUpdatedFlags
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::GetUpdatedFlags(DWORD *pdwFlags)
{
    *pdwFlags = _updatedFlags;
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::GetDocumentMgr
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::GetDocumentMgr(ITfDocumentMgr **ppdim)
{
    *ppdim = nullptr;

    if (_pTextService == nullptr)
    {
        return E_FAIL;
    }

    ITfThreadMgr *pThreadMgr = _pTextService->_GetThreadMgr();
    if (pThreadMgr == nullptr)
    {
        return E_FAIL;
    }

    if (FAILED(pThreadMgr->GetFocus(ppdim)) || (*ppdim == nullptr))
    {
        return E_FAIL;
    }
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::GetCount
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::GetCount(UINT *pCandidateCount)
{
    *pCandidateCount = _candidateState.GetCount();
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::GetSelection
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::GetSelection(UINT *pSelectedCandidateIndex)
{
    *pSelectedCandidateIndex = _candidateState.GetSelection();
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::GetString
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::GetString(UINT uIndex, BSTR *pbstr)
{
    if (uIndex >= _candidateState.GetCount())
    {
        return E_FAIL;
    }

    DWORD candidateLen = 0;
    const WCHAR *pCandidateString = nullptr;

    candidateLen = _candidateState.GetCandidateString(static_cast<int>(uIndex), &pCandidateString);

    *pbstr = (candidateLen == 0) ? nullptr : SysAllocStringLen(pCandidateString, candidateLen);

    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::GetPageIndex
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::GetPageIndex(UINT *pIndex, UINT uSize, UINT *puPageCnt)
{
    return _candidateState.GetPageIndex(pIndex, uSize, puPageCnt);
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::SetPageIndex
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::SetPageIndex(UINT *pIndex, UINT uPageCnt)
{
    return _candidateState.SetPageIndex(pIndex, uPageCnt);
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElement::GetCurrentPage
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::GetCurrentPage(UINT *puPage)
{
    return _candidateState.GetCurrentPage(puPage);
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElementBehavior::SetSelection
// It is related of the mouse clicking behavior upon the suggestion window
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::SetSelection(UINT nIndex)
{
    _uiLessSelection.reset();
    if (nIndex >= _candidateState.GetCount())
    {
        // 即使应用忽略错误后仍调用 Finalize，也不确认之前的高亮项。
        if (!_isShowMode) _uiLessSelection.emplace();
        return E_INVALIDARG;
    }
    _candidateState.SetSelectionSilently(nIndex);

    if (!_isShowMode && _pTextService)
        _uiLessSelection = msime::tsf::UiLessCandidateSnapshot{
            _CaptureUiLessSelection(_candidateState.GetSelection()), _pTextService->_CaptureFocusSessionToken(),
            _pTextService->_CaptureCompositionEpoch()};
    return S_OK;
}

std::optional<msime::tsf::UiLessCandidateSelection> CCandidateListUIPresenter::_CaptureUiLessSelection(UINT row) const
{
    if (auto local = _candidateState.GetEngineIdentity(row))
        return msime::tsf::UiLessCandidateSelection{std::move(*local)};
    auto *engine = _pTextService ? _pTextService->GetCompositionProcessorEngine() : nullptr;
    auto *host = engine ? engine->GetHostEngineAdapter() : nullptr;
    if ((host && host->valid()) || !_serverUiLessPage || !_serverUiLessFocus ||
        row >= _candidateState.GetCount())
        return std::nullopt;
    return msime::tsf::UiLessCandidateSelection{
        FanyImeUiLessSelection::Request{_serverUiLessPage, row, _serverUiLessFocus}};
}

std::optional<msime::tsf::UiLessCandidateSnapshot>
CCandidateListUIPresenter::_CaptureUiLessDigitSelection(UINT code) const
{
    if (!_pTextService || _asyncCleanupPending)
        return std::nullopt;
    // 断线尚未清掉已发布页时也要保留它的身份，避免重连后把原键交给新页。
    return msime::tsf::CaptureUiLessDigit(!_isShowMode,
        _candidateState.HoldsEnginePage() || _serverUiLessPage != 0 || SupportsCheckedUiLessSelection(), code,
        _pTextService->_CaptureFocusSessionToken(), _pTextService->_CaptureCompositionEpoch(),
        [&](std::size_t slot) -> std::optional<msime::tsf::UiLessCandidateSelection> {
            const auto row = _candidateState.GetCandidateIndexInPage(static_cast<int>(slot));
            return row ? _CaptureUiLessSelection(*row) : std::nullopt;
        });
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElementBehavior::Finalize
// It is related of the mouse clicking behavior upon the suggestion window
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::Finalize(void)
{
    _CandidateChangeNotification(CAND_ITEM_SELECT);
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfCandidateListUIElementBehavior::Abort
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::Abort(void)
{
    _RequestCancelComposition();
    _EndCandidateList();
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfIntegratableCandidateListUIElement::SetIntegrationStyle
// To show candidateNumbers on the suggestion window
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::SetIntegrationStyle(GUID guidIntegrationStyle)
{
    return (guidIntegrationStyle == GUID_INTEGRATIONSTYLE_SEARCHBOX) ? S_OK : E_NOTIMPL;
}

//+---------------------------------------------------------------------------
//
// ITfIntegratableCandidateListUIElement::GetSelectionStyle
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::GetSelectionStyle(_Out_ TfIntegratableCandidateListSelectionStyle *ptfSelectionStyle)
{
    *ptfSelectionStyle = STYLE_ACTIVE_SELECTION;
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfIntegratableCandidateListUIElement::OnKeyDown
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::OnKeyDown(_In_ WPARAM wParam, _In_ LPARAM lParam, _Out_ BOOL *pIsEaten)
{
    wParam;
    lParam;

    *pIsEaten = TRUE;
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfIntegratableCandidateListUIElement::ShowCandidateNumbers
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::ShowCandidateNumbers(_Out_ BOOL *pIsShow)
{
    *pIsShow = TRUE;
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// ITfIntegratableCandidateListUIElement::FinalizeExactCompositionString
//
//----------------------------------------------------------------------------

STDAPI CCandidateListUIPresenter::FinalizeExactCompositionString()
{
    return E_NOTIMPL;
}

//+---------------------------------------------------------------------------
//
// _StartCandidateList
//
//----------------------------------------------------------------------------

HRESULT CCandidateListUIPresenter::_StartCandidateList(TfClientId tfClientId, _In_ ITfDocumentMgr *pDocumentMgr,
                                                       _In_ ITfContext *pContextDocument, TfEditCookie ec,
                                                       _In_ ITfRange *pRangeComposition, UINT wndWidth)
{
    pDocumentMgr;
    tfClientId;
    pContextDocument;
    wndWidth;

    HRESULT hr = E_FAIL;

    // 诊断日志的开关要等 Server 推来配置帧才打开，晚于 ActivateEx，所以判定结果留到这次激活第一次开始组字时再写。
    if (!Global::GameOverlayDecision.logged && Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
    {
        Global::GameOverlayDecision.logged = true;
        QueueTsfDiagnosticLog(L"[game] " + DescribeGameOverlayDecision());
    }

    if (FAILED(_StartLayout(pContextDocument, ec, pRangeComposition)))
    {
        if (Global::ForceOverlayCandidate && Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            QueueTsfDiagnosticLog(L"[game] _StartLayout failed, candidate window not shown process=" +
                                  Global::current_process_name);
        }
        goto Exit;
    }

    BeginUIElement();
    _candidateWindowVisible = FALSE;

    {
        // 测量放在独立的块里：上面的失败路径直接 goto Exit，跨过带初始化的局部变量不是合法代码。
        RECT rcTextExt;
        POINT anchor;
        const HRESULT measureHr = _GetTextExt(&rcTextExt, &anchor);
        if (SUCCEEDED(measureHr))
        {
            Global::Point[0] = anchor.x;
            Global::Point[1] = anchor.y;
            _LayoutChangeNotification(&rcTextExt);
            if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
            {
                QueueTsfDiagnosticLog(fmt::format(L"[candidate-layout] composition start anchor={},{} usable={}",
                                                  anchor.x, anchor.y, anchor.y == Global::INVALID_Y ? 0 : 1));
            }
        }
        else if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            // 失败时不写锚点，沿用上一次组字的位置；报告里要和「量到空 extent」分开看。
            QueueTsfDiagnosticLog(fmt::format(L"[candidate-layout] composition start measurement failed hr=0x{:08X}",
                                              static_cast<unsigned>(measureHr)));
        }
    }

    hr = S_OK;

Exit:
    if (FAILED(hr))
    {
        _EndCandidateList();
    }
    return hr;
}

//+---------------------------------------------------------------------------
//
// _EndCandidateList
//
//----------------------------------------------------------------------------

void CCandidateListUIPresenter::_EndCandidateList()
{
    PerfTimer timer;
    const bool hadUiElement = (_uiElementId != static_cast<DWORD>(-1));
    const bool hadUiSession = (_candidateUiSessionActive != FALSE);
    PerfTimer endUiTimer;
    EndUIElement();
    double endUiElapsedMs = endUiTimer.ElapsedMs();

    PerfTimer endSessionTimer;
    EndCandidateUiSession();
    double endSessionElapsedMs = endSessionTimer.ElapsedMs();

    PerfTimer clearStateTimer;
    _candidateState.Clear();
    _candidateWindowVisible = FALSE;
    _lastUiLessCandidatePage.clear();
    _lastUiLessGeneration = 0;
    _serverUiLessPage = 0;
    _serverUiLessFocus = 0;
    double clearStateElapsedMs = clearStateTimer.ElapsedMs();

    PerfTimer endLayoutTimer;
    _EndLayout();
    double endLayoutElapsedMs = endLayoutTimer.ElapsedMs();
}

void CCandidateListUIPresenter::_PrepareForAsyncCleanup()
{
    _asyncCleanupPending = TRUE;
    // Hide and clear the exact Server-side candidate session now. Deferring
    // this until the presenter destructor lets an old cleanup message race a
    // newly started composition and clear its candidates.
    EndCandidateUiSession();
}

void CCandidateListUIPresenter::_NotifyUI()
{
    if (!_isShowMode)
    {
        // UILess: host draws via ITfUIElementSink — never raise an IME HWND.
        return;
    }
    PerfTimer timer;
    if (_candidateUiSessionActive)
    {
        UpdateCandidateUiSession();
    }
    else
    {
        BeginCandidateUiSession();
    }
}

//+---------------------------------------------------------------------------
//
// _SetText
//
//----------------------------------------------------------------------------

void CCandidateListUIPresenter::_SetText(_In_ CMetasequoiaImeArray<CCandidateListItem> *pCandidateList,
                                         BOOL isAddFindKeyCode)
{
    PerfTimer timer;
    if (pCandidateList && pCandidateList->Count() && pCandidateList->GetAt(0)->_EngineIdentity.session != 0)
    {
        // Render the host snapshot and its identities together, including in UIless mode.
        _candidateState.Clear();
        AddCandidateToCandidateListUI(pCandidateList, isAddFindKeyCode);
        SetPageIndexWithScrollInfo(pCandidateList);
        for (UINT i = 0; i < pCandidateList->Count(); ++i)
            if (pCandidateList->GetAt(i)->_EngineHighlighted) _candidateState.SetSelectionSilently(i);
        if (!_isShowMode) _NotifyUiLessHost();
        else _NotifyUI();
        return;
    }
    if (!_isShowMode)
    {
        // 候选页只接受 Server 的回复或推送；本地占位列表不是游戏可绘制的候选。
        _NotifyUiLessHost();
        return;
    }

    PerfTimer addCandidateTimer;
    AddCandidateToCandidateListUI(pCandidateList, isAddFindKeyCode);
    double addCandidateElapsedMs = addCandidateTimer.ElapsedMs();

    PerfTimer setPageIndexTimer;
    SetPageIndexWithScrollInfo(pCandidateList);
    double setPageIndexElapsedMs = setPageIndexTimer.ElapsedMs();

    _NotifyUI();
}

void CCandidateListUIPresenter::AddCandidateToCandidateListUI(     //
    _In_ CMetasequoiaImeArray<CCandidateListItem> *pCandidateList, //
    BOOL isAddFindKeyCode                                          //
)
{
    for (UINT index = 0; index < pCandidateList->Count(); index++)
    {
        _candidateState.AddCandidate(pCandidateList->GetAt(index), isAddFindKeyCode);
    }
}

void CCandidateListUIPresenter::SetPageIndexWithScrollInfo(       //
    _In_ CMetasequoiaImeArray<CCandidateListItem> *pCandidateList //
)
{
    if ((pCandidateList == nullptr) || (_pIndexRange == nullptr))
    {
        return;
    }

    const UINT candCntInPage = _pIndexRange->Count();
    if (candCntInPage == 0)
    {
        return;
    }

    const UINT candidateCount = pCandidateList->Count();
    const UINT bufferSize = (candidateCount == 0) ? 0 : ((candidateCount - 1) / candCntInPage + 1);
    UINT *puPageIndex = new (std::nothrow) UINT[bufferSize];
    if (puPageIndex != nullptr)
    {
        for (UINT i = 0; i < bufferSize; i++)
        {
            puPageIndex[i] = i * candCntInPage;
        }

        _candidateState.SetPageIndex(puPageIndex, bufferSize);
        delete[] puPageIndex;
    }
    else if (bufferSize == 0)
    {
        _candidateState.SetPageIndex(nullptr, 0);
    }

    _candidateState.SetScrollInfo(candidateCount,
                                  candCntInPage); // nMax:range of max, nPage:number of items in page
}
//+---------------------------------------------------------------------------
//
// _ClearList
//
//----------------------------------------------------------------------------

void CCandidateListUIPresenter::_ClearList()
{
    _candidateState.Clear();
    _lastUiLessCandidatePage.clear();
}

//+---------------------------------------------------------------------------
//
// _GetSelectedCandidateString
//
//----------------------------------------------------------------------------

DWORD_PTR CCandidateListUIPresenter::_GetSelectedCandidateString(
    _Outptr_result_maybenull_ const WCHAR **ppwchCandidateString)
{
    return _candidateState.GetSelectedCandidateString(ppwchCandidateString);
}

//+---------------------------------------------------------------------------
//
// _MoveSelection
//
//----------------------------------------------------------------------------

BOOL CCandidateListUIPresenter::_MoveSelection(_In_ int offSet)
{
    BOOL ret = _candidateState.MoveSelection(offSet);
    if (ret)
    {
        if (_isShowMode)
        {
            _NotifyUI();
        }
        else
        {
            _updatedFlags = TF_CLUIE_SELECTION;
            _UpdateUIElement();
        }
    }
    return ret;
}

//+---------------------------------------------------------------------------
//
// _SetSelection
//
//----------------------------------------------------------------------------

BOOL CCandidateListUIPresenter::_SetSelection(_In_ int selectedIndex)
{
    BOOL ret = _candidateState.SetSelection(selectedIndex);
    if (ret)
    {
        if (_isShowMode)
        {
            _NotifyUI();
        }
        else
        {
            _updatedFlags = TF_CLUIE_SELECTION | TF_CLUIE_CURRENTPAGE;
            _UpdateUIElement();
        }
    }
    return ret;
}

//+---------------------------------------------------------------------------
//
// _MovePage
//
//----------------------------------------------------------------------------

BOOL CCandidateListUIPresenter::_MovePage(_In_ int offSet)
{
    BOOL ret = _candidateState.MovePage(offSet);
    if (ret)
    {
        if (_isShowMode)
        {
            _NotifyUI();
        }
        else
        {
            _updatedFlags = TF_CLUIE_SELECTION | TF_CLUIE_CURRENTPAGE;
            _UpdateUIElement();
        }
    }
    return ret;
}

//+---------------------------------------------------------------------------
//
// _MoveWindowToTextExt
//
//----------------------------------------------------------------------------

void CCandidateListUIPresenter::_MoveWindowToTextExt()
{
    RECT rc;
    POINT anchor;

    const HRESULT hr = _GetTextExt(&rc, &anchor);
    if (FAILED(hr))
    {
        // 失败时沿用 Global::Point 里已有的锚点（这是「临时没有坐标」的既有规则），记一行便于
        // 区分「Move 没发」和「Move 发了但还带着上一次的位置」。
        if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            QueueTsfDiagnosticLog(fmt::format(L"[candidate-layout] move measurement failed hr=0x{:08X} anchor={},{}",
                                              static_cast<unsigned>(hr), Global::Point[0], Global::Point[1]));
        }
        return;
    }

    Global::Point[0] = anchor.x;
    Global::Point[1] = anchor.y;
}
//+---------------------------------------------------------------------------
//
// _LayoutChangeNotification
//
//----------------------------------------------------------------------------

VOID CCandidateListUIPresenter::_LayoutChangeNotification(_In_ RECT *lpRect)
{
    lpRect;
    PerfTimer timer;
    if (_asyncCleanupPending || !_candidateUiSessionActive)
    {
        // In UWP, layout updates can still arrive after candidate UI teardown; ignore them so the window stays hidden.
        if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            QueueTsfDiagnosticLog(
                fmt::format(L"[candidate-layout] layout change ignored cleanup={} session={} composing={}",
                            _asyncCleanupPending ? 1 : 0, _candidateUiSessionActive ? 1 : 0,
                            _pTextService && _pTextService->_IsComposing() ? 1 : 0));
        }
        return;
    }
    MoveCandidateUiSession();
}

//+---------------------------------------------------------------------------
//
// _LayoutDestroyNotification
//
//----------------------------------------------------------------------------

VOID CCandidateListUIPresenter::_LayoutDestroyNotification()
{
    PerfTimer timer;
    if (_asyncCleanupPending)
    {
        return;
    }

    // Some hosts transiently destroy and recreate their TSF context view while
    // the same composition is still active — Telegram always did, and every
    // Chromium-based host (Electron apps such as VS Code / Cursor, browsers)
    // does it too once the machine is busy enough for the renderer to fall
    // behind. Treating that as candidate-session teardown sends HideCandidate
    // between ordinary keystrokes, so Server clears the live composition and the
    // HWND visibly disappears/reappears, and the pending candidate can no longer
    // be committed. A live composition is the reliable signal that this is not a
    // real teardown, so gate on that instead of on a process-name allowlist:
    // real commit, cancel, focus loss, and presenter cleanup all end the
    // composition first and still terminate the session through those paths.
    if (_pTextService != nullptr && _pTextService->_IsComposing())
    {
        if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            QueueTsfDiagnosticLog(L"[candidate-layout] ignored transient TF_LC_DESTROY while composing process=" +
                                  Global::current_process_name);
        }
        return;
    }

    EndUIElement();
    EndCandidateUiSession();
    _candidateState.Clear();
    _candidateWindowVisible = FALSE;
    _EndLayout();
}

//+---------------------------------------------------------------------------
//
// _CandidateChangeNotifiction
//
//----------------------------------------------------------------------------

HRESULT CCandidateListUIPresenter::_CandidateChangeNotification(_In_ enum CANDWND_ACTION action)
{
    if (_pTextService == nullptr || _asyncCleanupPending)
    {
        return E_FAIL;
    }

    HRESULT hr = E_FAIL;

    TfClientId tfClientId = _pTextService->_GetClientId();
    ITfThreadMgr *pThreadMgr = nullptr;
    ITfDocumentMgr *pDocumentMgr = nullptr;
    ITfContext *pContext = nullptr;
    CKeyHandlerEditSession *pEditSession = nullptr;
    const auto focus = _pTextService->_CaptureFocusSessionToken();
    const auto epoch = _pTextService->_CaptureCompositionEpoch();
    std::optional<msime::tsf::UiLessCandidateSelection> candidate;
    if (!_isShowMode)
    {
        if (_uiLessSelection)
        {
            if (!_uiLessSelection->current(focus, epoch))
                return S_FALSE;
            // 保留已消费标记，避免第二次 Finalize 误确认后续页面的高亮项。
            candidate = std::exchange(_uiLessSelection->candidate, std::nullopt);
        }
        else
        {
            // 宿主可以直接确认已高亮项，在取得编辑锁之前固定这一行。
            candidate = _CaptureUiLessSelection(_candidateState.GetSelection());
        }
        if (!candidate)
            return S_FALSE;
    }

    _KEYSTROKE_STATE KeyState;
    KeyState.Category = _Category;
    KeyState.Function = FUNCTION_FINALIZE_CANDIDATELIST;

    if (CAND_ITEM_SELECT != action)
    {
        goto Exit;
    }

    pThreadMgr = _pTextService->_GetThreadMgr();
    if (nullptr == pThreadMgr)
    {
        goto Exit;
    }

    hr = pThreadMgr->GetFocus(&pDocumentMgr);
    if (FAILED(hr))
    {
        goto Exit;
    }
    if (nullptr == pDocumentMgr)
    {
        // GetFocus reports S_OK with a null document manager when no document has focus.
        hr = E_FAIL;
        goto Exit;
    }

    hr = pDocumentMgr->GetTop(&pContext);
    if (FAILED(hr))
    {
        pDocumentMgr->Release();
        goto Exit;
    }
    if (nullptr == pContext)
    {
        // GetTop reports S_OK with a null context when the document stack is empty.
        pDocumentMgr->Release();
        hr = E_FAIL;
        goto Exit;
    }

    pEditSession = new (std::nothrow) CKeyHandlerEditSession(
        _pTextService, pContext, 0, 0, KeyState, FANY_IME_NO_REQUEST_ID, {}, {},
        focus, 0, epoch, 0, std::nullopt, std::move(candidate));
    if (nullptr != pEditSession)
    {
        HRESULT hrSession = S_OK;
        hr = pContext->RequestEditSession(tfClientId, pEditSession, TF_ES_SYNC | TF_ES_READWRITE, &hrSession);
        if (hrSession == TF_E_SYNCHRONOUS || hrSession == TS_E_READONLY)
        {
            hr = pContext->RequestEditSession(tfClientId, pEditSession, TF_ES_ASYNC | TF_ES_READWRITE, &hrSession);
        }
        pEditSession->Release();
    }

    pContext->Release();
    pDocumentMgr->Release();

Exit:
    return hr;
}

//+---------------------------------------------------------------------------
//
// _CandWndCallback
//
//----------------------------------------------------------------------------

HRESULT CCandidateListUIPresenter::_UpdateUIElement()
{
    HRESULT hr = S_OK;

    // 没有登记 UIElement，例如强制叠加时跳过了 BeginUIElement，而 Show(FALSE) 会无条件走到这里。
    if (_uiElementId == static_cast<DWORD>(-1))
    {
        return S_OK;
    }

    ITfThreadMgr *pThreadMgr = _pTextService->_GetThreadMgr();
    ITfUIElementMgr *pUIElementMgr = nullptr;
    if (nullptr == pThreadMgr)
    {
        return S_OK;
    }

    hr = pThreadMgr->QueryInterface(IID_ITfUIElementMgr, (void **)&pUIElementMgr);
    if (hr == S_OK)
    {
        pUIElementMgr->UpdateUIElement(_uiElementId);
        pUIElementMgr->Release();
    }

    return S_OK;
}

//+---------------------------------------------------------------------------
//
// OnSetThreadFocus
//
//----------------------------------------------------------------------------

HRESULT CCandidateListUIPresenter::OnSetThreadFocus()
{
    if (_isShowMode)
    {
        Show(TRUE);
    }
    return S_OK;
}

//+---------------------------------------------------------------------------
//
// OnKillThreadFocus
//
//----------------------------------------------------------------------------

HRESULT CCandidateListUIPresenter::OnKillThreadFocus()
{
    if (_isShowMode)
    {
        Show(FALSE);
    }
    return S_OK;
}

void CCandidateListUIPresenter::AdviseUIChangedByArrowKey(_In_ KEYSTROKE_FUNCTION arrowKey)
{
    switch (arrowKey)
    {
    case FUNCTION_MOVE_UP: {
        _MoveSelection(MOVEUP_ONE);
        break;
    }
    case FUNCTION_MOVE_DOWN: {
        _MoveSelection(MOVEDOWN_ONE);
        break;
    }
    case FUNCTION_MOVE_PAGE_UP: {
        // Page prev
        _MovePage(MOVEUP_ONE);
        break;
    }
    case FUNCTION_MOVE_PAGE_DOWN: {
        // Page next
        _MovePage(MOVEDOWN_ONE);
        break;
    }
    case FUNCTION_MOVE_PAGE_TOP: {
        _SetSelection(MOVETO_TOP);
        break;
    }
    case FUNCTION_MOVE_PAGE_BOTTOM: {
        _SetSelection(MOVETO_BOTTOM);
        break;
    }
    default:
        break;
    }
}

HRESULT CCandidateListUIPresenter::BeginUIElement()
{
    HRESULT hr = S_OK;

    ITfThreadMgr *pThreadMgr = _pTextService->_GetThreadMgr();
    ITfUIElementMgr *pUIElementMgr = nullptr;
    if (nullptr == pThreadMgr)
    {
        hr = E_FAIL;
        goto Exit;
    }

    // TIP 先被不带 UILess 的激活占用（例如 CUAS 先激活了线程）时，ActivateEx 拿到的标志会漏判 SDL2，这里按线程当前的激活标志再判一次。ActivateEx 时已是 UILess 的不复判：Server 已按 ClientActivated 锁存了 UILess，改判也显示不出来。
    if (!Global::ForceOverlayCandidate && !_pTextService->_IsUiLessMode())
    {
        ITfThreadMgrEx *pThreadMgrEx = nullptr;
        if (SUCCEEDED(pThreadMgr->QueryInterface(IID_ITfThreadMgrEx, (void **)&pThreadMgrEx)))
        {
            DWORD activeFlags = 0;
            if (SUCCEEDED(pThreadMgrEx->GetActiveFlags(&activeFlags)) && (activeFlags & TF_TMF_UIELEMENTENABLEDONLY))
            {
                auto &decision = Global::GameOverlayDecision;
                decision.activeFlagsUiLess = true;
                decision.facts = Global::ReadCandidateOverlayFacts(true);
                decision.facts.compatibleProfile = msime::windows::game_profile::enabled();
                Global::ForceOverlayCandidate =
                    Global::ShouldForceCandidateOverlay(decision.enabled, decision.facts, Global::current_process_name,
                                                        decision.overlayProcesses, decision.excludedProcesses);
                if (Global::ForceOverlayCandidate && Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
                {
                    QueueTsfDiagnosticLog(L"[game] recheck " + DescribeGameOverlayDecision());
                }
            }
            pThreadMgrEx->Release();
        }
    }

    // 强制叠加：游戏不会画这份候选，也就不向它登记 UIElement，免得出现两套候选或闪烁。_uiElementId 保持 -1，EndUIElement 和 _UpdateUIElement 都会提前返回。
    if (Global::ForceOverlayCandidate)
    {
        _isShowMode = TRUE;
        Global::CandidateUiLessMode = false;
        goto Exit;
    }

    hr = pThreadMgr->QueryInterface(IID_ITfUIElementMgr, (void **)&pUIElementMgr);
    if (hr == S_OK)
    {
        pUIElementMgr->BeginUIElement(this, &_isShowMode, &_uiElementId);
        pUIElementMgr->Release();
        // 没有强制、宿主却要自己画（pbShow=FALSE）而 SDL2 已加载：实测时用来看出 SDL2 游戏有没有漏判。
        if (!_isShowMode && Global::GameOverlayDecision.facts.sdl2Loaded &&
            !Global::GameOverlayDecision.sdl2HiddenLogged &&
            Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            Global::GameOverlayDecision.sdl2HiddenLogged = true;
            QueueTsfDiagnosticLog(L"[game] pbShow=0 " + DescribeGameOverlayDecision());
        }
    }

    _isShowMode = Global::ShouldShowImeCandidateWindow(_pTextService->_IsUiLessMode() != FALSE,
                                                       _pTextService->_IsStoreAppMode() != FALSE,
                                                       _isShowMode != FALSE, Global::ForceOverlayCandidate)
                      ? TRUE
                      : FALSE;
    Global::CandidateUiLessMode = (_isShowMode == FALSE);

Exit:
    return hr;
}

HRESULT CCandidateListUIPresenter::EndUIElement()
{
    _uiLessSelection.reset();
    HRESULT hr = S_OK;

    ITfThreadMgr *pThreadMgr = _pTextService->_GetThreadMgr();
    ITfUIElementMgr *pUIElementMgr = nullptr;
    if ((nullptr == pThreadMgr) || (-1 == _uiElementId))
    {
        hr = E_FAIL;
        goto Exit;
    }

    hr = pThreadMgr->QueryInterface(IID_ITfUIElementMgr, (void **)&pUIElementMgr);
    if (hr == S_OK)
    {
        pUIElementMgr->EndUIElement(_uiElementId);
        pUIElementMgr->Release();
        _uiElementId = static_cast<DWORD>(-1);
    }

    Global::CandidateUiLessMode = false;

Exit:
    return hr;
}

void CCandidateListUIPresenter::WriteCandidateUiPayload(_In_ UINT writeFlag)
{
    PerfTimer timer;
    CStringRange keyStringBuffer = _pTextService->GetCompositionProcessorEngine()->GetKeystrokeBuffer();
    std::wstring pinyinString(keyStringBuffer.Get(), keyStringBuffer.GetLength());
    Global::PinyinLength = static_cast<int>(pinyinString.length());

    // Show/Move 每一次都带锚点，全角/半角、拼音串另算。把这一次真正报出去的锚点写进日志：
    // 报告里「候选窗不显示」分不清是宿主没给坐标、还是给了屏幕外哨兵值，这一行直接看得到。
    if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
    {
        QueueTsfDiagnosticLog(fmt::format(L"[candidate-layout] payload flag={} anchor={},{} composing={} session={}",
                                          writeFlag, Global::Point[0], Global::Point[1],
                                          _pTextService != nullptr && _pTextService->_IsComposing() ? 1 : 0,
                                          _candidateUiSessionActive ? 1 : 0));
    }

    PerfTimer writeTimer;
    WriteDataToNamedPipe(      //
        Global::Keycode,       //
        Global::wch,           //
        Global::ModifiersDown, //
        Global::Point,         //
        Global::PinyinLength,  //
        pinyinString,          //
        writeFlag              //
    );
}

void CCandidateListUIPresenter::BeginCandidateUiSession()
{
    if (!_isShowMode)
    {
        return;
    }
    PerfTimer timer;
    PerfTimer writePayloadTimer;
    WriteCandidateUiPayload(0b111111);
    double writePayloadElapsedMs = writePayloadTimer.ElapsedMs();
    PerfTimer sendEventTimer;
    SendShowCandidateWndEventToUIProcess();
    double sendEventElapsedMs = sendEventTimer.ElapsedMs();
    _candidateUiSessionActive = TRUE;
}

void CCandidateListUIPresenter::UpdateCandidateUiSession()
{
    if (!_isShowMode)
    {
        return;
    }
    PerfTimer timer;
    PerfTimer writePayloadTimer;
    WriteCandidateUiPayload(0b111111);
    double writePayloadElapsedMs = writePayloadTimer.ElapsedMs();
    PerfTimer sendEventTimer;
    SendShowCandidateWndEventToUIProcess();
    double sendEventElapsedMs = sendEventTimer.ElapsedMs();
}

void CCandidateListUIPresenter::MoveCandidateUiSession()
{
    PerfTimer timer;
    if (_asyncCleanupPending || !_candidateUiSessionActive || !_isShowMode)
    {
        // UILess hosts draw candidates themselves; never chase an IME HWND.
        if (Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed))
        {
            // 有效测量之后的 Move 被这里丢掉，候选就停在哨兵值上不回来；报告里要能看出来。
            QueueTsfDiagnosticLog(
                fmt::format(L"[candidate-layout] move skipped cleanup={} session={} show_mode={} anchor={},{}",
                            _asyncCleanupPending ? 1 : 0, _candidateUiSessionActive ? 1 : 0, _isShowMode ? 1 : 0,
                            Global::Point[0], Global::Point[1]));
        }
        return;
    }
    PerfTimer writePayloadTimer;
    WriteCandidateUiPayload(0b001000);
    double writePayloadElapsedMs = writePayloadTimer.ElapsedMs();
    PerfTimer sendEventTimer;
    SendMoveCandidateWndEventToUIProcess();
    double sendEventElapsedMs = sendEventTimer.ElapsedMs();
}

void CCandidateListUIPresenter::_ReplaceCandidateListFromPage(_In_ const std::wstring &page)
{
    const UINT previousSelection = _candidateState.GetSelection();
    _candidateState.Clear();
    _lastUiLessCandidatePage = page;

    size_t start = 0;
    while (start <= page.size())
    {
        const size_t comma = page.find(L',', start);
        const size_t end = (comma == std::wstring::npos) ? page.size() : comma;
        const std::wstring item = page.substr(start, end - start);
        if (!item.empty())
        {
            CCandidateListItem candidate;
            candidate._ItemString.Set(item.c_str(), item.size());
            _candidateState.AddCandidate(&candidate, FALSE);
        }
        if (comma == std::wstring::npos)
        {
            break;
        }
        start = comma + 1;
    }

    const UINT count = _candidateState.GetCount();
    if (count == 0)
    {
        return;
    }

    CMetasequoiaImeArray<CCandidateListItem> pageIndexSource;
    for (UINT i = 0; i < count; ++i)
    {
        pageIndexSource.Append();
    }
    SetPageIndexWithScrollInfo(&pageIndexSource);
    _candidateState.SetSelectionSilently(previousSelection < count ? static_cast<int>(previousSelection) : 0);
}

void CCandidateListUIPresenter::_ApplyUiLessCandidatePage(_In_ const std::wstring &page, int selectedIndex)
{
    _ReplaceCandidateListFromPage(page);
    if (_candidateState.GetCount() != 0)
    {
        const int clamped = (std::max)(0, (std::min)(selectedIndex, static_cast<int>(_candidateState.GetCount()) - 1));
        _candidateState.SetSelectionSilently(clamped);
    }
}

bool CCandidateListUIPresenter::_ConsumeUiLessCompositionReply(uint64_t requestId)
{
    if (requestId == FANY_IME_NO_REQUEST_ID)
    {
        return false;
    }
    struct FanyImeNamedpipeDataToTsf *receivedData =
        TryReadDataFromServerPipeWithTimeout(requestId, /*abortTransportOnTimeout=*/false);
    if (receivedData == nullptr || receivedData->msg_type != Global::DataFromServerMsgType::UiLessComposition)
    {
        return false;
    }

    if (_ApplyUiLessPayload(FanyImeUiLessPage::Parse(receivedData->candidate_string)))
        _NotifyUiLessHost();
    return true;
}

bool CCandidateListUIPresenter::_ApplyUiLessPayload(const FanyImeUiLessPage::Payload &payload)
{
    // 有效的 TIP 会话用自己的候选身份选词，Server 的列表不能覆盖它；这里只更新旧管道路径。
    auto *engine = _pTextService ? _pTextService->GetCompositionProcessorEngine() : nullptr;
    auto *host = engine ? engine->GetHostEngineAdapter() : nullptr;
    if (host && host->valid())
        return false;
    if (!payload.hasPage || !FanyImeUiLessPage::IsCurrent(payload.generation, _lastUiLessGeneration))
        return false;
    if (payload.generation)
        _lastUiLessGeneration = payload.generation;
    _ApplyUiLessCandidatePage(payload.page, payload.selection);
    _serverUiLessPage = SupportsCheckedUiLessSelection() ? payload.generation : 0;
    _serverUiLessFocus = _serverUiLessPage ? GetNamedpipeFocusToken() : 0;
    return true;
}

void CCandidateListUIPresenter::_NotifyUiLessHost()
{
    _updatedFlags = TF_CLUIE_DOCUMENTMGR | TF_CLUIE_COUNT | TF_CLUIE_SELECTION | TF_CLUIE_STRING | TF_CLUIE_PAGEINDEX |
                    TF_CLUIE_CURRENTPAGE;
    _UpdateUIElement();
}

void CCandidateListUIPresenter::_RequestCancelComposition()
{
    if (_pTextService == nullptr)
    {
        return;
    }

    TfClientId tfClientId = _pTextService->_GetClientId();
    ITfThreadMgr *pThreadMgr = _pTextService->_GetThreadMgr();
    ITfDocumentMgr *pDocumentMgr = nullptr;
    ITfContext *pContext = nullptr;

    _KEYSTROKE_STATE KeyState;
    KeyState.Category = CATEGORY_COMPOSING;
    KeyState.Function = FUNCTION_CANCEL;

    if (nullptr == pThreadMgr)
    {
        return;
    }

    if (FAILED(pThreadMgr->GetFocus(&pDocumentMgr)) || pDocumentMgr == nullptr)
    {
        return;
    }

    if (FAILED(pDocumentMgr->GetTop(&pContext)) || pContext == nullptr)
    {
        pDocumentMgr->Release();
        return;
    }

    CKeyHandlerEditSession *pEditSession = new (std::nothrow) CKeyHandlerEditSession(
        _pTextService, pContext, 0, 0, KeyState, FANY_IME_NO_REQUEST_ID, {}, {},
        _pTextService->_CaptureFocusSessionToken(), 0, _pTextService->_CaptureCompositionEpoch());
    if (nullptr != pEditSession)
    {
        HRESULT hrSession = S_OK;
        HRESULT hr = pContext->RequestEditSession(tfClientId, pEditSession, TF_ES_SYNC | TF_ES_READWRITE, &hrSession);
        if (hrSession == TF_E_SYNCHRONOUS || hrSession == TS_E_READONLY)
        {
            hr = pContext->RequestEditSession(tfClientId, pEditSession, TF_ES_ASYNC | TF_ES_READWRITE, &hrSession);
        }
        UNREFERENCED_PARAMETER(hr);
        pEditSession->Release();
    }

    pContext->Release();
    pDocumentMgr->Release();
}

void CCandidateListUIPresenter::EndCandidateUiSession()
{
    PerfTimer timer;
    if (!_candidateUiSessionActive)
    {
        return;
    }

    PerfTimer sendEventTimer;
    SendHideCandidateWndEventToUIProcess();
    double sendEventElapsedMs = sendEventTimer.ElapsedMs();
    _candidateUiSessionActive = FALSE;
}
