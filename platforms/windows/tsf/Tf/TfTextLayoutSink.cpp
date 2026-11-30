#include "FanyDefines.h"
#include "Private.h"
#include "TfTextLayoutSink.h"
#include "MetasequoiaIME.h"
#include "GetTextExtentEditSession.h"
#include <debugapi.h>
#include <fmt/xchar.h>
#include "../Utils/PerfTimer.h"

#include "../Global/CandidateAnchorPolicy.h"
#include "../Global/CandidateOverlayHostPolicy.h"
#include "../../compat/WindowsDpi.h"

POINT GetPhysicalTextAnchor(_In_ ITfContextView *pContextView, _In_ const RECT &textExtent)
{
    POINT anchor = {textExtent.left, textExtent.bottom};
    HWND hostWindow = nullptr;
    if (SUCCEEDED(pContextView->GetWnd(&hostWindow)) && hostWindow)
    {
        hostWindow = GetAncestor(hostWindow, GA_ROOT);
        MONITORINFO monitorInfo{sizeof(monitorInfo)};
        if (hostWindow && Global::IsCandidatePinnedTopLeftProcess(Global::current_process_name) &&
            GetMonitorInfoW(MonitorFromWindow(hostWindow, MONITOR_DEFAULTTONEAREST), &monitorInfo))
        {
            // 工作区已经是物理像素，直接返回，不能再按游戏的逻辑 DPI 转换一次。
            return {monitorInfo.rcWork.left, monitorInfo.rcWork.top};
        }
        POINT physicalAnchor = anchor;
        if (hostWindow && msime::windows::compat::physical_point(hostWindow, &physicalAnchor))
        {
            anchor = physicalAnchor;
        }
    }
    return anchor;
}

CTfTextLayoutSink::CTfTextLayoutSink(_In_ CMetasequoiaIME *pTextService)
{
    _pTextService = pTextService;
    _pTextService->AddRef();

    _pRangeComposition = nullptr;
    _pContextDocument = nullptr;
    _tfEditCookie = TF_INVALID_EDIT_COOKIE;

    _dwCookieTextLayoutSink = TF_INVALID_COOKIE;
    _hasValidAnchor = false;

    _refCount = 1;

    DllAddRef();
}

CTfTextLayoutSink::~CTfTextLayoutSink()
{
    if (_pTextService)
    {
        _pTextService->Release();
    }

    DllRelease();
}

STDAPI CTfTextLayoutSink::QueryInterface(REFIID riid, _Outptr_ void **ppvObj)
{
    if (ppvObj == nullptr)
    {
        return E_INVALIDARG;
    }

    *ppvObj = nullptr;

    if (IsEqualIID(riid, IID_IUnknown) || IsEqualIID(riid, IID_ITfTextLayoutSink))
    {
        *ppvObj = (ITfTextLayoutSink *)this;
    }

    if (*ppvObj)
    {
        AddRef();
        return S_OK;
    }

    return E_NOINTERFACE;
}

STDAPI_(ULONG) CTfTextLayoutSink::AddRef()
{
    return ++_refCount;
}

STDAPI_(ULONG) CTfTextLayoutSink::Release()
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
// ITfTextLayoutSink::OnLayoutChange
//
//----------------------------------------------------------------------------

STDAPI CTfTextLayoutSink::OnLayoutChange(_In_ ITfContext *pContext, TfLayoutCode lcode,
                                         _In_ ITfContextView *pContextView)
{
    PerfTimer timer;
    const bool isDocumentContext = (pContext == _pContextDocument);

    // we're interested in only document context.
    if (pContext != _pContextDocument)
    {
        return S_OK;
    }

    double requestEditSessionElapsedMs = 0;
    switch (lcode)
    {
    case TF_LC_CREATE: {
    }
    case TF_LC_CHANGE: {
        CGetTextExtentEditSession *pEditSession = nullptr;
        pEditSession = new (std::nothrow)
            CGetTextExtentEditSession(_pTextService, pContext, pContextView, _pRangeComposition, this);
        if (nullptr != (pEditSession))
        {
            HRESULT hr = S_OK;
            PerfTimer requestTimer;
            pContext->RequestEditSession(_pTextService->_GetClientId(), pEditSession, TF_ES_SYNC | TF_ES_READ, &hr);
            requestEditSessionElapsedMs = requestTimer.ElapsedMs();
            pEditSession->Release();
        }
    }
    break;

    case TF_LC_DESTROY:
        _LayoutDestroyNotification();
        break;
    }
    return S_OK;
}

HRESULT CTfTextLayoutSink::_StartLayout(_In_ ITfContext *pContextDocument, TfEditCookie ec,
                                        _In_ ITfRange *pRangeComposition)
{
    PerfTimer timer;
    _pContextDocument = pContextDocument;
    _pContextDocument->AddRef();

    _pRangeComposition = pRangeComposition;
    _pRangeComposition->AddRef();

    _tfEditCookie = ec;
    _hasValidAnchor = false;
    HRESULT hr = _AdviseTextLayoutSink();
    return hr;
}

VOID CTfTextLayoutSink::_EndLayout()
{
    PerfTimer timer;
    const bool hadRangeComposition = (_pRangeComposition != nullptr);
    const bool hadContextDocument = (_pContextDocument != nullptr);
    HRESULT unadviseHr = S_OK;
    _hasValidAnchor = false;

    if (_pRangeComposition)
    {
        _pRangeComposition->Release();
        _pRangeComposition = nullptr;
    }

    if (_pContextDocument)
    {
        unadviseHr = _UnadviseTextLayoutSink();
        _pContextDocument->Release();
        _pContextDocument = nullptr;
    }
}

HRESULT CTfTextLayoutSink::_AdviseTextLayoutSink()
{
    PerfTimer timer;
    HRESULT hr = S_OK;
    ITfSource *pSource = nullptr;

    hr = _pContextDocument->QueryInterface(IID_ITfSource, (void **)&pSource);
    if (FAILED(hr))
    {
        return hr;
    }

    hr = pSource->AdviseSink(IID_ITfTextLayoutSink, (ITfTextLayoutSink *)this, &_dwCookieTextLayoutSink);
    if (FAILED(hr))
    {
        pSource->Release();
        return hr;
    }

    pSource->Release();

    return hr;
}

HRESULT CTfTextLayoutSink::_UnadviseTextLayoutSink()
{
    PerfTimer timer;
    HRESULT hr = S_OK;
    ITfSource *pSource = nullptr;

    if (nullptr == _pContextDocument)
    {
        return E_FAIL;
    }

    hr = _pContextDocument->QueryInterface(IID_ITfSource, (void **)&pSource);
    if (FAILED(hr))
    {
        return hr;
    }

    hr = pSource->UnadviseSink(_dwCookieTextLayoutSink);
    if (FAILED(hr))
    {
        pSource->Release();
        return hr;
    }

    pSource->Release();
    _dwCookieTextLayoutSink = TF_INVALID_COOKIE;

    return hr;
}

/**
 * 组字范围量不到时按光标范围再量一次。
 *
 * Firefox 系 textarea 对整段组字常常答 `TS_E_NOLAYOUT` 或「isClipped + 空矩形」，对折叠到光标的空范围有时会给真实的行高。宽度为 0 是光标范围的正常样子，所以只要求上下边界有效。返回 false 时 `lpRect` 不动。
 */
static bool GetCaretTextExtent(_In_ ITfContext *pContext, _In_ ITfContextView *pContextView, TfEditCookie ec,
                               _In_ ITfRange *pRangeComposition, _Out_ RECT *lpRect)
{
    if (pContext == nullptr || pContextView == nullptr || pRangeComposition == nullptr || lpRect == nullptr)
    {
        return false;
    }
    // 不用 ITfRange::Clone：Windows SDK 的签名是 `Clone(ec, ppClone)`，MinGW 的 msctf.h 少了编辑 cookie，
    // 照它的声明调用会把 vtable 上的参数错位。改用两边签名一致的路径：从文档起点取一个范围，再把终点移到
    // 组字末尾、折叠成空范围。
    ITfRange *pCaretRange = nullptr;
    if (FAILED(pContext->GetStart(ec, &pCaretRange)) || pCaretRange == nullptr)
    {
        return false;
    }
    bool usable = false;
    if (SUCCEEDED(pCaretRange->ShiftEndToRange(ec, pRangeComposition, TF_ANCHOR_END)) &&
        SUCCEEDED(pCaretRange->Collapse(ec, TF_ANCHOR_END)))
    {
        RECT caretRect = {0, 0, 0, 0};
        BOOL caretClipped = TRUE;
        if (SUCCEEDED(pContextView->GetTextExt(ec, pCaretRange, &caretRect, &caretClipped)) &&
            Global::IsUsableCaretRect(caretRect))
        {
            *lpRect = caretRect;
            usable = true;
        }
    }
    pCaretRange->Release();
    return usable;
}

/**
 * 宿主线程上的系统光标，换成屏幕坐标。
 *
 * TSF 的回调跑在宿主的 GUI 线程里，GetGUIThreadInfo 拿到的就是这个宿主画的插入点。只认和这个文档视图同一个顶层窗口的光标，别的窗口留下的光标不算。ClientToScreen 与 GetTextExt 处在同一个 DPI 坐标系里，后面统一交给 GetPhysicalTextAnchor 换算。
 */
static bool GetSystemCaretRect(_In_ ITfContextView *pContextView, _Out_ RECT *lpRect)
{
    GUITHREADINFO info = {};
    info.cbSize = sizeof(info);
    if (!GetGUIThreadInfo(GetCurrentThreadId(), &info) || info.hwndCaret == nullptr ||
        !Global::IsUsableCaretRect(info.rcCaret))
    {
        return false;
    }
    HWND viewWindow = nullptr;
    if (FAILED(pContextView->GetWnd(&viewWindow)) || viewWindow == nullptr ||
        GetAncestor(viewWindow, GA_ROOT) != GetAncestor(info.hwndCaret, GA_ROOT))
    {
        return false;
    }
    POINT topLeft = {info.rcCaret.left, info.rcCaret.top};
    POINT bottomRight = {info.rcCaret.right, info.rcCaret.bottom};
    if (!ClientToScreen(info.hwndCaret, &topLeft) || !ClientToScreen(info.hwndCaret, &bottomRight))
    {
        return false;
    }
    *lpRect = {topLeft.x, topLeft.y, bottomRight.x, bottomRight.y};
    return true;
}

bool CTfTextLayoutSink::_ResolveFallbackAnchor(_In_ ITfContextView *pContextView, TfEditCookie ec,
                                               Global::CandidateExtentResult result, _Out_ RECT *lpRect,
                                               _Out_ POINT *lpAnchor, _In_ const wchar_t *reason)
{
    // 按 PickCandidateAnchorFallback 的顺序逐个量，前一个可用就不再问后面的；粗略来源不允许时也不去问。
    const bool coarseAllowed = Global::CandidateExtentAllowsCoarseFallback(result);
    RECT caretRect = {0, 0, 0, 0};
    RECT systemCaretRect = {0, 0, 0, 0};
    RECT editorRect = {0, 0, 0, 0};
    const bool caretRangeUsable =
        GetCaretTextExtent(_pContextDocument, pContextView, ec, _pRangeComposition, &caretRect);
    const bool systemCaretUsable =
        coarseAllowed && !caretRangeUsable && GetSystemCaretRect(pContextView, &systemCaretRect);
    // Firefox 的 GetScreenExt 是编辑区矩形，也是它裁文字矩形用的那一个，不受「还没排好版」影响。
    const bool editorBoundsUsable = coarseAllowed && !caretRangeUsable && !systemCaretUsable &&
                                    SUCCEEDED(pContextView->GetScreenExt(&editorRect)) &&
                                    Global::IsUsableBoundsRect(editorRect);
    const Global::CandidateAnchorFallback fallback =
        Global::PickCandidateAnchorFallback(result, caretRangeUsable, systemCaretUsable, editorBoundsUsable);

    const bool diagnostics = Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed);
    switch (fallback)
    {
    case Global::CandidateAnchorFallback::CaretRange:
        *lpRect = caretRect;
        break;
    case Global::CandidateAnchorFallback::SystemCaret:
        *lpRect = systemCaretRect;
        break;
    case Global::CandidateAnchorFallback::EditorBounds:
        *lpRect = editorRect;
        break;
    case Global::CandidateAnchorFallback::None:
        if (diagnostics)
        {
            QueueTsfDiagnosticLog(
                fmt::format(L"[candidate-layout] no fallback anchor after {} coarse={} editor={},{},{},{}", reason,
                            coarseAllowed ? 1 : 0, editorRect.left, editorRect.top, editorRect.right,
                            editorRect.bottom));
        }
        return false;
    }

    *lpAnchor = GetPhysicalTextAnchor(pContextView, *lpRect);
    if (Global::CandidateAnchorFallbackMarksSessionAnchor(fallback))
    {
        _hasValidAnchor = true;
    }
    if (diagnostics)
    {
        QueueTsfDiagnosticLog(fmt::format(L"[candidate-layout] {} anchor={},{} after {} rect={},{},{},{}",
                                          Global::CandidateAnchorFallbackName(fallback), lpAnchor->x, lpAnchor->y,
                                          reason, lpRect->left, lpRect->top, lpRect->right, lpRect->bottom));
    }
    return true;
}

/**
 * @brief 获取 caret 的坐标
 *
 * 本质上是通过 _pContextView->GetTextExt 获取 caret 坐标，
 * 因此，涉及到 caret 坐标的地方不止这里，还有其他地方，是直接
 * 使用 _pContextView->GetTextExt 来获取坐标的。
 *
 * @param lpRect
 * @return HRESULT
 */
HRESULT CTfTextLayoutSink::_GetTextExt(_Out_ RECT *lpRect, _Out_ POINT *lpAnchor)
{
    PerfTimer timer;
    HRESULT hr = S_OK;
    BOOL isClipped = TRUE;
    ITfContextView *pContextView = nullptr;

    hr = _pContextDocument->GetActiveView(&pContextView);
    if (FAILED(hr))
    {
        return hr;
    }

    hr = pContextView->GetTextExt(_tfEditCookie, _pRangeComposition, lpRect, &isClipped);
    const Global::CandidateExtentResult result = Global::ClassifyCandidateExtent(
        SUCCEEDED(hr), hr == TS_E_NOLAYOUT, SUCCEEDED(hr) && Global::IsEmptyClippedExtent(isClipped != FALSE, *lpRect));
    const bool diagnostics = Global::TsfDiagnosticLogEnabled.load(std::memory_order_relaxed);

    switch (Global::DecideCandidateExtentAction(result, _hasValidAnchor))
    {
    case Global::CandidateExtentAction::UseMeasured:
        *lpAnchor = GetPhysicalTextAnchor(pContextView, *lpRect);
        _hasValidAnchor = true;
        pContextView->Release();
        return S_OK;

    case Global::CandidateExtentAction::KeepCurrent:
        // TS_E_NOLAYOUT 的意思是「宿主还没给这一段排版，再问一次」，不是「光标没了」。Chromium 系宿主（Electron 应用、浏览器）在它的渲染进程落后时经常这样答，机器忙的时候更多；Firefox 的 textarea 在内部滚动、换行时则答「isClipped + 空矩形」。这时改用屏幕外的哨兵值，会把候选窗在 INVALID_Y 上一帧或者干脆收起，持续输入时可能整段都不显示。返回失败，让调用方保留已有的锚点；宿主排好版之后 TF_LC_CHANGE 会送来真实位置。
        pContextView->Release();
        if (diagnostics)
        {
            if (result == Global::CandidateExtentResult::NoLayout)
            {
                QueueTsfDiagnosticLog(L"[candidate-layout] kept last anchor across transient TS_E_NOLAYOUT");
            }
            else
            {
                QueueTsfDiagnosticLog(fmt::format(
                    L"[candidate-layout] kept last anchor across empty clipped extent rect={},{},{},{}",
                    lpRect->left, lpRect->top, lpRect->right, lpRect->bottom));
            }
        }
        return result == Global::CandidateExtentResult::NoLayout ? hr : E_FAIL;

    case Global::CandidateExtentAction::TryFallback:
        // 这次组字还没有位置。组字开始量不到坐标就收起候选窗曾是既有约定，但宿主可能只是没给整段组字排版，或者把文字矩形裁成了空（#11787 的 Nodeseek 评论框在 Firefox 里每段组字都这样）。先找退路，找到了就显示在那里；都找不到才退回屏幕外的哨兵值。不沿用上一段组字的旧位置：那可能是另一个文档的。
        if (_ResolveFallbackAnchor(pContextView, _tfEditCookie, result, lpRect, lpAnchor,
                                   result == Global::CandidateExtentResult::EmptyClipped
                                       ? L"an empty clipped composition range extent"
                                       : L"a failed composition range measure"))
        {
            pContextView->Release();
            return S_OK;
        }
        break;

    case Global::CandidateExtentAction::Hide:
        break;
    }

    if (diagnostics)
    {
        if (result == Global::CandidateExtentResult::EmptyClipped)
        {
            QueueTsfDiagnosticLog(
                fmt::format(L"[candidate-layout] empty clipped extent before any usable anchor, hid rect={},{},{},{}",
                            lpRect->left, lpRect->top, lpRect->right, lpRect->bottom));
        }
        else
        {
            QueueTsfDiagnosticLog(fmt::format(
                L"[candidate-layout] extent query failed hr=0x{:08X} has_range={} anchor_valid={}",
                static_cast<unsigned>(hr), _pRangeComposition != nullptr ? 1 : 0, _hasValidAnchor ? 1 : 0));
        }
    }
    // Set default value to make sure the window is hidden by moving it out of the screen
    lpRect->left = 0;
    lpRect->bottom = Global::INVALID_Y;
    *lpAnchor = {0, Global::INVALID_Y};
    pContextView->Release();

    return S_OK;
}
