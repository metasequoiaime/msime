#pragma once

namespace Global
{
// 一次 ITfContextView::GetTextExt 对组字范围的回答。
enum class CandidateExtentResult
{
    Usable,
    // TS_E_NOLAYOUT：宿主还没给这一段排版。
    NoLayout,
    // 成功但 isClipped 且矩形为空：Firefox 把文字矩形裁到编辑区矩形里，两者不相交时就这样答。
    EmptyClipped,
    Failed,
};

// 拿到这次回答之后，候选锚点怎么办。
enum class CandidateExtentAction
{
    UseMeasured,
    // 留在这次组字已经量到过的位置上。
    KeepCurrent,
    // 这次组字还没有位置，按光标范围、系统光标、编辑区矩形的顺序找一个。
    TryFallback,
    Hide,
};

// 组字范围量不到时退而求其次的位置来源，按可信程度排序。
enum class CandidateAnchorFallback
{
    CaretRange,
    SystemCaret,
    EditorBounds,
    None,
};

// Office often reports isClipped=TRUE with a still-usable rect, so only a clipped extent with no area counts as empty.
template <class Rect> bool IsEmptyClippedExtent(bool clipped, const Rect &rect)
{
    return clipped && (rect.right <= rect.left || rect.bottom <= rect.top);
}

inline CandidateExtentResult ClassifyCandidateExtent(bool succeeded, bool noLayout, bool emptyClipped)
{
    if (!succeeded)
    {
        return noLayout ? CandidateExtentResult::NoLayout : CandidateExtentResult::Failed;
    }
    return emptyClipped ? CandidateExtentResult::EmptyClipped : CandidateExtentResult::Usable;
}

// sessionHasAnchor 表示同一次组字里已经量到过可用位置（#11876）。有位置时，「还没排好版」和「被裁成空」都只是暂时量不到，留在原处；其他失败照旧收起。还没有位置时，三种失败都去找退路，找不到才收起（#11935 与 #11787）。
inline CandidateExtentAction DecideCandidateExtentAction(CandidateExtentResult result, bool sessionHasAnchor)
{
    switch (result)
    {
    case CandidateExtentResult::Usable:
        return CandidateExtentAction::UseMeasured;
    case CandidateExtentResult::NoLayout:
    case CandidateExtentResult::EmptyClipped:
        return sessionHasAnchor ? CandidateExtentAction::KeepCurrent : CandidateExtentAction::TryFallback;
    case CandidateExtentResult::Failed:
        break;
    }
    return sessionHasAnchor ? CandidateExtentAction::Hide : CandidateExtentAction::TryFallback;
}

// A collapsed caret range is zero-width by nature, so only its vertical span has to be valid.
template <class Rect> bool IsUsableCaretRect(const Rect &rect)
{
    return rect.bottom > rect.top;
}

// ITfContextView::GetScreenExt and the system caret both have to cover some area to place a window next to them.
template <class Rect> bool IsUsableBoundsRect(const Rect &rect)
{
    return rect.right > rect.left && rect.bottom > rect.top;
}

// 系统光标和编辑区矩形是粗略位置，只在宿主明确答了「文字被裁成空」时才用。那是排好版之后的确定回答（Firefox 把文字矩形裁到编辑区矩形里，两者不相交），等下去也不会变；TS_E_NOLAYOUT 只是「还没排好」，Chromium 系宿主在组字开始时常这样答，下一次布局通知就会带来真实位置，这时先画到粗略位置再跳过去就是一次闪烁，所以照旧先不显示。
inline bool CandidateExtentAllowsCoarseFallback(CandidateExtentResult result)
{
    return result == CandidateExtentResult::EmptyClipped;
}

// 光标范围是这次组字自己的位置，最准；系统光标是宿主画出来的插入点，Firefox 只在无障碍模块或 ATOK 需要时才建；编辑区矩形最粗，但 Firefox 正是拿它去裁文字矩形的，隐藏 textarea 式的编辑器会把它放在插入点上，普通输入框则落在框的下沿。
inline CandidateAnchorFallback PickCandidateAnchorFallback(CandidateExtentResult result, bool caretRangeUsable,
                                                           bool systemCaretUsable, bool editorBoundsUsable)
{
    if (caretRangeUsable)
    {
        return CandidateAnchorFallback::CaretRange;
    }
    if (!CandidateExtentAllowsCoarseFallback(result))
    {
        return CandidateAnchorFallback::None;
    }
    if (systemCaretUsable)
    {
        return CandidateAnchorFallback::SystemCaret;
    }
    if (editorBoundsUsable)
    {
        return CandidateAnchorFallback::EditorBounds;
    }
    return CandidateAnchorFallback::None;
}

// 只有从文字本身量到的位置（组字范围、光标范围）才算这次组字的锚点。系统光标和编辑区矩形是粗略位置：不让它们挡住后面的空 extent 重新找退路，编辑区跟着插入点移动时候选窗也能跟上。
inline bool CandidateAnchorFallbackMarksSessionAnchor(CandidateAnchorFallback fallback)
{
    return fallback == CandidateAnchorFallback::CaretRange;
}

inline const wchar_t *CandidateAnchorFallbackName(CandidateAnchorFallback fallback)
{
    switch (fallback)
    {
    case CandidateAnchorFallback::CaretRange:
        return L"caret-range";
    case CandidateAnchorFallback::SystemCaret:
        return L"system-caret";
    case CandidateAnchorFallback::EditorBounds:
        return L"editor-bounds";
    case CandidateAnchorFallback::None:
        break;
    }
    return L"none";
}
} // namespace Global
