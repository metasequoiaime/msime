#include <stdexcept>

#include "../../Global/CandidateAnchorPolicy.h"

namespace
{
void require(bool condition, const char *message)
{
    if (!condition)
    {
        throw std::runtime_error(message);
    }
}

struct Rect
{
    long left;
    long top;
    long right;
    long bottom;
};
} // namespace

int main()
{
    using Global::CandidateAnchorFallback;
    using Global::CandidateExtentAction;
    using Global::CandidateExtentResult;

    // 宿主的回答分类：Office 常带着 isClipped 给出可用矩形，只有被裁成没有面积才算空。
    require(Global::IsEmptyClippedExtent(true, Rect{0, 0, 0, 0}), "Firefox 裁成 0,0,0,0 应算空 extent");
    require(!Global::IsEmptyClippedExtent(true, Rect{10, 20, 30, 40}), "带 isClipped 的可用矩形不能算空");
    require(!Global::IsEmptyClippedExtent(false, Rect{0, 0, 0, 0}), "没有被裁的回答不归空 extent 分支");
    require(Global::ClassifyCandidateExtent(false, true, false) == CandidateExtentResult::NoLayout,
            "TS_E_NOLAYOUT 应单独分类");
    require(Global::ClassifyCandidateExtent(false, false, false) == CandidateExtentResult::Failed,
            "其他失败码归为 Failed");
    require(Global::ClassifyCandidateExtent(true, false, true) == CandidateExtentResult::EmptyClipped,
            "成功但被裁成空应归为 EmptyClipped");
    require(Global::ClassifyCandidateExtent(true, false, false) == CandidateExtentResult::Usable,
            "成功且有面积的矩形直接可用");

    // 量得到的宿主照旧用测量结果，不论这次组字是否已有位置。
    require(Global::DecideCandidateExtentAction(CandidateExtentResult::Usable, false) ==
                CandidateExtentAction::UseMeasured,
            "可用测量必须直接采用");
    require(Global::DecideCandidateExtentAction(CandidateExtentResult::Usable, true) ==
                CandidateExtentAction::UseMeasured,
            "已有位置时新的可用测量也要覆盖旧位置");

    // #11876：同一次组字已经量到过位置时，暂时量不到就留在原处。
    require(Global::DecideCandidateExtentAction(CandidateExtentResult::NoLayout, true) ==
                CandidateExtentAction::KeepCurrent,
            "已有位置时 TS_E_NOLAYOUT 应保留锚点");
    require(Global::DecideCandidateExtentAction(CandidateExtentResult::EmptyClipped, true) ==
                CandidateExtentAction::KeepCurrent,
            "已有位置时空 extent 应保留锚点");
    require(Global::DecideCandidateExtentAction(CandidateExtentResult::Failed, true) == CandidateExtentAction::Hide,
            "已有位置时其他失败照旧收起");

    // #11787：组字开始和每一键都量不到时，不能再只写屏幕外的哨兵值。
    require(Global::DecideCandidateExtentAction(CandidateExtentResult::EmptyClipped, false) ==
                CandidateExtentAction::TryFallback,
            "还没有位置时空 extent 必须去找退路");
    require(Global::DecideCandidateExtentAction(CandidateExtentResult::NoLayout, false) ==
                CandidateExtentAction::TryFallback,
            "还没有位置时 TS_E_NOLAYOUT 必须去找退路");
    require(Global::DecideCandidateExtentAction(CandidateExtentResult::Failed, false) ==
                CandidateExtentAction::TryFallback,
            "还没有位置时其他失败也先找退路");

    // 退路的先后：光标范围 > 系统光标 > 编辑区矩形。
    require(Global::PickCandidateAnchorFallback(CandidateExtentResult::EmptyClipped, true, true, true) ==
                CandidateAnchorFallback::CaretRange,
            "光标范围量得到时优先用它");
    require(Global::PickCandidateAnchorFallback(CandidateExtentResult::EmptyClipped, false, true, true) ==
                CandidateAnchorFallback::SystemCaret,
            "光标范围量不到时用系统光标");
    require(Global::PickCandidateAnchorFallback(CandidateExtentResult::EmptyClipped, false, false, true) ==
                CandidateAnchorFallback::EditorBounds,
            "Nodeseek 这种文字被裁成空、只有编辑区矩形的情况要落到编辑区矩形上");
    require(Global::PickCandidateAnchorFallback(CandidateExtentResult::EmptyClipped, false, false, false) ==
                CandidateAnchorFallback::None,
            "什么都量不到时才收起");

    // TS_E_NOLAYOUT 只是还没排好版：只认光标范围，不画到粗略位置上再跳回去。
    require(Global::PickCandidateAnchorFallback(CandidateExtentResult::NoLayout, true, true, true) ==
                CandidateAnchorFallback::CaretRange,
            "TS_E_NOLAYOUT 时光标范围仍可用");
    require(Global::PickCandidateAnchorFallback(CandidateExtentResult::NoLayout, false, true, true) ==
                CandidateAnchorFallback::None,
            "TS_E_NOLAYOUT 时不能用系统光标或编辑区矩形");
    require(Global::PickCandidateAnchorFallback(CandidateExtentResult::Failed, false, true, true) ==
                CandidateAnchorFallback::None,
            "其他失败时不能用粗略位置");

    // 只有从文字量到的位置才算这次组字的锚点，粗略位置不能挡住后面的重新测量。
    require(Global::CandidateAnchorFallbackMarksSessionAnchor(CandidateAnchorFallback::CaretRange),
            "光标范围应标记为这次组字的锚点");
    require(!Global::CandidateAnchorFallbackMarksSessionAnchor(CandidateAnchorFallback::SystemCaret),
            "系统光标不能标记为锚点");
    require(!Global::CandidateAnchorFallbackMarksSessionAnchor(CandidateAnchorFallback::EditorBounds),
            "编辑区矩形不能标记为锚点");

    // 矩形是否可用。
    require(Global::IsUsableCaretRect(Rect{100, 200, 100, 220}), "宽度为 0 的光标范围是正常形状");
    require(!Global::IsUsableCaretRect(Rect{0, 0, 0, 0}), "空光标矩形不可用");
    require(Global::IsUsableBoundsRect(Rect{100, 200, 101, 220}), "1 像素宽的编辑区也能定位");
    require(!Global::IsUsableBoundsRect(Rect{100, 200, 100, 220}), "没有宽度的编辑区不可用");
    require(!Global::IsUsableBoundsRect(Rect{0, 0, 0, 0}), "Firefox 编辑区不在窗口内时答空矩形，不可用");
    return 0;
}
