#pragma once

#import <Foundation/Foundation.h>
#include "WubiCodeHintPolicy.h"

// 五笔按字形编码。只保留码表中有独立编码的繁体单字，不改变词组和混输拼音的转换。
inline bool MSIMEKeepWubiForm(NSDictionary *view, NSDictionary *row) {
    if (![view[@"scheme"] isEqual:@(msime::mac::kWubiScheme)] ||
        ![view[@"local_mode"] isEqual:@"none"] || [view[@"answered_by_pinyin_fallback"] isEqual:@YES] ||
        [view[@"dedicated_english"] isEqual:@YES] || ![row isKindOfClass:NSDictionary.class] ||
        !([row[@"source"] isEqual:@0] || [row[@"source"] isEqual:@1])) return false;
    id text = row[@"text"];
    id code = row[@"code"];
    // 「於」另有 ywu/ywuy；把 gf、gfk 也转成「於」会丢掉姓氏「于」。
    if ([text isEqual:@"于"] && ([code isEqual:@"gf"] || [code isEqual:@"gfk"])) return true;
    // 「餘」有自己的五笔编码。86 版的「余」为 wtu，98 版和新世纪版为 wgs、wgsu。
    return [text isEqual:@"余"] && ([code isEqual:@"wtu"] || [code isEqual:@"wgs"] || [code isEqual:@"wgsu"]);
}

inline bool MSIMEKeepWubiCommit(NSDictionary *view, NSDictionary *context, NSString *commit) {
    if (![context[@"scheme"] isEqual:@(msime::mac::kWubiScheme)] ||
        ![context[@"local_mode"] isEqual:@"none"] || !commit.length ||
        ![view[@"candidates"] isKindOfClass:NSArray.class]) return false;
    // 标点可以和选字在同一次上屏中送出。词组和以词定字仍按原有路径处理。
    if (commit.length > 1 && [[commit substringFromIndex:1]
            rangeOfCharacterFromSet:NSCharacterSet.punctuationCharacterSet.invertedSet].location != NSNotFound)
        return false;
    for (NSDictionary *row in view[@"candidates"])
        if (MSIMEKeepWubiForm(view, row) && [commit hasPrefix:row[@"text"]]) return true;
    return false;
}
