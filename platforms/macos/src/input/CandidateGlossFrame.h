#pragma once

#import "../candidate/CandidateChrome.h"
#import "MSIMEClientSession.h"

// 首次未命中会在共享层构造进程共用的繁转简反查表。只用固定文本预热，不记住结果。
// SQLite 句柄是线程局部的，不能假设后续查询复用这里打开的句柄。
static inline void MSIMEWarmCandidateGloss(NSString *resources, dispatch_queue_t queue) {
    if (![resources isKindOfClass:NSString.class] || !resources.isAbsolutePath) return;
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        dispatch_async(queue, ^{
            [MSIMEClientSession candidateGlossRequest:@{@"generation":@0,
                @"candidates":@[@{@"text":@"詞典預熱", @"source":@0}]} resources:resources error:nil];
        });
    });
}

// 先核完所有按钮再动视图。候选顺序还受置顶、过滤和分页影响，快照相同不足以证明按钮仍对应原位。
static inline NSArray<MSIMECandidateButton *> *MSIMEPageButtons(
    MSIMECandidateChromeView *content, NSArray<NSDictionary *> *candidates, BOOL newGeneration) {
    if (![content isKindOfClass:MSIMECandidateChromeView.class]) return nil;
    NSMutableArray<MSIMECandidateButton *> *buttons = [NSMutableArray arrayWithCapacity:candidates.count];
    for (NSView *child in content.candidateContentView.subviews) {
        if (![child isKindOfClass:MSIMECandidateButton.class] || child.tag < 0) continue;
        MSIMECandidateButton *button = (id)child;
        NSUInteger index = buttons.count;
        // 新代次会在原槽位绑定新身份。按下中的按钮仍按旧页处理，不能让松开动作选到另一个词。
        if (index >= candidates.count || button.tag != (NSInteger)index ||
            (newGeneration ? button.isHighlighted : ![button.candidateID isEqual:candidates[index][@"id"]])) return nil;
        [buttons addObject:button];
    }
    if (!buttons.count || buttons.count != candidates.count) return nil;
    return buttons;
}

static inline NSArray<MSIMECandidateButton *> *MSIMEReuseGlossButtons(
    MSIMECandidateChromeView *content, NSArray<NSDictionary *> *candidates, NSRect frame, BOOL newGeneration) {
    NSArray *buttons = MSIMEPageButtons(content, candidates, newGeneration);
    if (!buttons) return nil;
    content.appearanceTarget = nil;
    for (NSView *child in content.candidateContentView.subviews)
        if (![child isKindOfClass:MSIMECandidateButton.class] || child.tag < 0) [child removeFromSuperview];
    content.frame = frame;
    return buttons;
}
