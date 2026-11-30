#include "Private.h"
#include "EditSession.h"
#include "GetTextExtentEditSession.h"
#include "TfTextLayoutSink.h"
#include "Ipc.h"
#include "FanyDefines.h"
#include "../Global/CandidateAnchorPolicy.h"
#include <debugapi.h>
#include <fmt/xchar.h>
#include "../Utils/PerfTimer.h"

//+---------------------------------------------------------------------------
//
// ctor
//
//----------------------------------------------------------------------------

CGetTextExtentEditSession::CGetTextExtentEditSession(_In_ CMetasequoiaIME *pTextService, _In_ ITfContext *pContext,
                                                     _In_ ITfContextView *pContextView,
                                                     _In_ ITfRange *pRangeComposition,
                                                     _In_ CTfTextLayoutSink *pTfTextLayoutSink)
    : CEditSessionBase(pTextService, pContext)
{
    _pContextView = pContextView;
    _pRangeComposition = pRangeComposition;
    _pTfTextLayoutSink = pTfTextLayoutSink;
}

//+---------------------------------------------------------------------------
//
// ITfEditSession::DoEditSession
//
//----------------------------------------------------------------------------

STDAPI CGetTextExtentEditSession::DoEditSession(TfEditCookie ec)
{
    PerfTimer timer;
    RECT rc = {0, 0, 0, 0};
    BOOL isClipped = TRUE;
    HRESULT hr = S_OK;
    double getTextExtElapsedMs = 0;
    double layoutChangeElapsedMs = 0;

    if (_pTfTextLayoutSink->_IsDetached())
    {
        return S_OK;
    }

    PerfTimer getTextExtTimer;
    hr = _pContextView->GetTextExt(ec, _pRangeComposition, &rc, &isClipped);
    getTextExtElapsedMs = getTextExtTimer.ElapsedMs();

    const Global::CandidateExtentResult result = Global::ClassifyCandidateExtent(
        SUCCEEDED(hr), hr == TS_E_NOLAYOUT, SUCCEEDED(hr) && Global::IsEmptyClippedExtent(isClipped != FALSE, rc));
    const Global::CandidateExtentAction action =
        Global::DecideCandidateExtentAction(result, _pTfTextLayoutSink->_HasValidAnchor());
    const bool diagnostics = Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed);
    POINT anchor = {0, 0};
    const RECT measured = rc;
    // 失败时不写锚点，沿用上一次量到的位置；这一行只为区分「测量失败」和「量到空 extent」。
    auto logMeasureFailure = [&]() {
        if (diagnostics)
        {
            QueueTsfDiagnosticLog(fmt::format(
                L"[candidate-layout] per-key extent query failed hr=0x{:08X} clipped={} rect={},{},{},{}",
                static_cast<unsigned>(hr), isClipped ? 1 : 0, measured.left, measured.top, measured.right,
                measured.bottom));
        }
    };

    if (FAILED(hr) && action != Global::CandidateExtentAction::TryFallback)
    {
        logMeasureFailure();
        return S_OK;
    }

    switch (action)
    {
    case Global::CandidateExtentAction::UseMeasured:
        anchor = GetPhysicalTextAnchor(_pContextView, rc);
        // This is the per-keystroke caret source. Tell the sink the session now
        // has a usable anchor, so a later transient TS_E_NOLAYOUT can be answered
        // by keeping this position instead of parking the window off-screen.
        _pTfTextLayoutSink->_MarkAnchorValid();
        break;

    case Global::CandidateExtentAction::KeepCurrent:
        // 同一次组字里已经量到过锚点，这次量到空 extent（Firefox 在 textarea 内部滚动、换行时就这样答）只是这一段还没排好版。保留当前锚点，不清成哨兵值：清掉之后候选要等这个会话里再有一次成功测量才回来，持续输入时可能整段都不显示。
        if (diagnostics)
        {
            QueueTsfDiagnosticLog(
                fmt::format(L"[candidate-layout] per-key empty clipped extent, kept anchor y={} rect={},{},{},{}",
                            Global::Point[1], rc.left, rc.top, rc.right, rc.bottom));
        }
        return S_OK;

    case Global::CandidateExtentAction::TryFallback: {
        // 这次组字还没有位置，而每键的测量又量不到：#11787 的 Nodeseek 评论框在 Firefox 里整段组字都是「isClipped + 0,0,0,0」，以前这里只会写哨兵值，候选窗整段不出现。和组字开始时一样找退路，找到了就照常发 Move。
        if (_pTfTextLayoutSink->_ResolveFallbackAnchor(_pContextView, ec, result, &rc, &anchor,
                                                       result == Global::CandidateExtentResult::EmptyClipped
                                                           ? L"a per-key empty clipped extent"
                                                           : L"a failed per-key measure"))
        {
            break;
        }
        if (FAILED(hr))
        {
            logMeasureFailure();
            return S_OK;
        }
        Global::Point[0] = 0;
        Global::Point[1] = Global::INVALID_Y;
        if (diagnostics)
        {
            QueueTsfDiagnosticLog(fmt::format(
                L"[candidate-layout] per-key empty clipped extent, no usable anchor yet, hid rect={},{},{},{}",
                measured.left, measured.top, measured.right, measured.bottom));
        }
        return S_OK;
    }

    case Global::CandidateExtentAction::Hide:
        // 成功的测量只会落在上面三支；Hide 只对应已有锚点时的其他失败，已经在前面按「不写锚点」返回。
        return S_OK;
    }

    Global::Point[0] = anchor.x;
    Global::Point[1] = anchor.y;
    if (Global::current_process_name == Global::ZEN_BROWSER)
    {
        Global::firefox_like_cnt++;
        if (Global::firefox_like_cnt == 3)
        {
            PerfTimer layoutChangeTimer;
            _pTfTextLayoutSink->_LayoutChangeNotification(&rc);
            layoutChangeElapsedMs = layoutChangeTimer.ElapsedMs();
        }
    }
    else
    {
        PerfTimer layoutChangeTimer;
        _pTfTextLayoutSink->_LayoutChangeNotification(&rc);
        layoutChangeElapsedMs = layoutChangeTimer.ElapsedMs();
    }

    return S_OK;
}
