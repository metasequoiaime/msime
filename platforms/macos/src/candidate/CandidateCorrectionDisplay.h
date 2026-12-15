#pragma once
#import <Foundation/Foundation.h>

// 纠错原始拼写按引擎的 fold_reading 折叠，保留其余注释（包括大写辅助码）。
static inline BOOL MSIMECorrectionAnnotationMatches(NSString *annotation, id spelling) {
    if (![spelling isKindOfClass:NSString.class]) return NO;
    NSString *input = spelling;
    if ([annotation isEqualToString:input]) return YES;
    NSUInteger matched = 0;
    for (NSUInteger index = 0; index < input.length; ++index) {
        unichar character = [input characterAtIndex:index];
        if (character == '\'') continue;
        if (character >= 'A' && character <= 'Z') character += 'a' - 'A';
        if (matched == annotation.length || character != [annotation characterAtIndex:matched]) return NO;
        ++matched;
    }
    return matched == annotation.length;
}

// 视图行可隐藏标记和原拼写，点选和上屏继续使用原始引擎候选。
static inline NSDictionary *MSIMECandidateForCorrectionDisplay(NSDictionary *candidate, NSDictionary *view,
                                                             NSString *display, BOOL corrected) {
    const BOOL removeMarker = [display isEqualToString:@"hidden"];
    if (!corrected || (!removeMarker && ![display isEqualToString:@"marker"])) return candidate;
    id annotation = candidate[@"annotation"];
    const BOOL removeAnnotation = [annotation isKindOfClass:NSString.class] && [annotation length] &&
        (MSIMECorrectionAnnotationMatches(annotation, view[@"editing_text"]) ||
         MSIMECorrectionAnnotationMatches(annotation, view[@"preedit"]));
    if (!removeAnnotation && !removeMarker) return candidate;

    NSMutableDictionary *row = [candidate mutableCopy];
    if (removeAnnotation) [row removeObjectForKey:@"annotation"];
    if (removeMarker) [row removeObjectForKey:@"corrected"];
    return row;
}
