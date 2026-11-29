// 「更多设置…」怎么起原生设置进程，以及那个进程怎么认出自己：`--native-settings[=<page>]` 的解析决定 input_method_main.mm 走独立窗口分支（在 IMKServer、脚本插件、词库同步和设置同步之前返回，也不装输入法进程才用的 ProcessExitGuard），还是当作输入法进程。
#import "../../src/core/NativeSettingsLauncher.h"
#include <cassert>

@interface NativeSettingsWorkspace : NSWorkspace
@property NSUInteger launches;
@property(strong) NSURL *url;
@property(strong) NSWorkspaceOpenConfiguration *configuration;
@property(copy) void (^completion)(NSRunningApplication *, NSError *);
@end

@implementation NativeSettingsWorkspace
- (void)openApplicationAtURL:(NSURL *)url configuration:(NSWorkspaceOpenConfiguration *)configuration
          completionHandler:(void (^)(NSRunningApplication *, NSError *))completion {
    self.launches++;
    self.url = url;
    self.configuration = configuration;
    self.completion = completion;
}
@end

static NSSet<NSString *> *EnabledModes;
static BOOL ProbeEnabled(NSString *identifier) { return [EnabledModes containsObject:identifier]; }

int main() {
    @autoreleasepool {
        // 解析：不带页名是空串，带页名取等号后面；别的参数（包括前缀相同的别的参数）都不是原生设置进程。
        assert([MSIMENativeSettingsPageFromArguments(@[@"/bundle/水杉输入法", @"--native-settings"]) isEqualToString:@""]);
        assert([MSIMENativeSettingsPageFromArguments(@[@"/bundle/水杉输入法", @"--native-settings=punctuation"]) isEqualToString:@"punctuation"]);
        assert(MSIMENativeSettingsPageFromArguments(@[@"/bundle/水杉输入法"]) == nil);
        assert(MSIMENativeSettingsPageFromArguments(@[@"/bundle/水杉输入法", @"--preferences"]) == nil);
        assert(MSIMENativeSettingsPageFromArguments(@[@"/bundle/水杉输入法", @"--local-translation-settings"]) == nil);
        assert(MSIMENativeSettingsPageFromArguments(@[@"/bundle/水杉输入法", @"--native-settingsx"]) == nil);
        assert([MSIMENativeSettingsArgument(nil) isEqualToString:@"--native-settings"]);
        assert([MSIMENativeSettingsArgument(@"punctuation") isEqualToString:@"--native-settings=punctuation"]);
        assert([MSIMENativeSettingsPageFromArguments(@[MSIMENativeSettingsArgument(@"punctuation")]) isEqualToString:@"punctuation"]);

        // 启动：总是新进程，参数只有页名，打开的是传进来的 bundle 本身。
        NativeSettingsWorkspace *workspace = [NativeSettingsWorkspace new];
        __block NSUInteger failures = 0;
        dispatch_block_t failed = ^{ assert(NSThread.isMainThread); ++failures; };
        NSURL *bundle = [NSURL fileURLWithPath:@"/synthetic/水杉输入法.app"];
        MSIMEOpenNativeSettings(nil, bundle, workspace, failed);
        assert(workspace.launches == 1 && [workspace.url isEqual:bundle]);
        assert([workspace.configuration.arguments isEqual:@[@"--native-settings"]]);
        assert(workspace.configuration.createsNewApplicationInstance && workspace.configuration.activates);
        workspace.completion(NSRunningApplication.currentApplication, nil);
        assert(failures == 0);
        MSIMEOpenNativeSettings(@"punctuation", bundle, workspace, failed);
        assert([workspace.configuration.arguments isEqual:@[@"--native-settings=punctuation"]]);
        auto completion = workspace.completion;
        dispatch_async(dispatch_get_global_queue(QOS_CLASS_DEFAULT, 0), ^{
            completion(nil, [NSError errorWithDomain:@"SyntheticLaunchFailure" code:1 userInfo:nil]);
        });
        NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:2];
        while (failures < 1 && deadline.timeIntervalSinceNow > 0)
            [NSRunLoop.currentRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.01]];
        assert(failures == 1);
        MSIMEOpenNativeSettings(nil, nil, workspace, failed);
        assert(failures == 2 && workspace.launches == 2);

        // 已加进输入法列表的方案：full 每个方案看自己的模式。
        EnabledModes = [NSSet setWithArray:@[MSIMEChineseInputModeID, MSIMEWubiInputModeID, MSIMEEnglishInputModeID]];
        NSArray *full = MSIMENativeSettingsEnabledSchemes(@{}, ProbeEnabled);
        assert([full isEqual:(@[@"quanpin", @"wubi"])]);
        EnabledModes = [NSSet set];
        assert(MSIMENativeSettingsEnabledSchemes(@{}, ProbeEnabled).count == 0);
        assert(MSIMENativeSettingsEnabledSchemes(@{}, nullptr).count == 0);
        // 五笔版只声明 .Hans：五笔方案在菜单栏里的入口就是它；本版本不提供的方案不算。
        NSDictionary *wubi = @{
            @"MSIMEEdition": @"wubi",
            @"MSIMEInputSchemes": @[@"wubi"],
            @"ComponentInputModeDict": @{@"tsInputModeListKey": @{MSIMEChineseInputModeID: @{}}},
        };
        EnabledModes = [NSSet setWithArray:@[MSIMEChineseInputModeID, MSIMEJapaneseInputModeID]];
        assert([MSIMENativeSettingsEnabledSchemes(wubi, ProbeEnabled) isEqual:@[@"wubi"]]);
        EnabledModes = [NSSet setWithArray:@[MSIMEWubiInputModeID]];
        assert(MSIMENativeSettingsEnabledSchemes(wubi, ProbeEnabled).count == 0);
    }
    return 0;
}
