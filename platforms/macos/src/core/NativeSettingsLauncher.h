#pragma once

#import <AppKit/AppKit.h>
#import "../input/InputModeIdentifiers.h"
#import "WindowPresentationLog.h"

// 原生设置窗口（shared/settings-ui）在输入法 bundle 自己的独立进程里：`水杉输入法.app --native-settings[=<page>]`。设置界面崩溃或卡住不会影响正在打字的输入法进程；写入经 Rust 落进 preferences.json，输入法靠每秒一次的修订号检查接到改动。原生容器接管设置应用之前一直这样承载，见 docs/ARCHITECTURE.md 的「macOS 的 AppKit 设置窗口冻结为回退」。

static NSString *const MSIMENativeSettingsFlag = @"--native-settings";

// 启动参数里的 `--native-settings[=<page>]`：没有这个参数时为 nil，不带页名时是空串。
static inline NSString *MSIMENativeSettingsPageFromArguments(NSArray<NSString *> *arguments) {
    NSString *prefix = [MSIMENativeSettingsFlag stringByAppendingString:@"="];
    for (NSString *argument in arguments) {
        if (![argument isKindOfClass:NSString.class]) continue;
        if ([argument isEqualToString:MSIMENativeSettingsFlag]) return @"";
        if ([argument hasPrefix:prefix]) return [argument substringFromIndex:prefix.length];
    }
    return nil;
}

static inline NSString *MSIMENativeSettingsArgument(NSString *page) {
    return page.length ? [NSString stringWithFormat:@"%@=%@", MSIMENativeSettingsFlag, page] : MSIMENativeSettingsFlag;
}

// 用户已加进系统输入法列表的方案 id（quanpin、wubi 等，与 client-core 的 InputScheme 相同），交给 Rust 算哪些行出现。每个方案看它在菜单栏里的入口（MSIMEInputModeIDForSchemeIn：本版本没有声明方案自己的模式时是 .Hans），与设置窗口「菜单栏入口」提示同一个口径；本版本不提供的方案不算。
static inline NSArray<NSString *> *MSIMENativeSettingsEnabledSchemes(NSDictionary *info, BOOL (*probe)(NSString *identifier)) {
    NSMutableArray<NSString *> *schemes = [NSMutableArray array];
    if (!probe) return schemes;
    NSArray<NSString *> *offered = MSIMEEditionInputSchemesIn(info);
    for (NSString *scheme in MSIMEInputSchemeNames()) {
        if (offered && ![offered containsObject:scheme]) continue;
        if (probe(MSIMEInputModeIDForSchemeIn(info, scheme))) [schemes addObject:scheme];
    }
    return schemes;
}

// 从输入菜单打开原生设置窗口：总是起一个新进程（createsNewApplicationInstance），已经开着窗口时新进程把页名交给它后退出（shared/settings-ui/app/SingleInstance.swift）。不经 LaunchServices 激活已在运行的实例：那正是正在打字的输入法进程本身。启动失败时在主线程调 `failed`。
static inline void MSIMEOpenNativeSettings(NSString *page, NSURL *bundleURL, NSWorkspace *workspace, dispatch_block_t failed) {
    os_log(MSIMEUILog(), "native_settings_requested page=%{public}@", page.length ? page : @"-");
    if (!bundleURL) {
        if (failed) failed();
        return;
    }
    NSWorkspaceOpenConfiguration *configuration = [NSWorkspaceOpenConfiguration configuration];
    configuration.arguments = @[MSIMENativeSettingsArgument(page)];
    configuration.createsNewApplicationInstance = YES;
    configuration.activates = YES;
    [workspace openApplicationAtURL:bundleURL configuration:configuration
                 completionHandler:^(NSRunningApplication *application, NSError *error) {
        if (error || !application) {
            os_log(MSIMEUILog(), "native_settings_launch_failed error=%{public}@:%ld", error.domain ?: @"-", (long)error.code);
            if (failed) dispatch_async(dispatch_get_main_queue(), failed);
        }
    }];
}
