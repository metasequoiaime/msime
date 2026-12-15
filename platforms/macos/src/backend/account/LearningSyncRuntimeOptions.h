#pragma once

#import "../../settings/RuntimeOptions.h"
#import "MSIMEClientSession.h"

static inline NSData *MSIMELearningSyncRuntimeOptions(NSString *path) {
    NSData *data = MSIMEReadRuntimeOptionsData(path);
    id document = data ? [NSJSONSerialization JSONObjectWithData:data options:0 error:nil] : nil;
    if (![document isKindOfClass:NSDictionary.class]) return nil;
    id directory = document[@"preferences_directory"];
    if (![directory isKindOfClass:NSString.class] || ![directory isAbsolutePath]) return nil;
    NSDictionary *snapshot = [MSIMEClientSession loadPreferencesInDirectory:directory error:nil];
    NSDictionary *preferences = snapshot[@"preferences"];
    if (![preferences isKindOfClass:NSDictionary.class]) return nil;
    NSMutableDictionary *current = [document mutableCopy];
    current[@"preferences"] = preferences;
    return [NSJSONSerialization dataWithJSONObject:current options:0 error:nil];
}

// 独立设置窗口没有输入会话，仍从与输入法相同的配置和偏好文件读取。
@interface MSIMELearningSyncHost : NSObject
+ (NSData *)options;
@end

@implementation MSIMELearningSyncHost
+ (NSData *)options {
    return MSIMELearningSyncRuntimeOptions(MSIMERuntimeOptionsPath());
}
@end
