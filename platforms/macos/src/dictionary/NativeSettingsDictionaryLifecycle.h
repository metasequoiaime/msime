#pragma once

#import "DictionaryCollectionsWindow.h"

@interface MSIMENativeSettingsDictionaryLifecycle : NSObject <NSApplicationDelegate>
@property(nonatomic, strong) MSIMEDictionaryCollectionsWindow *collections;
@end

@implementation MSIMENativeSettingsDictionaryLifecycle
- (BOOL)applicationShouldTerminateAfterLastWindowClosed:(NSApplication *)sender {
    (void)sender;
    return YES;
}
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)sender {
    BOOL deferred = [self.collections finishPendingWork:^{
        [sender replyToApplicationShouldTerminate:YES];
    }];
    return deferred ? NSTerminateLater : NSTerminateNow;
}
@end
