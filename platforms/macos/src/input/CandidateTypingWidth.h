#pragma once

#import "../candidate/CandidateChrome.h"

// 只保留当前按键的宽度和计时，不跨翻页、退格、隐藏或外观变化。
struct MSIMECandidateTypingWidth {
    static constexpr double pause = 0.220;
    static constexpr double limit = 0.650;
    CGFloat width = 0;
    CGFloat natural = 0;
    CFTimeInterval deadline = 0;
    NSTimer *timer = nil;
    NSFont *font = nil;
    NSFont *glossFont = nil;
    NSString *theme = nil;
    NSRect screen = NSZeroRect;
    bool sameKey = false;
    bool deferred = false;
    bool settling = false;
    bool flushing = false;

    CFTimeInterval latest() const { return deadline + limit - pause; }

    void clear() {
        [timer invalidate];
        *this = {};
    }

    void begin(NSDictionary *previous, NSDictionary *view, bool continuous, bool reply,
               NSFont *textFont, NSFont *translationFont, NSString *currentTheme, NSRect visible) {
        const CFTimeInterval now = CACurrentMediaTime();
        NSString *old = previous[@"editing_text"], *edit = view[@"editing_text"];
        const bool compatible = continuous && width > 0 && now < deadline &&
            [previous[@"session"] isEqual:view[@"session"]] && [previous[@"page"] isEqual:view[@"page"]] &&
            [font isEqual:textFont] && [glossFont isEqual:translationFont] && [theme isEqual:currentTheme] &&
            NSEqualRects(screen, visible);
        sameKey = compatible && reply && [old isEqual:edit];
        deferred = false;
        if (sameKey) return;
        [timer invalidate];
        timer = nil;
        if (!compatible || !old.length || edit.length <= old.length || ![edit hasPrefix:old]) width = 0;
        font = textFont;
        glossFont = translationFont;
        theme = [currentTheme copy];
        screen = visible;
        deadline = (flushing || (reply && [old isEqual:edit])) ? 0 : now + pause;
    }

    CGFloat resolve(CGFloat measured, CGFloat minimum) {
        natural = measured;
        if (!sameKey || minimum > width) width = MAX(width, measured);
        return width;
    }

    // 按键间隔超过 220 毫秒后收回多余宽度。仅在已有请求尚未答复时多等一轮，合计不超过 650 毫秒。
    void schedule(void (^finish)(NSTimer *), bool waiting = false) {
        if (width == natural && !deferred) {
            [timer invalidate];
            timer = nil;
        } else if (!timer) {
            const double remaining = (waiting ? latest() : deadline) - CACurrentMediaTime();
            timer = [NSTimer timerWithTimeInterval:MAX(0.0, remaining) repeats:NO block:finish];
            [NSRunLoop.mainRunLoop addTimer:timer forMode:NSRunLoopCommonModes];
        }
    }

    // 同一键的列宽来自已显示的按钮。按键换了就重新自然排版，不能把上一个词的位置借给新词。
    void fitReplies(std::vector<msime::candidate::CandidateRowLayout> &rows,
                    const std::vector<msime::candidate::CandidateItemWidths> &items,
                    const msime::candidate::CandidateLayoutMetrics &metrics,
                    NSArray<MSIMECandidateButton *> *buttons, NSArray *candidates,
                    NSMutableArray<NSString *> *translations, CGFloat inset) {
        if (!sameKey || !buttons.count || buttons.count != rows.size()) return;
        bool keepSlots = true;
        for (NSUInteger i = 0; i < buttons.count; ++i) {
            auto text = items[i];
            text.translation = 0;
            if (![buttons[i].candidateSelection[@"text"] isEqual:candidates[i][@"text"]] &&
                msime::candidate::CandidateItemNaturalWidth(text, metrics, true) > buttons[i].frame.size.width + 0.5)
                keepSlots = false;
        }
        for (NSUInteger i = 0; i < buttons.count; ++i) {
            MSIMECandidateButton *button = buttons[i];
            auto &row = rows[i];
            if (keepSlots) {
                row.x = NSMinX(button.frame) - inset;
                row.y = NSMaxY(buttons.firstObject.frame) - NSMaxY(button.frame);
                row.width = NSWidth(button.frame);
                row.height = NSHeight(button.frame);
            }
            if (keepSlots && [button.candidateSelection[@"text"] isEqual:candidates[i][@"text"]] &&
                [button.translation isEqual:translations[i]]) {
                row.item = button.itemLayout;
                if (items[i].translation > 0 && !row.item.translation.width) deferred = true;
                continue;
            }
            // 相邻列的边界各自取整，按钮可能比实际文字窄不到一点，不能把原有单行误算成两行。
            const double available = row.width - metrics.chrome;
            if (keepSlots) {
                const double text = items[i].text + items[i].annotation;
                const double content = text < available + 1 ? std::max(text, available) : available;
                row.item = msime::candidate::LayoutCandidateItem(items[i], content, metrics, true, {});
            }
            if (items[i].translation <= 0 ||
                (items[i].translation <= available && row.item.height <= row.height + 0.5)) continue;
            // 新释义在本列放不下时，保留同一个词已经完整显示的译文。空列只延后绘制，原文仍可上屏。
            deferred = true;
            if (keepSlots && [button.candidateSelection[@"text"] isEqual:candidates[i][@"text"]] &&
                button.itemLayout.translation.width > 0) {
                translations[i] = button.translation;
                row.item.translation = button.itemLayout.translation;
            } else row.item.translation = {};
        }
    }
};

// 运行时可只更新代次。保留页面上所有可见字段的比较，不能吞掉注释、来源或高亮变化。
static inline bool MSIMEUnchangedSettledPage(NSDictionary *before, NSDictionary *after) {
    NSArray *old = before[@"candidates"], *rows = after[@"candidates"];
    if (!old.count || old.count != rows.count) return false;
    NSMutableDictionary *page = [before mutableCopy];
    // 候选总页数也可能改变。翻页控件增减时必须重新排版，只改页码时原位更新标签。
    const bool hasPages = [before[@"page_count"] unsignedIntegerValue] > 1;
    if (hasPages != ([after[@"page_count"] unsignedIntegerValue] > 1)) return false;
    page[@"page_count"] = after[@"page_count"];
    page[@"generation"] = after[@"generation"];
    page[@"candidates"] = rows;
    if (![page isEqual:after]) return false;
    for (NSUInteger i = 0; i < old.count; ++i) {
        NSMutableDictionary *row = [old[i] mutableCopy];
        row[@"id"] = rows[i][@"id"];
        if (![row isEqual:rows[i]]) return false;
    }
    return true;
}
