#import "../../src/core/DesktopSettingsLauncher.h"
#include <cassert>

@interface TestWorkspace : NSWorkspace
@property BOOL installed;
// Where LaunchServices finds the Tauri app and the NSGo app; the NSGo app is not registered unless set.
@property(copy) NSString *legacyPath;
@property(copy) NSString *nsgoPath;
@property NSUInteger launches;
@property(strong) NSURL *url;
@property(strong) NSWorkspaceOpenConfiguration *configuration;
@property(copy) void (^completion)(NSRunningApplication *, NSError *);
@end

@implementation TestWorkspace
- (NSURL *)URLForApplicationWithBundleIdentifier:(NSString *)identifier {
    if ([identifier isEqualToString:@"app.msime.settings-nsgo"])
        return self.nsgoPath ? [NSURL fileURLWithPath:self.nsgoPath isDirectory:YES] : nil;
    assert([identifier isEqualToString:@"app.msime.macos"]);
    return self.installed ? [NSURL fileURLWithPath:self.legacyPath ?: @"/synthetic/Settings.app"] : nil;
}
- (void)openApplicationAtURL:(NSURL *)url configuration:(NSWorkspaceOpenConfiguration *)configuration
          completionHandler:(void (^)(NSRunningApplication *, NSError *))completion {
    self.launches++;
    self.url = url;
    self.configuration = configuration;
    self.completion = completion;
}
@end

// The input method's defaults domain, holding only the settings host switch.
@interface TestDefaults : NSUserDefaults
@property(strong) id settingsHost;
@end

@implementation TestDefaults
- (id)objectForKey:(NSString *)key {
    return [key isEqualToString:@"MSIMESettingsHost"] ? self.settingsHost : nil;
}
@end

static void MSIMEWaitUntil(BOOL (^done)(void)) {
    NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:2];
    while (!done() && deadline.timeIntervalSinceNow > 0)
        [NSRunLoop.currentRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.01]];
}

// Settings routes go to the NSGo app only with the switch on, keep the launch contract of the Tauri app, and fall back to the Tauri app and then the AppKit fallback whenever the NSGo app is missing or does not start.
static void testNSGoSettingsHost(void) {
    NSString *options = @"/synthetic/共享 配置/runtime-options.json";
    TestWorkspace *workspace = [TestWorkspace new];
    workspace.installed = YES;
    workspace.nsgoPath = @"/synthetic/NSGo Settings.app";
    TestDefaults *defaults = [TestDefaults new];
    __block NSUInteger fallbacks = 0;
    dispatch_block_t fallback = ^{ assert(NSThread.isMainThread); ++fallbacks; };
    NSFileManager *files = NSFileManager.defaultManager;

    // The switch is off by default: the installed product opens the Tauri app as before.
    MSIMEOpenDesktopRouteWithHost(@"settings:input", options, nil, workspace, defaults, files, nil, fallback);
    assert([workspace.url.path isEqualToString:@"/synthetic/Settings.app"] && workspace.launches == 1);
    assert(!workspace.configuration.environment[@"MSIME_LEGACY_SETTINGS_BUNDLE_ID"]);
    for (id value in @[@"tauri", @"NSGO", @YES, @1]) {
        defaults.settingsHost = value;
        MSIMEOpenDesktopRouteWithHost(@"settings", options, nil, workspace, defaults, files, nil, fallback);
        assert([workspace.url.path isEqualToString:@"/synthetic/Settings.app"]);
    }
    assert(workspace.launches == 5);

    // Switch on: a settings route goes to the NSGo app with the same arguments and environment, plus the edition's Tauri bundle id for the pages it has not taken over.
    defaults.settingsHost = @"nsgo";
    __block NSRunningApplication *started = nil;
    MSIMEOpenDesktopRouteWithHost(@"settings:handwriting", options, @{@"MSIME_CLIENT_PANEL_SESSION":@"synthetic-session"},
        workspace, defaults, files, ^(NSRunningApplication *application) {
            assert(NSThread.isMainThread);
            started = application;
        }, fallback);
    assert([workspace.url.path isEqualToString:@"/synthetic/NSGo Settings.app"] && workspace.launches == 6);
    assert([workspace.configuration.arguments isEqual:@[@"--route=settings:handwriting"]]);
    assert(workspace.configuration.createsNewApplicationInstance && workspace.configuration.activates);
    assert([workspace.configuration.environment isEqual:(@{@"MSIME_CLIENT_HOST_OPTIONS":options,
        @"MSIME_CLIENT_PANEL_SESSION":@"synthetic-session", @"MSIME_LEGACY_SETTINGS_BUNDLE_ID":@"app.msime.macos"})]);
    workspace.completion(NSRunningApplication.currentApplication, nil);
    MSIMEWaitUntil(^{ return (BOOL)(started != nil); });
    assert(started && fallbacks == 0 && workspace.launches == 6);
    MSIMEOpenDesktopRouteWithHost(@"settings", nil, nil, workspace, defaults, files, nil, fallback);
    assert([workspace.url.path isEqualToString:@"/synthetic/NSGo Settings.app"]);
    assert([workspace.configuration.arguments isEqual:@[@"--route=settings"]]);
    assert([workspace.configuration.environment isEqual:@{@"MSIME_LEGACY_SETTINGS_BUNDLE_ID":@"app.msime.macos"}]);

    // Panels stay with the Tauri app, the keyboard still in the background.
    for (NSString *route in @[@"keyboard", @"emoji", @"voice", @"handwriting", @"settingsx"]) {
        MSIMEOpenDesktopRouteWithHost(route, options, nil, workspace, defaults, files, nil, fallback);
        assert([workspace.url.path isEqualToString:@"/synthetic/Settings.app"]);
        assert(!workspace.configuration.environment[@"MSIME_LEGACY_SETTINGS_BUNDLE_ID"]);
        assert(workspace.configuration.activates == ![route isEqualToString:@"keyboard"]);
    }
    assert(workspace.launches == 12);

    // A relative options path is refused before either app is considered.
    MSIMEOpenDesktopRouteWithHost(@"settings:input", @"relative.json", nil, workspace, defaults, files, nil, fallback);
    assert(fallbacks == 1 && workspace.launches == 12);

    // NSGo missing: the Tauri app, and with it missing too, the AppKit fallback.
    workspace.nsgoPath = nil;
    MSIMEOpenDesktopRouteWithHost(@"settings:input", options, nil, workspace, defaults, files, nil, fallback);
    assert([workspace.url.path isEqualToString:@"/synthetic/Settings.app"] && workspace.launches == 13);
    assert([workspace.configuration.arguments isEqual:@[@"--route=settings:input"]]);
    assert([workspace.configuration.environment isEqual:@{@"MSIME_CLIENT_HOST_OPTIONS":options}]);
    workspace.installed = NO;
    MSIMEOpenDesktopRouteWithHost(@"settings:input", options, nil, workspace, defaults, files, nil, fallback);
    assert(fallbacks == 2 && workspace.launches == 13);

    // NSGo fails to start: the Tauri app on the same route, then the AppKit fallback when that fails too.
    workspace.installed = YES;
    workspace.nsgoPath = @"/synthetic/NSGo Settings.app";
    MSIMEOpenDesktopRouteWithHost(@"settings:skin", options, nil, workspace, defaults, files, nil, fallback);
    assert([workspace.url.path isEqualToString:@"/synthetic/NSGo Settings.app"] && workspace.launches == 14);
    auto failure = workspace.completion;
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_DEFAULT, 0), ^{
        failure(nil, [NSError errorWithDomain:@"SyntheticLaunchFailure" code:1 userInfo:nil]);
    });
    MSIMEWaitUntil(^{ return (BOOL)(workspace.launches == 15); });
    assert([workspace.url.path isEqualToString:@"/synthetic/Settings.app"] && fallbacks == 2);
    assert([workspace.configuration.arguments isEqual:@[@"--route=settings:skin"]]);
    assert([workspace.configuration.environment isEqual:@{@"MSIME_CLIENT_HOST_OPTIONS":options}]);
    failure = workspace.completion;
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_DEFAULT, 0), ^{
        failure(nil, [NSError errorWithDomain:@"SyntheticLaunchFailure" code:2 userInfo:nil]);
    });
    MSIMEWaitUntil(^{ return (BOOL)(fallbacks == 3); });
    assert(fallbacks == 3 && workspace.launches == 15);

    // Packaged inside the Tauri app, the edition's own NSGo app wins over one registered elsewhere.
    NSString *root = [NSTemporaryDirectory() stringByAppendingPathComponent:NSUUID.UUID.UUIDString];
    NSString *legacy = [root stringByAppendingPathComponent:@"Settings.app"];
    NSString *helper = [legacy stringByAppendingPathComponent:@"Contents/Helpers/msime-settings-nsgo.app"];
    assert([files createDirectoryAtPath:helper withIntermediateDirectories:YES attributes:nil error:nil]);
    workspace.legacyPath = legacy;
    MSIMEOpenDesktopRouteWithHost(@"settings:about", options, nil, workspace, defaults, files, nil, fallback);
    assert([workspace.url.path.stringByStandardizingPath isEqualToString:helper.stringByStandardizingPath]);
    assert(workspace.launches == 16);
    assert([files removeItemAtPath:root error:nil]);
}

int main() {
    @autoreleasepool {
        TestWorkspace *workspace = [TestWorkspace new];
        __block NSUInteger fallbacks = 0;
        dispatch_block_t fallback = ^{ assert(NSThread.isMainThread); ++fallbacks; };
        MSIMEOpenDesktopSettings(MSIMEDesktopSettingsPage::Appearance, workspace, fallback);
        assert(fallbacks == 1 && workspace.launches == 0);
        workspace.installed = YES;
        MSIMEOpenDesktopSettings(MSIMEDesktopSettingsPage::Appearance, workspace, fallback);
        assert([workspace.configuration.arguments isEqual:@[@"--route=settings:appearance"]]);
        assert(workspace.configuration.createsNewApplicationInstance);
        assert(workspace.configuration.activates);
        workspace.completion(NSRunningApplication.currentApplication, nil);
        assert(fallbacks == 1);
        MSIMEOpenDesktopSettings(MSIMEDesktopSettingsPage::Voice, workspace, fallback);
        assert([workspace.configuration.arguments isEqual:@[@"--route=settings:voice"]]);
        assert(workspace.launches == 2);
        auto completion = workspace.completion;
        dispatch_async(dispatch_get_global_queue(QOS_CLASS_DEFAULT, 0), ^{
            completion(nil, [NSError errorWithDomain:@"SyntheticLaunchFailure" code:1 userInfo:nil]);
        });
        NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:2];
        while (fallbacks < 2 && deadline.timeIntervalSinceNow > 0)
            [NSRunLoop.currentRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.01]];
        assert(fallbacks == 2);
        MSIMEOpenDesktopRoute(@"settings:help", workspace, fallback);
        assert([workspace.configuration.arguments isEqual:@[@"--route=settings:help"]]);
        assert(workspace.launches == 3);
        MSIMEOpenDesktopUpdateSettings(workspace, fallback);
        assert([workspace.configuration.arguments isEqual:@[@"--route=settings:about"]]);
        // The short-lived process is what carries the route to an already open settings window.
        assert(workspace.configuration.createsNewApplicationInstance);
        assert(workspace.configuration.activates);
        assert(workspace.launches == 4);
        workspace.completion(NSRunningApplication.currentApplication, nil);
        assert(fallbacks == 2);
        MSIMEOpenDesktopSettings(MSIMEDesktopSettingsPage::Skin, workspace, fallback);
        assert([workspace.configuration.arguments isEqual:@[@"--route=settings:skin"]]);
        assert(workspace.launches == 5);
        workspace.completion(NSRunningApplication.currentApplication, nil);
        assert(fallbacks == 2);
        for (NSArray *entry in @[@[@((int)MSIMEDesktopSettingsPage::Translation), @"--route=settings:expression"],
                                 @[@((int)MSIMEDesktopSettingsPage::AI), @"--route=settings:ai"]]) {
            MSIMEOpenDesktopSettings((MSIMEDesktopSettingsPage)[entry[0] intValue], workspace, fallback);
            assert([workspace.configuration.arguments isEqual:@[entry[1]]]);
            assert(workspace.configuration.createsNewApplicationInstance);
            workspace.completion(NSRunningApplication.currentApplication, nil);
            assert(fallbacks == 2);
        }
        assert(workspace.launches == 7);
        NSString *options = @"/synthetic/共享 配置/runtime-options.json";
        MSIMEOpenDesktopRouteWithOptions(@"settings:input", options, workspace, fallback);
        assert([workspace.configuration.arguments isEqual:@[@"--route=settings:input"]]);
        assert([workspace.configuration.environment isEqual:@{@"MSIME_CLIENT_HOST_OPTIONS":options}]);
        workspace.completion(NSRunningApplication.currentApplication, nil);
        assert(fallbacks == 2 && workspace.launches == 8);
        MSIMEOpenDesktopRouteWithOptions(@"settings:input", @"relative.json", workspace, fallback);
        assert(fallbacks == 3 && workspace.launches == 8);
        MSIMEOpenDesktopRouteWithOptions(@"settings:input", nil, workspace, fallback);
        assert(!workspace.configuration.environment[@"MSIME_CLIENT_HOST_OPTIONS"]);
        assert(workspace.launches == 9);
        // Existing entry points select exactly the same file as the native host.
        MSIMEOpenDesktopRoute(@"settings:ai", workspace, fallback);
        assert([workspace.configuration.environment[@"MSIME_CLIENT_HOST_OPTIONS"] isEqual:MSIMERuntimeOptionsPath()]);
        MSIMEOpenDesktopRoute(@"keyboard", workspace, fallback);
        assert([workspace.configuration.arguments isEqual:@[@"--route=keyboard"]]);
        assert(!workspace.configuration.activates);
        assert(workspace.configuration.createsNewApplicationInstance);
        workspace.completion(NSRunningApplication.currentApplication, nil);
        assert(fallbacks == 3);
        MSIMEOpenDesktopRoute(@"settings:appearance", workspace, fallback);
        assert(workspace.configuration.activates);
        __block BOOL authorized = NO;
        MSIMEOpenDesktopRouteWithContext(@"emoji", options,
            @{@"MSIME_CLIENT_PANEL_SESSION":@"synthetic-session", @"MSIME_CLIENT_HOST_OPTIONS":@"ignored"},
            workspace, ^(NSRunningApplication *application) {
                (void)application;
                assert(NSThread.isMainThread);
                assert(application.processIdentifier == NSRunningApplication.currentApplication.processIdentifier);
                authorized = YES;
            }, fallback);
        assert([workspace.configuration.arguments isEqual:@[@"--route=emoji"]]);
        assert(workspace.configuration.activates && workspace.configuration.createsNewApplicationInstance);
        assert([workspace.configuration.environment[@"MSIME_CLIENT_PANEL_SESSION"] isEqual:@"synthetic-session"]);
        assert([workspace.configuration.environment[@"MSIME_CLIENT_HOST_OPTIONS"] isEqual:options]);
        workspace.completion(NSRunningApplication.currentApplication, nil);
        deadline = [NSDate dateWithTimeIntervalSinceNow:2];
        while (!authorized && deadline.timeIntervalSinceNow > 0)
            [NSRunLoop.currentRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.01]];
        assert(authorized && fallbacks == 3);
        testNSGoSettingsHost();
    }
}
