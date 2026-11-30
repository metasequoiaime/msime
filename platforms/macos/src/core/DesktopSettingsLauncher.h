#pragma once

#import <AppKit/AppKit.h>
#import "../settings/RuntimeOptions.h"
#import "WindowPresentationLog.h"

enum class MSIMEDesktopSettingsPage { Appearance, Voice, Translation, AI, Skin };

// The NSGo settings app, a private experiment beside the Tauri shell. It only takes over settings routes, and only when the input method's defaults domain (MSIMEInputMethodBundleIdentifier in EditionIdentity.h, which is NSUserDefaults.standardUserDefaults inside the input method) holds MSIMESettingsHost = nsgo: `defaults write <input method bundle id> MSIMESettingsHost nsgo`. Without the key everything opens exactly as before.
static NSString *const MSIMESettingsHostDefaultsKey = @"MSIMESettingsHost";
static NSString *const MSIMESettingsHostNSGo = @"nsgo";
// nsgo.yaml of apps/settings-nsgo: the bundle identifier and the name of the .app `go tool nsgo build` writes.
static NSString *const MSIMENSGoSettingsBundleIdentifier = @"app.msime.settings-nsgo";
static NSString *const MSIMENSGoSettingsHelperName = @"msime-settings-nsgo.app";
// The NSGo app opens the legacy settings (Tauri) for pages it has not taken over; it reads the Tauri bundle identifier of this edition from here.
static NSString *const MSIMENSGoLegacyBundleIdentifierVariable = @"MSIME_LEGACY_SETTINGS_BUNDLE_ID";

// Panels (keyboard, emoji, voice...) are never NSGo's: only "settings" and "settings:<page>".
static inline BOOL MSIMEDesktopRouteIsSettings(NSString *route) {
    return [route isEqualToString:@"settings"] || [route hasPrefix:@"settings:"];
}

static inline BOOL MSIMEDesktopSettingsHostIsNSGo(NSUserDefaults *defaults) {
    id value = [defaults objectForKey:MSIMESettingsHostDefaultsKey];
    return [value isKindOfClass:NSString.class] && [value isEqualToString:MSIMESettingsHostNSGo];
}

// Where the NSGo app is: packaged inside the Tauri app as Contents/Helpers/msime-settings-nsgo.app, so each edition's settings carry their own; until it is packaged there, wherever LaunchServices knows it by bundle identifier.
static inline NSURL *MSIMENSGoSettingsApplicationURL(NSURL *legacyURL, NSWorkspace *workspace, NSFileManager *fileManager) {
    if (legacyURL) {
        NSURL *helper = [legacyURL URLByAppendingPathComponent:[@"Contents/Helpers" stringByAppendingPathComponent:MSIMENSGoSettingsHelperName] isDirectory:YES];
        BOOL directory = NO;
        if ([fileManager fileExistsAtPath:helper.path isDirectory:&directory] && directory) return helper;
    }
    return [workspace URLForApplicationWithBundleIdentifier:MSIMENSGoSettingsBundleIdentifier];
}

// Start a new instance of the app at url on route; failed runs on the main queue after a launch error, launched (if any) after success.
static inline void MSIMELaunchDesktopApplication(NSURL *url, NSString *route, NSString *host,
    NSWorkspaceOpenConfiguration *configuration, NSWorkspace *workspace,
    void (^launched)(NSRunningApplication *), dispatch_block_t failed) {
    os_log(MSIMEUILog(), "desktop_route_launching route=%{public}@ host=%{public}@ activates=%d", route, host,
           configuration.activates);
    const uint64_t started = clock_gettime_nsec_np(CLOCK_UPTIME_RAW);
    [workspace openApplicationAtURL:url configuration:configuration
                 completionHandler:^(NSRunningApplication *application, NSError *error) {
        const unsigned long long elapsed = (clock_gettime_nsec_np(CLOCK_UPTIME_RAW) - started) / 1000000;
        if (error || !application) {
            os_log(MSIMEUILog(), "desktop_route_fallback route=%{public}@ host=%{public}@ reason=launch_failed error=%{public}@:%ld elapsed_ms=%llu",
                   route, host, error.domain ?: @"-", (long)error.code, elapsed);
            dispatch_async(dispatch_get_main_queue(), failed);
        } else {
            os_log(MSIMEUILog(), "desktop_route_launched route=%{public}@ host=%{public}@ pid=%d active=%d elapsed_ms=%llu", route,
                   host, application.processIdentifier, application.isActive, elapsed);
            if (launched) dispatch_async(dispatch_get_main_queue(), ^{ launched(application); });
        }
    }];
}

// MSIMEOpenDesktopRouteWithContext with the defaults that hold the settings host switch and the file manager that finds the packaged NSGo app, for tests. A settings route with the switch on goes to the NSGo app; when it is missing or fails to launch, the route goes to the Tauri app as it always did, and from there to fallback (the frozen AppKit windows).
static inline void MSIMEOpenDesktopRouteWithHost(NSString *route, NSString *optionsPath,
    NSDictionary<NSString *, NSString *> *environment, NSWorkspace *workspace, NSUserDefaults *defaults,
    NSFileManager *fileManager, void (^launched)(NSRunningApplication *), dispatch_block_t fallback) {
    os_log(MSIMEUILog(), "desktop_route_requested route=%{public}@ options=%{public}s", route,
           optionsPath ? (optionsPath.isAbsolutePath ? "absolute" : "relative") : "none");
    if (optionsPath && !optionsPath.isAbsolutePath) {
        os_log(MSIMEUILog(), "desktop_route_fallback route=%{public}@ reason=relative_options_path", route);
        fallback();
        return;
    }
    NSURL *legacyURL = [workspace URLForApplicationWithBundleIdentifier:MSIMEClientApplicationIdentifier];
    NSWorkspaceOpenConfiguration *configuration = [NSWorkspaceOpenConfiguration configuration];
    configuration.arguments = @[[NSString stringWithFormat:@"--route=%@", route]];
    // The shared keyboard must leave the editor foreground, just like the native nonactivating NSPanel. Settings pages still activate normally.
    configuration.activates = ![route isEqualToString:@"keyboard"];
    // LaunchServices does not reliably inherit the input method's environment. Pass the selected file path and optional native session identity, never file contents, credentials, or text being composed.
    NSMutableDictionary *launchEnvironment = [NSMutableDictionary dictionaryWithDictionary:environment ?: @{}];
    if (optionsPath) launchEnvironment[@"MSIME_CLIENT_HOST_OPTIONS"] = optionsPath;
    if (launchEnvironment.count) configuration.environment = launchEnvironment;
    // Always a new process, settings included. Without it LaunchServices would activate whichever app.msime.macos instance is running, possibly a hidden per-session panel process, and drop the arguments. A settings launch that finds a settings window already open hands its --route= to that window through the shell's single-instance socket and exits, so the existing window comes back on the requested page. The NSGo app does the same through its own socket.
    configuration.createsNewApplicationInstance = YES;
    dispatch_block_t openLegacy = ^{
        if (!legacyURL) {
            os_log(MSIMEUILog(), "desktop_route_fallback route=%{public}@ reason=settings_app_not_found", route);
            fallback();
            return;
        }
        MSIMELaunchDesktopApplication(legacyURL, route, @"tauri", configuration, workspace, launched, fallback);
    };
    if (!MSIMEDesktopRouteIsSettings(route) || !MSIMEDesktopSettingsHostIsNSGo(defaults)) {
        openLegacy();
        return;
    }
    NSURL *nsgoURL = MSIMENSGoSettingsApplicationURL(legacyURL, workspace, fileManager);
    if (!nsgoURL) {
        os_log(MSIMEUILog(), "desktop_route_nsgo_fallback route=%{public}@ reason=nsgo_app_not_found", route);
        openLegacy();
        return;
    }
    NSWorkspaceOpenConfiguration *nsgo = [NSWorkspaceOpenConfiguration configuration];
    nsgo.arguments = configuration.arguments;
    nsgo.activates = configuration.activates;
    nsgo.createsNewApplicationInstance = configuration.createsNewApplicationInstance;
    NSMutableDictionary *nsgoEnvironment = [launchEnvironment mutableCopy];
    nsgoEnvironment[MSIMENSGoLegacyBundleIdentifierVariable] = MSIMEClientApplicationIdentifier;
    nsgo.environment = nsgoEnvironment;
    MSIMELaunchDesktopApplication(nsgoURL, route, @"nsgo", nsgo, workspace, launched, ^{
        os_log(MSIMEUILog(), "desktop_route_nsgo_fallback route=%{public}@ reason=launch_failed", route);
        openLegacy();
    });
}

static inline void MSIMEOpenDesktopRouteWithContext(NSString *route, NSString *optionsPath,
    NSDictionary<NSString *, NSString *> *environment, NSWorkspace *workspace,
    void (^launched)(NSRunningApplication *), dispatch_block_t fallback) {
    MSIMEOpenDesktopRouteWithHost(route, optionsPath, environment, workspace, NSUserDefaults.standardUserDefaults,
                                  NSFileManager.defaultManager, launched, fallback);
}

static inline void MSIMEOpenDesktopRouteWithOptions(NSString *route, NSString *optionsPath,
                                                   NSWorkspace *workspace, dispatch_block_t fallback) {
    MSIMEOpenDesktopRouteWithContext(route, optionsPath, nil, workspace, nil, fallback);
}

static inline void MSIMEOpenDesktopRoute(NSString *route, NSWorkspace *workspace,
                                        dispatch_block_t fallback) {
    MSIMEOpenDesktopRouteWithOptions(route, MSIMERuntimeOptionsPath(), workspace, fallback);
}

// The update entry is a shared About page on desktop. Native Sparkle remains
// the platform fallback when the Tauri shell is not installed or cannot launch.
static inline void MSIMEOpenDesktopUpdateSettings(NSWorkspace *workspace,
                                                  dispatch_block_t fallback) {
    MSIMEOpenDesktopRoute(@"settings:about", workspace, fallback);
}

// These are settings categories from client-core, not input-panel routes.
static inline void MSIMEOpenDesktopSettings(MSIMEDesktopSettingsPage page,
                                           NSWorkspace *workspace,
                                           dispatch_block_t fallback) {
    NSString *route = @"settings:appearance";
    switch (page) {
        case MSIMEDesktopSettingsPage::Appearance: break;
        case MSIMEDesktopSettingsPage::Voice: route = @"settings:voice"; break;
        // Translation controls live in the shared Expression (表达) category.
        case MSIMEDesktopSettingsPage::Translation: route = @"settings:expression"; break;
        case MSIMEDesktopSettingsPage::AI: route = @"settings:ai"; break;
        case MSIMEDesktopSettingsPage::Skin: route = @"settings:skin"; break;
    }
    MSIMEOpenDesktopRoute(route, workspace, fallback);
}
